# Moderation Service: контракт API

Прямой адрес для локального запуска: `http://localhost:8081`. Через Gateway к путям добавляется `/api/v1`.

## Общие правила для фронта

- Все три метода требуют `Authorization: Bearer <access_token>` пользователя с правом `catalog_submissions.review` (роль `platform_moderator`). Сессия и право проверяются через User при каждом запросе.
- Тело POST — JSON, заголовок `Content-Type: application/json`.
- ID заявки, объекта и категории — положительные числа от 1 до 2147483647. UUID используется для `operation_id`.
- Каждый ответ содержит `X-Request-ID` и `Cache-Control: no-store`. Прикладные ошибки имеют формат:

```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "Недостаточно прав"
  },
  "request_id": "req_example"
}
```

Общие ошибки: `401 UNAUTHORIZED` — отсутствующая/невалидная сессия; `401 SESSION_REVOKED`, `401 SESSION_EXPIRED`; `403 FORBIDDEN` — нет административного права; `503 SERVICE_UNAVAILABLE` — обязательная проверка или зависимость недоступна; `500 INTERNAL_ERROR` — непредвиденная внутренняя ошибка.

## GET /moderation/catalog-submissions

Получить очередь ожидающих заявок.

```http
GET /moderation/catalog-submissions?status=pending&limit=20
Authorization: Bearer <access_token>
```

Параметры:

- `status` — необязательный, сейчас поддерживается только `pending`, это же значение по умолчанию.
- `limit` — необязательный, от 1 до 20, по умолчанию 20.
- `cursor` — необязательный курсор из `next_cursor` предыдущего ответа, до 4096 символов. Для первой страницы не передаётся.

Успех: `200`.

```json
{
  "items": [
    {
      "id": 42,
      "title": "Название книги",
      "description": null,
      "category_id": 1,
      "proposed_category_name": null,
      "image_url": null,
      "status": "pending",
      "created_at": "2026-12-07T10:00:00Z"
    }
  ],
  "next_cursor": null
}
```

`category_id` — предложенный существующий раздел; `proposed_category_name` — предложенное имя нового раздела. Описание и изображение могут быть `null`. Пустая очередь: `{"items":[],"next_cursor":null}`. Поля `author_id` в ответе нет.

Сортировка — старые заявки первыми: `created_at`, затем `id` по возрастанию. Пока Catalog возвращает полный список pending, пагинацию выполняет Moderation.

Если `next_cursor` не равен `null`, следующая страница запрашивается так:

```http
GET /moderation/catalog-submissions?status=pending&limit=20&cursor=<next_cursor>
Authorization: Bearer <access_token>
```

Передавай курсор без изменения через query-параметр HTTP-клиента. Добавляй полученные `items` к списку. При `next_cursor: null` подгрузка закончена. После обновления очереди начинай без курсора. Удаление рассмотренных заявок между страницами допустимо; курсор не фиксирует снимок всей очереди.

Ошибки: общие ошибки; `400 INVALID_STATUS`, `400 INVALID_LIMIT`, `400 INVALID_CURSOR`. Сбой получения очереди Catalog возвращает `503 SERVICE_UNAVAILABLE`.

## GET /moderation/catalog-submissions/{id}

Получить одну ожидающую заявку по числовому ID из очереди. Доступен только администратору.

```http
GET /moderation/catalog-submissions/42
Authorization: Bearer <access_token>
```

Успех: `200`, объект заявки без обёртки `items`:

```json
{
  "id": 42,
  "title": "Название книги",
  "description": null,
  "category_id": 1,
  "proposed_category_name": null,
  "image_url": null,
  "status": "pending",
  "created_at": "2026-12-07T10:00:00Z"
}
```

`id` — целое число от 1 до 2147483647. Метод ищет в полном списке pending Catalog, поэтому заявку можно получить и за пределами первых 20 записей. Отдельного внутреннего метода получения заявки по ID в текущем Catalog нет.

Ошибки: общие ошибки; `400 INVALID_REQUEST` — некорректный ID; `404 SUBMISSION_NOT_FOUND` — заявки нет в очереди, в том числе если она уже одобрена/отклонена. При недоступном или некорректном ответе Catalog возвращается `503 SERVICE_UNAVAILABLE`, а не `404`.

