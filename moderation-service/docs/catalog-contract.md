# Контракт реального Catalog

Проверяемая версия: CatalogService origin/main 9962326. Общий Shelf закреплял 42f1c386, в котором нет внутренних методов. Обновить сабмодуль и пересобрать образ.

Авторизация: Authorization: Bearer <секрет Moderation>; настройка Catalog — InternalService__ModerationServiceToken.

- GET /internal/catalog/submissions — {"items":[...]}: все pending-заявки, без limit/cursor и author_id. Moderation выполняет сортировку и пагинацию. Поля: id (int), title, description, category_id (int/null), proposed_category_name, status, created_at, image_url, result_object_id, rejection_reason.
- POST /internal/catalog/submissions/{id:int}/decision — {"operation_id":"<uuid>","action":"approve","resolved_category_id":1}. Для новой категории resolved_category_name, без уточнения используется заявка. При reject вместо категории передаётся rejection_reason. Ответ: {"operation_id":"<uuid>","submission_id":1,"action":"approve","result_object_id":101,"result_category_id":1,"created_at":"..."}. При отказе оба result ID — null.
- GET /internal/catalog/decision-operations/{operation_id:guid} — тот же результат, отсутствие — 404 NOT_FOUND. Неправильное тело ответа не разрешает повтор публикации.

UUID остаются у пользователей и operation_id. ID заявок, объектов и категорий — 1..2147483647. Публичный reason сохраняется, адаптер переводит его в rejection_reason. Коды ошибок адаптируются: NOT_FOUND → SUBMISSION_NOT_FOUND, CONFLICT → DECISION_CONFLICT, VALIDATION_ERROR → INVALID_REQUEST. При восстановлении проверяются operation_id, submission_id, действие и result ID; повтор использует прежний operation_id.

Обнаруженная проблема в Catalog: UserServiceClient.ReadFromJsonAsync использует camelCase, поэтому UserServiceDto.UserId необходимо явно сопоставить с user_id через JsonPropertyName. Это исправление требуется на стороне Catalog; контракт introspect User остаётся snake_case.
