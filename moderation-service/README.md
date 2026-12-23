# Moderation Service

Отдельный сервис на Go + Gin с собственной PostgreSQL БД `moderation_db`. Рассматривает только заявки каталога, без модерации постов, комментариев и жалоб.

Реализованы очередь, одобрение/отклонение с причиной, журнал операций, защита от повторных/встречных решений, восстановление после потери ответа Catalog и фоновый повтор после перезапуска.

## Запуск

1. Создай отдельную роль `moderation_user` и БД `moderation_db`, принадлежащую этой роли. Пользователю не нужны права на таблицы User/Catalog.
2. Примени `migrations/000001_init.sql` к **moderation_db** через psql или свою программу работы с БД.
3. Скопируй `.env.example` в `.env`, укажи пароль PostgreSQL и адреса/секреты сервисов. `USER_SERVICE_TOKEN` должен совпадать со значением `moderation` в `INTERNAL_SERVICE_TOKENS` User Service; `CATALOG_SERVICE_TOKEN` — с отдельным секретом для Moderation на стороне Catalog.
4. В этой папке выполни `go run ./cmd/server`. По умолчанию порт 8081. Для Docker: `docker build -t shelf-moderation .`; передай конфигурацию контейнеру через env. localhost внутри контейнера обозначает сам контейнер.

`GET /health` — процесс отвечает; `GET /ready` — PostgreSQL отвечает. Readiness не гарантирует доступность User/Catalog; сбой обязательного вызова возвращает 503 или оставляет уже сохранённое решение в processing.

OpenAPI: [docs/openapi.yaml](docs/openapi.yaml).

## API

Прямые пути без `/api/v1`; префикс и HTTPS настраивает Gateway. Все бизнес-методы требуют `Authorization: Bearer <user_access_token>`. Перед каждым запросом проверяются сессия через User introspect и `catalog_submissions.review` через permission-check. Простого наличия JWT недостаточно.

- `GET /moderation/catalog-submissions?status=pending&limit=20&cursor=...` — очередь из Catalog. status: только pending (по умолчанию); limit 1–20, по умолчанию 20. Ответ `{"items":[],"next_cursor":null}`. Курсор формирует/проверяет Moderation по списку pending Catalog. Сортировка в согласованном контракте Catalog: created_at, id по возрастанию, старые заявки первыми.
- `GET /moderation/catalog-submissions/{id}` — одна pending-заявка по числовому ID. Поиск по полному списку Catalog; отсутствие или уже рассмотренная заявка — `404 SUBMISSION_NOT_FOUND`.
- `POST /moderation/catalog-submissions/{id}/decision` — JSON ниже. ID заявки — положительное число Catalog. Успех 200: `{"status":"approved","result_object_id":101,"result_category_id":1}`. Для отказа оба result ID равны null.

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

## Структура кода

- `cmd/server` — точка входа и завершение по сигналу.
- `internal/config` — чтение конфигурации из окружения и .env.
- `internal/app` — подключение БД, сборка зависимостей, маршруты и запуск HTTP/worker.
- `internal/domain` — решения, заявки, аудит и типы ошибок.
- `internal/repository` — SQL и транзакции журнала операций.
- `internal/client` — отдельные клиенты User/Catalog и общий HTTP-транспорт.
- `internal/service` — обработка решений, идемпотентность и фоновый повтор.
- `internal/api` — HTTP-обработчики, авторизация, ошибки и health/readiness.

## Совместимость с общим Shelf

В общем Shelf закреплён Catalog 42f1c386 без internal API; адаптер проверяется с origin/main 9962326. Нужно обновить gitlink CatalogService и пересобрать образ. Для доступа из Moderation настрой InternalService__ModerationServiceToken в Catalog равным CATALOG_SERVICE_TOKEN. Для создания заявок Catalog требует UserService__BaseUrl и UserService__ServiceToken; последний — отдельный catalog-секрет в INTERNAL_SERVICE_TOKENS User.

Очередь Catalog содержит числовые ID и не содержит author_id. Поддерживается только pending; limit/cursor выполняет Moderation. Полный ответ Catalog ограничен 2 МиБ; для больших очередей потребуется серверная пагинация Catalog. Адаптер преобразует action=approve/reject в публичный status=approved/rejected, а публичный reason — в rejection_reason для Catalog.

submission_id в журнале теперь BIGINT. Повтор init обновляет пустую старую UUID-таблицу. При наличии старых записей миграция останавливается без удаления данных: сначала требуется сопоставить UUID с реальными числовыми ID заявок. Нельзя удалять журнал с незавершёнными операциями.
