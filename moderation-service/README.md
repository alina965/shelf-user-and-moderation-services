# Moderation Service

Отдельный сервис на Go + Gin с собственной PostgreSQL БД `moderation_db`. Рассматривает только заявки каталога, без модерации постов, комментариев и жалоб.

Реализованы очередь, одобрение/отклонение с причиной, журнал операций, защита от повторных/встречных решений, восстановление после потери ответа Catalog и фоновый повтор после перезапуска. User Service расположен рядом, в папке `../user-service/`, со своим Go-модулем.

## Запуск

1. Создай отдельную роль `moderation_user` и БД `moderation_db`, принадлежащую этой роли. Пользователю не нужны права на таблицы User/Catalog.
2. Примени `migrations/000001_init.sql` к **moderation_db** через psql или свою программу работы с БД.
3. Скопируй `.env.example` в `.env`, укажи пароль PostgreSQL и адреса/секреты сервисов. `USER_SERVICE_TOKEN` должен совпадать со значением `moderation` в `INTERNAL_SERVICE_TOKENS` User Service; `CATALOG_SERVICE_TOKEN` — с отдельным секретом для Moderation на стороне Catalog.
4. В этой папке выполни `go run ./cmd/server`. По умолчанию порт 8081. Для Docker: `docker build -t shelf-moderation .`; передай конфигурацию контейнеру через env. localhost внутри контейнера обозначает сам контейнер.

`GET /health` — процесс отвечает; `GET /ready` — PostgreSQL отвечает. Readiness не гарантирует доступность User/Catalog; сбой обязательного вызова возвращает 503 или оставляет уже сохранённое решение в processing.

OpenAPI: [docs/openapi.yaml](docs/openapi.yaml).

## API

Прямые пути без `/api/v1`; префикс и HTTPS настраивает Gateway. Оба бизнес-метода требуют `Authorization: Bearer <user_access_token>`. Перед каждым запросом проверяются сессия через User introspect и `catalog_submissions.review` через permission-check. Простого наличия JWT недостаточно.

- `GET /moderation/catalog-submissions?status=pending&limit=20&cursor=...` — очередь из Catalog. status: pending (по умолчанию), approved, rejected; limit 1–20, по умолчанию 20. Ответ `{"items":[],"next_cursor":null}`. Курсор формирует/проверяет Catalog, Moderation передаёт его без изменения. Сортировка в согласованном контракте Catalog: created_at, id по возрастанию, старые заявки первыми.
- `POST /moderation/catalog-submissions/{id}/decision` — JSON ниже. ID — UUID. Успех 200: `{"status":"approved","result_object_id":"<uuid>","result_category_id":"<uuid>"}`. Для отказа оба result ID равны null.

```json
{"action":"approve","resolved_category_name":"Фигурки"}
```

```json
{"action":"reject","reason":"В каталоге уже есть этот объект"}
```

При approve можно передать resolved_category_id **или** resolved_category_name, либо не передавать их — используется предложение заявки. При reject причина обязательна, уточнение раздела запрещено. Технические ограничения этого сервиса: reason до 1000 Unicode-символов, название раздела до 100 после trim, тело до 1 МиБ; неизвестные поля запрещены. Предел reason 1000 — выбранное ограничение реализации, его нужно согласовать с Catalog.

Ошибки: 400 INVALID_JSON / INVALID_REQUEST / INVALID_DECISION / INVALID_STATUS / INVALID_LIMIT / INVALID_CURSOR / INVALID_CATEGORY; 401 UNAUTHORIZED / SESSION_REVOKED / SESSION_EXPIRED; 403 FORBIDDEN; 404 SUBMISSION_NOT_FOUND; 409 DECISION_CONFLICT / ALREADY_REVIEWED; 503 SERVICE_UNAVAILABLE. Ошибки имеют error.code, error.message и request_id; X-Request-ID присутствует в каждом ответе. Секреты и пользовательские токены в журнале решений не сохраняются.

При временном сбое Catalog после сохранения операции возвращается **202** `{"operation_id":"<uuid>","status":"processing"}` с Retry-After: 3. Это не подтверждение публикации. Повтори тот же POST с тем же телом и действующей сессией: после завершения будет 200. Отдельного внешнего API опроса операций в требованиях нет.

## Надёжность

До вызова Catalog операция фиксируется в catalog_review_audit. Сервер генерирует operation_id; клиенту не нужно генерировать Idempotency-Key для решения. Повтор того же нормализованного решения возвращает исходный результат; другое решение для активной/завершённой заявки даёт 409. После окончательного отказа Catalog на некорректный ввод можно исправить payload и создать новую операцию; прежний payload сохраняет прежнюю ошибку.

Worker использует lease, FOR UPDATE SKIP LOCKED и экспоненциальную задержку 2–256 секунд. После таймаута или перезапуска сначала узнаёт результат по operation_id, затем при OPERATION_NOT_FOUND повторяет POST с прежним ID. Потеря HTTP-ответа или ошибка сохранения результата в Moderation не приводит к смене operation_id. Одновременные решения сериализуются в своей БД; Catalog дополнительно обязан обеспечивать идемпотентность и единственность финального решения в своей транзакции.

## Зависимость от Catalog

В приложенном micro_services (3).md указаны пути внутренних методов, но нет полного JSON-контракта. Принятый для адаптера формат подробно описан в [docs/catalog-contract.md](docs/contracts.md); его нужно согласовать с разработчиком Catalog. Создание объекта/раздела, запрет дублей и сохранение итогового статуса в catalog_db выполняет Catalog. В этом репозитории чужой сервис не реализуется; без его API публикацию в настоящем каталоге проверить нельзя.

## Структура кода

- `cmd/server` — точка входа и завершение по сигналу.
- `internal/config` — чтение конфигурации из окружения и .env.
- `internal/app` — подключение БД, сборка зависимостей, маршруты и запуск HTTP/worker.
- `internal/domain` — решения, заявки, аудит и типы ошибок.
- `internal/repository` — SQL и транзакции журнала операций.
- `internal/client` — отдельные клиенты User/Catalog и общий HTTP-транспорт.
- `internal/service` — обработка решений, идемпотентность и фоновый повтор.
- `internal/api` — HTTP-обработчики, авторизация, ошибки и health/readiness.
