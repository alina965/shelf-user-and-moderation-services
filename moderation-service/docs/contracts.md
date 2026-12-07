# Контракт интеграции с Catalog

Все внутренние запросы передают `Authorization: Bearer <CATALOG_SERVICE_TOKEN>`; тело POST — application/json. UUID — строки; даты ISO 8601 UTC. Catalog не доверяет заголовкам авторства от внешнего Gateway и разрешает методы только доверенному Moderation.

## GET /internal/catalog/submissions

Параметры: status=pending|approved|rejected, limit=1..20, cursor?. Сортировка created_at ASC, id ASC. Курсор связан со status и содержит последнюю позицию; без cursor — первая страница. Изображения pending-заявок выдаются администратору временными ссылками.

Ответ 200:
```json
{"items":[{"id":"11111111-1111-4111-8111-111111111111","author_id":"22222222-2222-4222-8222-222222222222","title":"Книга","description":null,"category_id":null,"proposed_category_name":"Книги","image_url":null,"status":"pending","created_at":"2026-12-07T10:00:00Z"}],"next_cursor":null}
```

Некорректный курсор: 400 INVALID_CURSOR. Пустой список — items:[], а не null.

## POST /internal/catalog/submissions/{submission_id}/decision

```json
{"operation_id":"33333333-3333-4333-8333-333333333333","moderator_id":"44444444-4444-4444-8444-444444444444","action":"approve","resolved_category_name":"Книги"}
```

Другие варианты: action=reject с непустым reason; при approve существующий resolved_category_id вместо нового имени или оба поля отсутствуют. Идентификатор администратора берётся Moderation из проверенной сессии User; в публичном теле его задать нельзя.

Ответ 200:
```json
{"operation_id":"33333333-3333-4333-8333-333333333333","submission_id":"11111111-1111-4111-8111-111111111111","status":"approved","result_object_id":"55555555-5555-4555-8555-555555555555","result_category_id":"66666666-6666-4666-8666-666666666666"}
```

Для отказа status=rejected, оба result ID = null. Причина сохраняется в Catalog и видна автору в его заявках. Новый раздел создаётся вместе с первым объектом; supports_status=false, allowed_statuses=[]. Одинаковые operation_id и payload возвращают исходный результат, другой payload с тем же operation_id даёт 409 DECISION_CONFLICT. Разные операции не могут окончательно решить одну заявку дважды. Название само по себе не доказывает дубликат объекта.

В Catalog одной транзакцией фиксируются операция, итог заявки, объект и при необходимости раздел. Результат нельзя выдавать до commit. Операции не удаляются, пока Moderation может их восстанавливать; неполный/неопределённый результат не выдаётся за успешный.

Окончательные бизнес-ошибки: 400 INVALID_REQUEST / INVALID_CATEGORY, 404 SUBMISSION_NOT_FOUND, 409 DECISION_CONFLICT / ALREADY_REVIEWED. Адаптер хранит их в журнале. Сетевые сбои, неизвестные ошибки, 401/403 служебной авторизации и 5xx оставляют операцию pending для повтора/исправления конфигурации.

## GET /internal/catalog/decision-operations/{operation_id}

Ответ 200 — тот же полный результат с operation_id и submission_id. Ещё не зафиксированная или отсутствующая операция: **404 OPERATION_NOT_FOUND**. Другие ответы/неправильный JSON не считаются доказательством отсутствия операции. При гонке повторного POST Catalog всё равно обязан вернуть один сохранённый результат.

При восстановлении Moderator не генерирует новый operation_id. Формат ошибки:
```json
{"error":{"code":"OPERATION_NOT_FOUND","message":"Операция не найдена"},"request_id":"req_example"}
```
