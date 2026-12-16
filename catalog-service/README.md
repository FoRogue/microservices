# catalog-service

Сервис каталога, корзины, складских остатков и уведомлений. В PostgreSQL хранит
остатки товаров, обработанные события и уведомления. Читает `orders.created` и
`applications.created` из Kafka (`KAFKA_BROKERS` по умолчанию `localhost:9092`).

## Эндпоинты

- `GET /health` — проверка живости
- `GET /api/products` — список товаров
- `POST /api/products` — создать товар (`{"name": "...", "description": "...", "price": 100.0, "stock": 10}`)
- `GET /api/products/{id}` — получить товар
- `PUT /api/products/{id}` — обновить товар
- `DELETE /api/products/{id}` — удалить товар
- `GET /api/cart?user_id=...` — содержимое корзины пользователя
- `POST /api/cart/items` — добавить товар в корзину (`{"user_id": "...", "product_id": 1, "quantity": 2}`)
- `PUT /api/cart/items/{id}` — изменить количество (`{"quantity": 3}`)
- `DELETE /api/cart/items/{id}` — удалить позицию из корзины
- `GET /swagger/index.html` — Swagger UI

## Переменные окружения

| Переменная     | По умолчанию                                                        |
|----------------|-----------------------------------------------------------------------|
| `PORT`         | `8082`                                                                 |
| `DATABASE_URL` | `postgres://catalog:catalog@localhost:5434/catalog?sslmode=disable`   |

## Запуск локально

```bash
go run . migrate
go run .
```

## Запуск в Docker (вместе со всеми сервисами)

Из корня репозитория:

```bash
docker compose build catalog-service
docker compose up -d --wait catalog-db
docker compose run --rm catalog-service migrate
docker compose up -d --wait catalog-service
```

## Обновление Swagger-доков после правки аннотаций

```bash
go run github.com/swaggo/swag/cmd/swag init -d .,../eventing/ops -g main.go -o docs
```
