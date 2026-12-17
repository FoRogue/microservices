# Микросервисы магазина

## Лабораторная №4 · Надёжность и наблюдаемость

Для защиты открой [demo/part4/start.cmd](demo/part4/start.cmd) при запущенном Docker Desktop.
Скрипт берёт снимок ветки `feature/part4-reliability-observability` и запускает все четыре сервиса.
Из этой же ветки можно запустить любую предыдущую лабу. У каждой свои данные и порты.

```powershell
.\demo\part4\start.cmd
.\demo\part4\check.cmd
.\demo\part4\start.cmd -Action logs
.\demo\part4\start.cmd -Action down
```

| Сервис | Swagger демо №4 | Обычный Compose | Метрика на `/metrics` |
| --- | --- | --- | --- |
| Авторизация | [48081](http://localhost:48081/swagger/index.html) | 8081 | `registered_users` |
| Каталог и склад | [48082](http://localhost:48082/swagger/index.html) | 8082 | [processed_events](http://localhost:48082/metrics) |
| Оплата | [48083](http://localhost:48083/swagger/index.html) | 8083 | `outbox_pending` |
| Заказы и заявки | [48084](http://localhost:48084/swagger/index.html) | 8084 | [outbox_pending](http://localhost:48084/metrics) |

### Что открыть на защите

Все интерфейсы ниже запускает `demo\part4\start.cmd`. Они доступны только с этого компьютера.

| Интерфейс | Что показать |
| --- | --- |
| [Grafana](http://127.0.0.1:43000/d/shop-lab4) | Готовность четырёх сервисов, очереди заказов и платежей, события склада, число пользователей |
| [Prometheus](http://127.0.0.1:49090/targets) | Четыре источника метрик. Для запросов открой [редактор](http://127.0.0.1:49090/query) и введи `outbox_pending` или `service_ready` |
| [Kafka UI](http://127.0.0.1:48080) | Сообщения в `orders.created` и их `eventId` |
| [Adminer №4](http://127.0.0.1:48085) | [Outbox заказов](http://127.0.0.1:48085/?pgsql=order-db&username=orders&db=orders&ns=public&select=outbox) и [обработанные события](http://127.0.0.1:48085/?pgsql=catalog-db&username=catalog&db=catalog&ns=public&select=processed_events) |

В Adminer выбери PostgreSQL. Для сервера `order-db` логин, пароль и база — `orders`,
для `catalog-db` — `catalog`. Остальные подключения перечислены [ниже](#postgresql-в-браузере).

Grafana открывается без входа с правами просмотра. Запусти `demo\part4\check.cmd`
и оставь дашборд открытым. При остановке Kafka каталог продолжает отдавать метрики
(`up = 1`), но становится не готов (`service_ready = 0`). Очередь заказов растёт.
Когда скрипт останавливает сам каталог, его карточка показывает «Нет метрик».
После восстановления очередь возвращается к нулю, а счётчик событий склада растёт.
Prometheus опрашивает сервисы каждые 2 секунды и хранит историю в своём томе
до двух дней. Grafana обновляется каждые 5 секунд.

### Обычный запуск Compose

Чтобы запустить текущий код напрямую из корня ветки №4, выполни `docker compose up -d`.
Этот вариант запускает сервисы и инфраструктуру без демо-интерфейсов.
PostgreSQL доступны на портах 5433–5436, Kafka на 9092, сервисы сами применяют миграции.
После правок исходников используй `docker compose up -d --build`.
Для остановки этого отдельного проекта выполни `docker compose down`.

### Проверка вручную

Примеры в PowerShell для демо №4. Для обычного Compose замени 48081–48084 на 8081–8084.

```powershell
48081..48084 | ForEach-Object { curl.exe -fsS "http://localhost:$_/health/ready" }
curl.exe -fsS http://localhost:48082/health/live
curl.exe -fsS http://localhost:48082/metrics
curl.exe -fsS http://localhost:48084/metrics
'{"name":"Keyboard","price":49.90,"stock":10}' | curl.exe -fsS -H "Content-Type: application/json" --data-binary '@-' http://localhost:48082/api/products
curl.exe -fsS http://localhost:48082/api/products/1
```

В последней команде подставь ID созданного товара. Для создания заказа пройди
регистрацию и вход в Swagger авторизации, затем в Swagger заказов нажми **Authorize**
и введи `Bearer <токен>`. Передай в `POST /api/orders` тело
`{"items":[{"product_id":1,"quantity":2}]}` с нужным ID.

* `GET /health/live` возвращает `200 UP`, пока процесс отвечает.
  `GET /health/ready` проверяет свою БД, а каталог дополнительно запрашивает у Kafka
  метаданные обоих топиков и проверяет наличие лидеров партиций. Сбой даёт `503 DOWN`.
  Заказы могут накапливаться в outbox при отключённой Kafka.
* Для исходящих GET профиля и товара действуют таймаут 2 секунды на попытку
  и максимум два повтора при 5xx и сетевых ошибках. Ошибки 4xx не повторяются.
  У каждого соседа свой [Circuit Breaker](order-service/internal/breaker.go).
  Три подряд неудачные попытки открывают его на 3 секунды. В этот период клиент
  сразу получает 503, затем разрешён один пробный вызов. Успех сбрасывает счётчик.
* Для трассировки скопируй `event_id` из вывода проверки. Команда
  `.\demo\part4\start.cmd -Action logs | Select-String 'ID_СОБЫТИЯ'`
  покажет JSON с полями `service`, `message`, `event_id`, `aggregate_id` и `topic`.
  Издатель добавляет `outbox_id`, потребитель — `partition`, `offset` и `status`.

Эти три маршрута доступны и во вкладке **health** в каждом Swagger.
Для обновления документации из каталога сервиса запусти
`go run github.com/swaggo/swag/cmd/swag init -d .,../eventing/ops -g main.go -o docs`.

### Сквозная проверка

[check.cmd](demo/part4/check.cmd) проверяет все четыре пары HTTP-проб и метрики.
Для воспроизводимого подсчёта событий запускай его без других заказов на этом стенде.

1. Остаток нового товара меняется с 10 до 8. При повторе того же `event_id`
   виден `DUPLICATE`. Остаток и число обработанных событий остаются прежними.
2. Скрипт останавливает Kafka. Каталог ещё отвечает, поэтому можно увидеть
   `live UP` и `ready DOWN`. Созданный заказ попадает в очередь, `outbox_pending` растёт.
3. Скрипт останавливает каталог целиком и возвращает Kafka. Издатель получает
   подтверждение, пока склад выключен. Два новых запроса на заказ показывают
   три неудачных GET и срабатывание предохранителя. Проверка цены требует работающего каталога.
4. После возврата каталога склад догоняет пропущенное событие, остаток становится 6.
   После паузы пробный заказ проходит и оставляет 4 единицы. В конце видно `Part 4 OK`.

## Лабораторная №3 · Transactional Outbox

Запусти Docker Desktop и открой [demo/part3/start.cmd](demo/part3/start.cmd).
Команды из корня проекта в PowerShell

```powershell
.\demo\part3\start.cmd
.\demo\part3\check.cmd
.\demo\part3\start.cmd -Action logs
.\demo\part3\start.cmd -Action down
```

Стенд запускается с ветки `feature/part3-transactional-outbox`, даже если
открыта другая ветка с этим скриптом. У него свои тома и порты. `down` сохраняет данные.
Первая сборка требует доступа к реестру Docker и модулям Go. Если загрузка модулей
в Docker недоступна, можно запустить `start.cmd -LocalGo` с установленным Go 1.27.

| Kafka UI | Авторизация | Каталог и склад | Оплата | Заказы и заявки |
| --- | --- | --- | --- | --- |
| [38080](http://localhost:38080) | [38081](http://localhost:38081/swagger/index.html) | [38082](http://localhost:38082/swagger/index.html) | [38083](http://localhost:38083/swagger/index.html) | [38084](http://localhost:38084/swagger/index.html) |

### PostgreSQL в браузере

[Adminer №3](http://127.0.0.1:38085) запускается вместе со стендом. Выбери PostgreSQL
или открой одну из ссылок ниже. В каждой строке логин, пароль и имя базы совпадают.

| Сервер | Логин, пароль и база | Что открыть |
| --- | --- | --- |
| `order-db` | `orders` | [События Outbox](http://127.0.0.1:38085/?pgsql=order-db&username=orders&db=orders&ns=public&select=outbox) |
| `catalog-db` | `catalog` | [Обработанные события](http://127.0.0.1:38085/?pgsql=catalog-db&username=catalog&db=catalog&ns=public&select=processed_events), [остатки](http://127.0.0.1:38085/?pgsql=catalog-db&username=catalog&db=catalog&ns=public&select=products) |
| `payment-db` | `payment` | Платежи |
| `auth-db` | `auth` | Пользователи |

Найди один и тот же `event_id` в двух вкладках. Пока Kafka недоступна, у нового
события в `outbox` поле `published_at` пустое. После восстановления обнови обе
вкладки и проверь время публикации и результат обработки.

### Что показать на защите

Четыре сервиса и четыре PostgreSQL сохранены из второй работы. Оба сценария
задания используют один издатель и разные топики с ключом UUID соответствующей сущности.

| Команда в order-service | Событие и JSON Schema | Топик | Эффект в catalog-service |
| --- | --- | --- | --- |
| `POST /api/applications` с `{"requester":"student-203m"}` | [ApplicationCreated](eventing/schemas/ApplicationCreated.json) | `applications.created` | Строка в `notifications` |
| `POST /api/orders` с Bearer-токеном и `{"items":[{"product_id":1,"quantity":2}]}` | [OrderCreated](eventing/schemas/OrderCreated.json) | `orders.created` | Списание двух единиц товара |

Создай товар через `POST /api/products` с `{"name":"Keyboard","price":49.90,"stock":10}`.
Подставь полученный ID в заказ. Проверяй `stock` через `GET /api/products/{id}`.
Без начального остатка товар получает 100 единиц для совместимости с лабой №2.
При нехватке товара весь заказ остаётся без списания, в `processed_events.result`
появляется `INSUFFICIENT_STOCK`. При удалённом товаре результат `PRODUCT_MISSING`.
Статус оплаты по-прежнему независим от результата склада.

* [Заявка](order-service/internal/applications.go) или [заказ и строки](order-service/internal/repository.go)
  сохраняются вместе с событием в локальной транзакции. [Миграция](order-service/internal/migrations/004_created_events.sql)
  расширяет `kafka_outbox` из лабы №2 и даёт представление `outbox` с полями
  `id, event_id, event_type, aggregate_id, topic, payload, created_at, published_at`.
  `id` обозначает запись, `event_id` сохраняется при каждой доставке.
* [Издатель](eventing/outbox.go) выбирает неопубликованную запись с `FOR UPDATE SKIP LOCKED`.
  Он ждёт подтверждения Kafka с `RequireAll` и только потом ставит `published_at`.
  При ошибке транзакция издателя откатывается, следующая попытка через секунду.
* Если процесс упадёт между подтверждением и фиксацией, сообщение может прийти дважды.
  [Потребитель](catalog-service/internal/events.go) записывает `event_id` и эффект
  в [одной БД](catalog-service/internal/migrations/002_inventory.sql) за одну транзакцию.
  Повтор с тем же ключом возвращает `DUPLICATE`. Kafka offset подтверждается после обработки.

### Протокол проверки сбоев

[check.cmd](demo/part3/check.cmd) работает только с запущенным стендом №3.
Во время проверки он перезапускает сервис заказов и временно останавливает Kafka.
Каждый запуск создаёт отдельного пользователя и товар.

1. Временное ограничение в PostgreSQL отклоняет вставку в outbox только для тестовых данных.
   Оба POST возвращают 500. В таблицах заявок, заказов, строк и очереди остаётся по 0 записей теста.
2. При `OUTBOX_ENABLED=false` API принимает обе команды. Обе записи ожидают публикации,
   остаток равен 10. После включения издателя скрипт ждёт `published_at` и `APPLIED`, остаток равен 8.
3. Скрипт сбрасывает `published_at` у двух тестовых событий, дожидается повторной
   публикации и `DUPLICATE` в журнале потребителя. Уведомление одно, остаток равен 8.
4. При остановленной Kafka создаются ещё заявка и заказ. В журнале видны повторные
   попытки, обе записи остаются в очереди. После запуска брокера оба события обработаны,
   остаток равен 6. Успешная проверка заканчивается строкой `Part 3 OK`.

```powershell
docker compose -p microservices-demo-part3 exec order-db psql -U orders -c "SELECT id,event_id,event_type,aggregate_id,published_at FROM outbox ORDER BY id DESC LIMIT 10"
docker compose -p microservices-demo-part3 exec catalog-db psql -U catalog -c "SELECT * FROM processed_events ORDER BY processed_at DESC LIMIT 10"
docker compose -p microservices-demo-part3 exec catalog-db psql -U catalog -c "SELECT * FROM notifications ORDER BY created_at DESC LIMIT 5"
```

## Запуск лабораторных 1 и 2

Запусти Docker Desktop и открой `start.cmd` в обеих папках,
`demo/part1` и `demo/part2`. Те же команды из корня проекта в PowerShell:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\demo\part1\start.ps1
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\demo\part2\start.ps1
```

Каждый скрипт берёт снимок своей ветки Git и запускает отдельный Compose-проект
со своими базами. Для сценария покупки зарегистрируй пользователя и создай товар
в каждой лабораторной отдельно.

| Swagger | Лаба 1 | Лаба 2 |
| --- | --- | --- |
| Авторизация | [18081](http://localhost:18081/swagger/index.html) | [28081](http://localhost:28081/swagger/index.html) |
| Каталог | [18082](http://localhost:18082/swagger/index.html) | [28082](http://localhost:28082/swagger/index.html) |
| Оплата | [18083](http://localhost:18083/swagger/index.html) | [28083](http://localhost:28083/swagger/index.html) |
| Заказы | [18084](http://localhost:18084/swagger/index.html) | [28084](http://localhost:28084/swagger/index.html) |

Для демонстрации Kafka останови оплату во второй лабе, отправь запрос на
оплату через Swagger заказов и запусти оплату снова. Проверь статус через GET.

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\demo\part2\start.ps1 -Action stop-payment
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\demo\part2\start.ps1 -Action start-payment
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\demo\part2\start.ps1 -Action logs
```

У обоих скриптов есть `-Action ps` для проверки контейнеров и `-Action down`
для остановки своего проекта с сохранением данных.

Если первая сборка второй лабы зависает на скачивании Go-зависимостей внутри
Docker, запусти `demo\part2\start.cmd -LocalGo`. Этот режим использует
установленный на компьютере Go для сборки сервисов. Готовые образы
переиспользуются при следующем запуске.

## Part 2 · Асинхронная оплата через Kafka

Работают четыре сервиса из part 1, каждый со своей PostgreSQL.

| Сервис | Ответственность | Swagger |
| --- | --- | --- |
| auth-service | Регистрация, вход и профиль | [8081](http://localhost:8081/swagger/index.html) |
| catalog-service | Товары и корзина | [8082](http://localhost:8082/swagger/index.html) |
| order-service | Заказы, цены на момент покупки и статус | [8084](http://localhost:8084/swagger/index.html) |
| payment-service | Имитация оплаты | [8083](http://localhost:8083/swagger/index.html) |

```mermaid
flowchart LR
    User["Пользователь"] -->|"POST /api/orders/{id}/pay"| Order["Order Service"]
    Order -->|"PaymentRequested"| Requested["payments.requested"]
    Requested --> Payment["Payment Service"]
    Payment -->|"PaymentSucceeded / PaymentFailed"| Completed["payments.completed"]
    Completed --> Order
```

Создание заказа сохраняет данные синхронно через REST и возвращает `201`.
`POST /api/orders/{id}/pay` записывает запрос оплаты в outbox и возвращает
`202 Accepted`, пока заказ ожидает результат. Фоновый издатель отправляет
`PaymentRequested` через Kafka. Платёжный сервис сохраняет платёж и событие
результата в одной транзакции. Заказ обновляет статус на `PAID` или
`PAYMENT_FAILED` после получения результата через Kafka.

| Топик | Ключ | Партиции | Группа потребителей |
| --- | --- | --- | --- |
| `payments.requested` | UUID заказа | 3 | `payment-workers` |
| `payments.completed` | UUID заказа | 3 | `order-payment-results` |

JSON содержит `eventId`, `eventType`, `occurredAt`, `aggregateId` и `payload`.
Сумма передаётся целым числом в центах. Повтор запроса оплаты использует
одну запись outbox на заказ, а повтор события использует тот же платёж.
Потребители подтверждают offset после обработки в своей БД.

### Запуск

В PowerShell из корня репозитория:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\start.ps1
```

Скрипт собирает приложения, запускает PostgreSQL и Kafka, применяет миграции
и запускает сервисы. Kafka доступна на `localhost:9092`, внутри Compose — на
`kafka:29092`.

### Покупка через Swagger

1. Зарегистрируйтесь через `POST /api/register`, вызовите `POST /api/login`
   и скопируйте токен.
2. Создайте товар через `POST /api/products` с телом
   `{"name":"Клавиатура","price":49.90}`. Скопируйте его ID.
3. В Swagger заказов нажмите **Authorize** и введите `Bearer <токен>`.
   Вызовите `POST /api/orders` с телом
   `{"items":[{"product_id":1,"quantity":2}]}`, подставив свой ID товара.
4. Вызовите `POST /api/orders/{id}/pay` с UUID заказа. Затем
   `GET /api/orders/{id}` покажет итоговый статус после обработки события.

### Проверка отложенной оплаты

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\smoke-test.ps1
```

Проверка останавливает `payment-service`, дважды отправляет запрос оплаты
и подтверждает, что Kafka приняла его. После запуска сервиса заказ переходит
в `PAID`, а платёж с исходной ценой существует в единственном экземпляре.
Для нулевой суммы проверяется `PAYMENT_FAILED`. Скрипт выводит метаданные Kafka.
Контейнеры остаются запущенными, тестовые записи сохраняются.

```powershell
docker compose exec kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 --describe --topic payments.requested
docker compose exec kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 --describe --topic payments.completed
docker compose logs payment-service order-service
```
