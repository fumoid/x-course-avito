# TripGo — лабораторная работа 4

Сервис ведёт поездки, принимает координаты и в фоне опрашивает устройства,
у которых давно не было свежей точки. Снаружи — HTTP и gRPC над одними usecase,
PostgreSQL, Kafka (события о завершении и команды на создание), Docker и
Push Service по gRPC. Внутри код разложен по слоям, покрыт тестами, проходит
линтер и отдаёт логи, метрики и трейсы в OpenTelemetry.

## Запуск

Нужны Go 1.24, make, Docker, `protoc` (Makefile качает его в `./bin`) и
[tripgoctl](https://github.com/course-go-autumn-2026/course-infra).
goose, oapi-codegen, mockgen, `protoc-gen-go` и `protoc-gen-go-grpc` уже
в `go.mod` как `go tool`.

golangci-lint **v2.5.0** ставится командой `make lint` через `go run`.

```sh
tripgoctl cluster start
tripgoctl environment start
tripgoctl connect
make migrate
make run
```

`environment start` кладёт в `.env` адрес базы, OTLP-коллектора, Push Service
и брокера. Makefile читает `.env.example`, потом `.env`. Обязательна только
`DATABASE_URL`.

HTTP на `:8080`, gRPC на `:9091`. Стоп — Ctrl+C, окружение —
`tripgoctl environment stop`.

```sh
make generate          # OpenAPI + protobuf + mockgen
make test              # go test -race, покрытие domain+usecase
make test-integration  # PostgreSQL (+ Kafka, если задан BROKER_BROKERS)
make lint              # golangci-lint v2.5.0
```

`make generate` из чистого клона:

1. `go tool oapi-codegen` — код из OpenAPI.
2. `protoc` + `protoc-gen-go` / `protoc-gen-go-grpc` — gRPC-контракты.
3. `go generate ./...` — моки `mockgen` рядом с `contract.go`.

Версия mockgen: `go.uber.org/mock v0.5.2` (`go tool mockgen`).

## Проверка

```sh
curl -i localhost:8080/health
curl -i localhost:8080/ready
```

Обе ручки: `200` и `{"status":"ok"}`.

```sh
curl -i -X POST localhost:8080/api/v1/trips \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
       "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
       "start_point":{"latitude":59.9398,"longitude":30.3146},
       "end_point":{"latitude":59.9290,"longitude":30.3626},
       "price":1450}'
```

Ожидается `201` и `Location`. Пока поездка active, тот же водитель получит `409 driver_busy`.
`id` из ответа:

```sh
TRIP_ID='<id>'
curl -i localhost:8080/api/v1/trips/$TRIP_ID
curl -i -X POST localhost:8080/api/v1/trips/$TRIP_ID/finish
curl -i -X POST localhost:8080/api/v1/trips/$TRIP_ID/finish
```

Второе завершение — `409 trip_completed`. Ошибки поездок — `application/problem+json` с полем `code`.

Пока поездка active, можно слать координаты и читать маршрут:

```sh
curl -i -X POST localhost:8080/api/v1/trips/$TRIP_ID/positions \
  -H 'Content-Type: application/json' \
  -d '{"coordinates":{"latitude":59.9343,"longitude":30.3351},
       "recorded_at":"2026-09-01T10:05:00Z"}'
curl -i localhost:8080/api/v1/trips/$TRIP_ID/positions
```

`201` и точка в ответе. Повтор `GET` отдаёт все точки, сортировка `recorded_at, id`.
Завершённая поездка больше не принимает координаты — `409 trip_completed`.

### gRPC

Нужен `grpcurl`. Те же операции, что у HTTP, без дублирования usecase.

```sh
grpcurl -plaintext localhost:9091 list
grpcurl -plaintext localhost:9091 list tripgo.trip.v1.TripService
grpcurl -plaintext -d '{"trip_id":"'$TRIP_ID'"}' \
  localhost:9091 tripgo.trip.v1.TripService/GetTrip
```

| Метод | Что делает |
|---|---|
| `CreateTrip` | создать поездку |
| `GetTrip` | прочитать поездку |
| `FinishTrip` | завершить поездку и опубликовать `trip.completed` |
| `AddPosition` | сохранить координату |
| `ListPositions` | маршрут; опционально `from` / `to` / `limit` |
| `WatchTripPositions` | server-stream: точки уходят подписчикам сразу после сохранения |

Health (`grpc.health.v1.Health/Check`) и reflection включены. Остановка —
`GracefulStop` в общем shutdown.

| Доменная ошибка | gRPC | HTTP |
|---|---|---|
| валидация | `INVALID_ARGUMENT` | `400` |
| `ErrTripNotFound` | `NOT_FOUND` | `404` |
| `ErrTripCompleted` | `FAILED_PRECONDITION` | `409` |
| `ErrDriverBusy` | `ALREADY_EXISTS` | `409` |
| прочее | `INTERNAL` | `500` |

Маппинг собран в `internal/grpc/domainerror`. HTTP и gRPC вызывают одни и
те же usecase; protobuf-типы в домен и usecase не протекают.

Push Service ходит только по gRPC (`PUSH_GRPC_ADDR`). HTTP-клиент удалён:
интерфейс `RequestPosition` тот же, usecase и пул воркеров не менялись.
Соединение одно на процесс, таймаут вызова — `PUSH_REQUEST_TIMEOUT`.
Коды `UNAVAILABLE`, `DEADLINE_EXCEEDED`, `RESOURCE_EXHAUSTED` различаются
в логе (`grpc_code`) и в `rpc.client.duration`.

### Kafka

Топики уже созданы окружением.

| Топик | Ключ | Кто пишет | Кто читает |
|---|---|---|---|
| `trip.events.v1` | `trip_id` | сервис при `finish` | внешние потребители |
| `trip.commands.v1` | `driver_id` | вы через Console | сервис, группа `trip-service` |
| `trip.commands.v1.dlq` | как у исходного | сервис | человек |

Ключ команды — `driver_id`: команды одного водителя попадают в одну партицию
и обрабатываются по порядку, иначе две «создай поездку» могут обогнать друг
друга и получить ложный `driver_busy`. Ключ события — `trip_id`: все события
одной поездки читаются по порядку. Случайный ключ это ломает; один ключ на
все сообщения сводит обработку к одной партиции.

Заголовки `trip.completed`: `event_type=trip.completed`, `event_id` (тот же,
что в теле), `content-type=application/json`. Плюс W3C `traceparent` /
`tracestate` для сквозного трейса.

```sh
curl -sS -X POST localhost:8080/api/v1/trips/$TRIP_ID/finish
rpk topic consume trip.events.v1 --num 1 --brokers "$BROKER_BROKERS"
```

Команды кладём через Redpanda Console (URL из `tripgoctl connect`):

1. валидная — появляется поездка;
2. та же с тем же `command_id` — второй поездки нет, `result=duplicate`;
3. битая — уезжает в DLQ, партиция не встаёт:

```sh
rpk topic consume trip.commands.v1.dlq --num 1 --brokers "$BROKER_BROKERS"
rpk group describe trip-service --brokers "$BROKER_BROKERS"
```

Оффсет коммитится вручную и только после обработки (или после DLQ).
Автокоммита нет. Создание поездки и вставка `command_id` в
`processed_commands` идут в одной транзакции: повтор at-least-once не
создаёт вторую поездку. Партиции обрабатываются независимо, внутри
партиции — по порядку. Остановка добирает текущее сообщение.

Необработанное сообщение уезжает в DLQ как есть плюс заголовки
`dlq.reason`, `dlq.error`, `dlq.original_topic`, `dlq.original_partition`,
`dlq.original_offset`, `dlq.occurred_at`. Отправка в DLQ логируется
уровнем `Error`. Ретраев в этой работе нет.

**Где теряется событие.** Публикация `trip.completed` идёт *после* коммита
транзакции завершения. Ошибка брокера не откатывает поездку: клиент получает
`200` / gRPC `OK`, в логе `Error`, в метрике `tripgo.events.published{result="error"}`.
Потеря: процесс умер между коммитом БД и `ProduceSync`; брокер отверг запись;
сообщение ушло, а потребитель его ещё не прочитал. Это закрывает transactional
outbox в работе 5.

Остановка брокера сервис не роняет: HTTP и gRPC продолжают отвечать,
consumer переподключается сам.

### Observability

Ссылки на Jaeger и Grafana печатает `tripgoctl connect`. После запроса:

- в логе есть `trace_id` / `span_id` и строка `request handled` или
  `grpc request handled`;
- в Jaeger тот же `trace_id`: корневой HTTP/gRPC-спан, SQL, publish/consume;
- сквозной трейс: `finish` → спан `publish` (`messaging.destination.name`) →
  заголовки Kafka → consumer продолжает тот же трейс спаном `consume`;
- в Grafana `http.server.request.duration`, `rpc.server.duration`,
  `rpc.client.duration`, `messaging.publish.duration`,
  `tripgo.events.published`, `tripgo.commands.consumed`, `tripgo.consumer.lag`.

Если коллектор недоступен, сервис продолжает отвечать.

`WatchTripPositions`: у поездки несколько подписчиков, у каждого свой буфер
`WATCH_BUFFER_SIZE`. Переполнение закрывает только медленного клиента
(`RESOURCE_EXHAUSTED`), остальных не тормозит. После `finish` и на shutdown
потоки закрываются. Лишних горутин на клиента нет: работает stream-горутина gRPC.

### Idempotency-Key

Сначала завершите поездку из примера, иначе будет `driver_busy`.

```sh
curl -i -X POST localhost:8080/api/v1/trips \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: 7f1c2a54-6d0e-4a3b-9f21-0c8e5b3a77d1' \
  -d '{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
       "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
       "start_point":{"latitude":59.9398,"longitude":30.3146},
       "end_point":{"latitude":59.9290,"longitude":30.3626},
       "price":1450}'
```

Первый раз — `201`. Повтор как есть — `200` и тот же id. С тем же ключом, но другой ценой — `409 idempotency_conflict`.

Ключ живёт 24 часа (`IDEMPOTENCY_TTL`). Повторы срок не продлевают. Когда протух — можно занять снова.

## Docker

Образ: `gcr.io/distroless/static-debian12:nonroot`, внутри только бинарь, не root.

```sh
docker build -f deploy/Dockerfile -t trip-service .
docker run --rm --network host --env-file .env trip-service
```

## Переменные

Полный список в `.env.example`. Обязательна только `DATABASE_URL`.

| Переменная | Дефолт | Зачем |
|---|---|---|
| DATABASE_URL | — | PostgreSQL |
| HTTP_ADDR | :8080 | listen HTTP |
| GRPC_ADDR | :9091 | listen gRPC |
| LOG_LEVEL | info | debug/info/warn/error |
| SHUTDOWN_TIMEOUT | 10s | остановка HTTP + gRPC + consumer + пул |
| HTTP_READ_TIMEOUT | 10s | |
| HTTP_READ_HEADER_TIMEOUT | 5s | |
| HTTP_WRITE_TIMEOUT | 15s | |
| HTTP_IDLE_TIMEOUT | 60s | |
| DATABASE_MAX_CONNS | 10 | |
| DATABASE_MIN_CONNS | 2 | |
| DATABASE_MAX_CONN_LIFETIME | 30m | |
| DATABASE_CONNECT_TIMEOUT | 5s | коннект и ping на старте |
| DATABASE_QUERY_TIMEOUT | 3s | запросы, begin/commit/rollback, /ready |
| IDEMPOTENCY_TTL | 24h | сколько живёт ключ |
| POSITION_CHECK_INTERVAL | 30s | период сканера устаревших поездок |
| POSITION_STALE_AFTER | 60s | сколько молчит поездка, прежде чем её опросить |
| POSITION_WORKERS | 4 | размер пула воркеров |
| POSITION_QUEUE_SIZE | 100 | ёмкость приоритетной очереди |
| POSITION_SCAN_BATCH_SIZE | 100 | размер порции keyset-выборки |
| PUSH_HTTP_URL | http://localhost:8090 | не используется, оставлен для совместимости env |
| PUSH_GRPC_ADDR | localhost:8091 | Push Service gRPC |
| PUSH_REQUEST_TIMEOUT | 1s | таймаут одного вызова Push |
| BROKER_BROKERS | localhost:19092 | Redpanda, список через запятую |
| TRIP_EVENTS_TOPIC | trip.events.v1 | исходящие события |
| TRIP_COMMANDS_TOPIC | trip.commands.v1 | входящие команды |
| TRIP_COMMANDS_DLQ_TOPIC | trip.commands.v1.dlq | DLQ |
| CONSUMER_GROUP | trip-service | группа consumer'а |
| WATCH_BUFFER_SIZE | 16 | буфер подписчика `WatchTripPositions` |
| KAFKA_PRODUCE_TIMEOUT | 5s | таймаут publish и DLQ |
| OTEL_SERVICE_NAME | trip-service | имя в логах и трейсах |
| OTEL_EXPORTER_OTLP_ENDPOINT | — | адрес коллектора из tripgoctl |
| OTEL_EXPORTER_OTLP_PROTOCOL | grpc | grpc или http/protobuf |
| OTEL_TRACES_SAMPLER | parentbased_always_on | always_on / always_off / traceidratio / parentbased_* |
| OTEL_RESOURCE_ATTRIBUTES | service.namespace=tripgo,deployment.environment=local | ресурс SDK |
| OTEL_SEMCONV_STABILITY_OPT_IN | http/dup | otelhttp: `http.server.request.duration` в секундах |

Нулевой таймаут или `MIN_CONNS > MAX_CONNS` — сервис не стартует.

## Архитектура

Слои из §4.1 задания. Зависимости направлены внутрь: транспорт знает usecase,
usecase знает домен, домен никого не знает.

```
cmd/trip-service          читает конфиг, container.New, ждёт сигнала
internal/config           env
internal/container        единственное место pgxpool.New и конструкторов
internal/domain/trip      статусы, Trip.Finish, доменные ошибки
internal/usecase/trip/{create,get,finish,position/{create,list}}
internal/http/trip/{create,get,finish,position/{create,list}}
internal/grpc/trip/{create,get,finish,position/{create,list},watch}
internal/worker/positions   сканер, куча, пул воркеров
internal/gateway/push       gRPC-клиент Push Service
internal/producer/tripcompleted  JSON-событие и hook поверх finish
internal/consumer/tripcommands   inbox, DLQ, ручной коммит
internal/infra/kafka        franz-go клиент и W3C carrier
internal/realtime/positions fan-out для WatchTripPositions
internal/http/domainerror / internal/grpc/domainerror
internal/http/middleware  Recover → Tracing → Logging → Metrics
internal/grpc/interceptor Recover → Logging → Metrics (+ otelgrpc)
internal/repository/trip
internal/infra/postgres   пул и SQL-tracer
internal/infra/postgres/transaction
internal/infra/telemetry  OTel SDK и slog
internal/generated        OpenAPI + protobuf
```

Отдельного `internal/model` нет: между слоями ходит `domain/trip.Trip`.

Интерфейсы зависимостей объявлены **неэкспортируемыми** в `contract.go` пакета-потребителя.
Моки генерирует mockgen в `mocks_test.go` рядом с кодом. Сборка вручную в
`container`, без DI-фреймворка и без `slog.Default()` в бизнес-коде.

`depguard` запрещает домену и usecase тянуть HTTP/gRPC/protobuf/pgx/squirrel/Kafka,
usecase — generated OpenAPI, HTTP- и gRPC-слоям — repository и infra.

Переход `active → completed` делает `Trip.Finish(at)` на реальном пути finish.
После успешного usecase hook публикует событие и закрывает watch-потоки.
Ошибка публикации клиента не касается.

## Решения

Изоляция Read Committed. Две активные поездки режет partial unique index
`trips_one_active_per_driver_idx`. TxManager.Do кладёт pgx.Tx в context, вложенный
Do вторую транзакцию не открывает. Поездка, история статусов и `processed_commands`
пишутся в одном Do.

Finish: домен решает, можно ли завершить; репозиторий делает `UPDATE ... WHERE status = 'active'`,
чтобы из двух параллельных завершился один.

JSON HTTP: сначала ключи (нет поля / null / extra / другой регистр — 400), потом decode.
Команда из Kafka неизвестные поля игнорирует — так можно добавлять поля, не ломая
уже читающих. Битый JSON и провал валидации — в DLQ.

HTTP-метрика длительности — только `otelhttp`. gRPC-длительность пишем сами
(`rpc.server.duration` / `rpc.client.duration`), трейс — `otelgrpc`.
SQL инструментируется на пуле своим `QueryTracer`.

Порядок HTTP-middleware из задания: Recover снаружи Tracing, поэтому в
`panic recovered` нет `trace_id`. gRPC: Recover → Logging → Metrics, трейс через
StatsHandler. Входящий `traceparent` читает стандартный W3C-пропагатор.

Имя сервиса в логах и трейсах одно — `OTEL_SERVICE_NAME`.

## Опрос устаревших поездок

Схема: **сканер → приоритетная куча → воркеры → Push Service**.

Раз в `POSITION_CHECK_INTERVAL` одна горутина-сканер читает активные поездки,
у которых `COALESCE(last_position_at, started_at)` старше `POSITION_STALE_AFTER`.
Время считается в SQL. Выборка идёт порциями `POSITION_SCAN_BATCH_SIZE` с keyset
по `(silent_since, id)`, без `OFFSET`. Первыми идут те, кто молчит дольше всех.
Тики не накладываются: следующий обход стартует только после текущего.

Постановка в очередь не блокируется. Результат каждой попытки виден в
`tripgo.stale_checks{result=queued|duplicate|dropped}`. Сколько строк прочитали
за тик — гистограмма `tripgo.stale_checks.rows_read`.

Очередь — не канал, а `container/heap` ёмкости `POSITION_QUEUE_SIZE`. Ключ
приоритета тот же: меньше `silent_since` — раньше в обработке, при равенстве
меньше `id`. Рядом `map[tripID]` под мьютексом: дедуп и отмена. В неё пишут
сканер, воркеры и `POST /positions`.

Если поездка уже в map — `duplicate`. Если есть место — `queued`. Если куча
полна, новая сравнивается с самой свежей: молчит дольше — вытесняет её
(`dropped` + Warn), иначе дропается сама. Первый `dropped` на тике останавливает
чтение следующих порций; следующий тик начинается с первой.

`POSITION_WORKERS` горутин живут с старта. Задачу ждут через `sync.Cond`, без
`Sleep`. Каждая обработка — `context.WithTimeout(..., PUSH_REQUEST_TIMEOUT)` и
gRPC `SendPush` с `kind=REQUEST_POSITION`. Спан воркера линкуется со спаном
проверки через span link, вызов Push — отдельный client-span. Ошибка Push
воркер не роняет.

Когда приходит координата, usecase после INSERT вызывает `Cancel` —
поездка честно удаляется из кучи, в `tripgo.position_requests{result=cancelled}`.
Воркер, который уже pop-нул задачу, перед Push проверяет map и в Push не идёт:
тоже `cancelled`. Fan-out после usecase отдаёт точку всем watch-подписчикам.

Выборка stale-поездок написана SQL-строкой, не squirrel: сравнение кортежа
`(COALESCE(last_position_at, started_at), id) > cursor` так проще, и Postgres
берёт index scan.

Остановка в пределах одного `SHUTDOWN_TIMEOUT`: HTTP `Shutdown` → закрыть
watch-потоки → gRPC `GracefulStop` → стоп consumer (добрать текущее сообщение)
→ стоп сканера → воркеры добирают кучу → закрыть Push и Kafka, пул БД, telemetry.