После решения обнови очередь. Для просмотра истории рассмотренных заявок потребуется соответствующий API Catalog.

## POST /moderation/catalog-submissions/{id}/decision

Одобрить или отклонить заявку. В примерах `42` — числовой ID из очереди.

Одобрение с предложенной в заявке категорией:

```http
POST /moderation/catalog-submissions/42/decision
Authorization: Bearer <access_token>
Content-Type: application/json

{"action":"approve"}
```

Для выбора существующей категории тело:

```json
{"action":"approve","resolved_category_id":1}
```

Для создания новой категории тело:

```json
{"action":"approve","resolved_category_name":"Книги"}
```

Успех одобрения: `200`.

```json
{
  "status": "approved",
  "result_object_id": 101,
  "result_category_id": 1
}
```

Отклонение с обязательной причиной:

```http
POST /moderation/catalog-submissions/42/decision
Authorization: Bearer <access_token>
Content-Type: application/json

{"action":"reject","reason":"Объект уже есть в каталоге"}
```

Успех отклонения: `200`.

```json
{
  "status": "rejected",
  "result_object_id": null,
  "result_category_id": null
}
```

Правила тела:

- `action` — обязательное точное значение `approve` или `reject`.
- Для `reject` обязательна непустая после trim `reason`, максимум 1000 Unicode-символов. Поля уточнения категории запрещены.
- Для `approve` причина отказа не передаётся. Можно указать `resolved_category_id` или `resolved_category_name`, либо не уточнять категорию. Нельзя одновременно указывать ID и непустое имя.
- Имя категории обрезается по краям; максимум 100 Unicode-символов. Пустое имя не задаёт новую категорию. NUL в причине и имени запрещён.
- Неизвестные поля запрещены; тело — один JSON-объект до 1 МиБ. ID администратора и `operation_id` фронт не передаёт.

Если операция сохранена, но подтверждение от Catalog ещё не получено, ответ — `202`, заголовок `Retry-After: 3`:

```json
{
  "operation_id": "33333333-3333-4333-8333-333333333333",
  "status": "processing"
}
```

`202` означает обработку, а не успешную публикацию. Через 3 секунды повтори тот же POST с тем же ID, телом и действующим токеном. Сервер использует сохранённый `operation_id`; worker продолжит обработку после временного сбоя или перезапуска. Показывай завершение только после `200`. Отдельного внешнего эндпоинта опроса операций нет.

`Idempotency-Key` для этого метода не нужен. Повтор одинакового нормализованного решения возвращает сохранённый результат; несовместимое решение для активной/завершённой заявки — `409 DECISION_CONFLICT`. Если Catalog окончательно отклонил некорректный ввод, исправленный payload может создать новую операцию; прежний payload сохраняет прежнюю ошибку.

Ошибки: общие ошибки; `400 INVALID_REQUEST` — некорректный ID или отказ Catalog по вводу; `400 INVALID_JSON` — некорректный JSON, неизвестные поля или превышенный размер; `400 INVALID_DECISION` — нарушены правила решения; `400 INVALID_CATEGORY`; `404 SUBMISSION_NOT_FOUND`; `409 DECISION_CONFLICT`, `409 ALREADY_REVIEWED`.

## Служебные проверки состояния

- `GET /health` → `200 {"status":"ok"}` — процесс отвечает.
- `GET /ready` → `200 {"status":"ready"}` — PostgreSQL отвечает; иначе `503 SERVICE_UNAVAILABLE`.

Пользовательская авторизация не требуется. Эти методы используются для развёртывания и мониторинга.

## Внутреннее взаимодействие с Catalog

Фронтенд вызывает публичные методы Moderation выше. Moderation обращается к Catalog со служебным секретом:

- `GET /internal/catalog/submissions` — получить все pending-заявки.
- `POST /internal/catalog/submissions/{id:int}/decision` — применить решение с числовым ID заявки и серверным `operation_id`.
- `GET /internal/catalog/decision-operations/{operation_id:guid}` — восстановить результат операции.

Внутри Catalog используются `action=approve/reject`, `rejection_reason` и числовые result ID. Moderation преобразует их в публичные ответы, показанные выше. Подробный актуальный формат и требования к версии Catalog: [catalog-contract.md](catalog-contract.md). Машиночитаемое описание API Moderation: [openapi.yaml](openapi.yaml).
