# Бэкенд

REST API на Go: пользователи, товары, изображения и избранное. Полный Docker-запуск описан в [основном README](../README.md).

## Стек

| Что используется | Для чего |
|---|---|
| Gin | HTTP-маршруты и middleware |
| pgx + sqlc | PostgreSQL и Go-методы для SQL-запросов |
| goose | Миграции |
| koanf | Настройки из окружения |
| bcrypt | Хеширование паролей |
| golang-jwt | Access-токены |
| minio-go | Файлы и подписанные ссылки |
| zap | Логи |
| Prometheus client | Метрики |
| mockery + testify | Моки и юнит-тесты |
| Testcontainers | PostgreSQL и MinIO для интеграционных тестов |

Версия Go указана в `go.mod`, версии библиотек — в `go.mod` и `go.sum`.

## Структура и обработка запроса

```text
backend/
├── main.go
├── internal/
│   ├── auth/         # Регистрация, вход, токены и авторизация
│   ├── category/     # Категории
│   ├── product/      # Товары, изображения, избранное и каталог
│   ├── config/       # Настройки и их проверка
│   ├── db/           # Пул PostgreSQL и сгенерированный sqlc-код
│   ├── httpserver/   # Роутер, логи запросов и метрики
│   ├── storage/      # Клиент MinIO
│   └── search/       # Hunspell
├── sql/queries/
├── migrations/
├── integration/
└── assets/dictionaries/
```

```mermaid
flowchart LR
    Request[HTTP-запрос] --> Middleware[Авторизация, логи, метрики]
    Middleware --> Handler[Handler]
    Handler --> Service[Service]
    Service --> Store[Интерфейс хранилища]
    Store --> SQL[sqlc и pgx]
    SQL --> PG[(PostgreSQL)]
    Service --> Storage[Клиент MinIO]
    Storage --> MinIO[(MinIO)]
```

Обработчик читает запрос и выбирает HTTP-ответ. Сервис проверяет данные и права, затем вызывает хранилища. Интерфейсы позволяют подставить моки в тестах. Для категорий отдельный сервис не понадобился: обработчик просто получает список.

Часть методов сервисов сейчас находится в `model.go`. Имя файла не влияет на пакет, но это место можно привести в порядок позже.

## Авторизация

Пароль хранится как bcrypt-хеш. Access — JWT с алгоритмом HS256, ID пользователя в `sub` и сроком действия. По умолчанию он живёт 15 минут.

Refresh — случайная строка. В БД хранится её SHA-256-хеш, а не сам токен. По умолчанию срок — 7 дней.

```mermaid
sequenceDiagram
    participant Client as Клиент
    participant API as Go API
    participant DB as PostgreSQL
    Client->>API: Вход по email и паролю
    API->>DB: Найти пользователя
    API->>API: Проверить пароль и создать пару
    API->>DB: Сохранить хеш refresh
    API-->>Client: Access и refresh
    Client->>API: Обновить пару по refresh
    API->>DB: BEGIN
    API->>DB: Удалить действующий старый refresh, получить user_id
    API->>DB: Сохранить хеш нового refresh
    alt Оба запроса прошли
        API->>DB: COMMIT
        API->>API: Создать access для user_id
        API-->>Client: Новая пара токенов
    else Ошибка до подтверждения
        API->>DB: ROLLBACK
        API-->>Client: Ошибка
    end
```

Использовать один refresh дважды нельзя. Замена записи выполняется в транзакции. При выходе refresh удаляется, но уже выданный access работает до своего истечения.

## API

Полное описание полей и ответов — в [Swagger](http://localhost:8088/docs/). Спецификация: [openapi.json](../frontend/public/openapi.json).

| Метод | Путь | Что делает |
|---|---|---|
| POST | `/api/auth/register` | Регистрация |
| POST | `/api/auth/login` | Вход, получение пары токенов |
| GET | `/api/auth/me` | Текущий пользователь |
| POST | `/api/auth/refresh` | Новая пара токенов |
| POST | `/api/auth/logout` | Отзыв refresh |
| GET | `/api/categories` | Категории |
| GET | `/api/products` | Каталог |
| POST | `/api/products` | Создать товар |
| GET | `/api/products/mine` | Свои товары |
| GET | `/api/products/:id` | Один товар |
| PUT | `/api/products/:id` | Полностью обновить свой товар |
| DELETE | `/api/products/:id` | Удалить свой товар |
| GET | `/api/products/:id/images` | Изображения и ссылки |
| POST | `/api/products/:id/images` | Загрузить изображение |
| DELETE | `/api/products/:id/images/:image_id` | Удалить изображение |
| GET | `/api/favorites` | Своё избранное |
| POST | `/api/products/:id/favorite` | Добавить в избранное |
| DELETE | `/api/products/:id/favorite` | Убрать из избранного |

Для защищённых операций нужен `Authorization: Bearer <access_token>`. В Swagger вставляется только сам access. Для refresh и logout токен передаётся в JSON: `{"refresh_token":"..."}`.

Каталог и просмотр товара доступны без входа. Продавец берётся из токена, его нельзя назначить через тело запроса.

Пример поиска:

```bash
curl --get 'http://localhost:8088/api/products' \
  --data-urlencode 'q=телефон' \
  --data-urlencode 'category_id=1' \
  --data-urlencode 'min_price=1000' \
  --data-urlencode 'max_price=20000' \
  --data-urlencode 'sort=price_asc' \
  --data-urlencode 'limit=20' \
  --data-urlencode 'offset=0'
```

Каталог возвращает `{ "items": [...] }`, иногда с `corrected_search`. Остальные списки — массивы. Общего количества товаров в ответах нет. `limit` — от 1 до 100, `offset` — от 0. Цена 0 в фильтре отключает соответствующую границу.

Статусы ошибок: `400` — ввод, `401` — авторизация, `403` — чужой товар, `404` — не найдено, `409` — занятый email, `500` — внутренняя ошибка. Причина внутренней ошибки записывается в лог, а клиенту возвращается общее сообщение.

## Поиск

- `to_tsvector` и `plainto_tsquery` с настройкой `russian` учитывают формы слов в названии и описании.
- `ILIKE` сохраняет поиск по части названия и без учёта регистра.
- Для полнотекстового выражения создан GIN-индекс.
- Фильтры и сортировка задаются параметрами SQL, строки пользователя не подставляются в SQL-код.

GIN-индекс не ускоряет сам по себе `ILIKE '%строка%'`. Для большого каталога можно рассмотреть `pg_trgm` и проверить план через `EXPLAIN`.

Если на первой странице нет результатов, Hunspell предлагает исправления. Сервис проверяет их с теми же фильтрами и возвращает первый подходящий вариант. Это отдельное дополнение к полнотекстовому поиску. На следующих страницах клиент передаёт исправленный запрос.

## Изображения

JPEG и PNG от 1 байта до 5 МиБ. Тип определяется по содержимому, размер проверяется до и после чтения с ограничением. Полная проверка декодирования изображения сейчас не выполняется.

Файл передаётся как `multipart/form-data` в поле `image`, один файл на запрос. Лимит всего запроса — 6 МиБ: его превышение возвращает `413`. Слишком большой отдельный файл возвращает `400`.

Ключ имеет вид `products/<product_id>/<случайная строка>`. После загрузки создаётся запись в БД. Если она не сохранилась, сервис пытается удалить объект. Ошибка очистки тоже возвращается наверх.

В Docker внутренние операции идут на `minio:9000`, а ссылки подписываются для `MINIO_PUBLIC_ENDPOINT`, доступного браузеру. При удалении товара сервис удаляет файлы, затем товар. Связанные записи изображений и избранного удаляются через внешние ключи.

## Настройки и таймауты

koanf сначала загружает значения по умолчанию, затем окружение. Вложенность обозначается двумя подчёркиваниями: `MARKETPLACE_POSTGRES__QUERY_TIMEOUT=5s`.

| Переменная приложения | Значение по умолчанию |
|---|---|
| `MARKETPLACE_HTTP__ADDRESS` | `:8080` |
| `MARKETPLACE_HTTP__READ_TIMEOUT` | `10s` |
| `MARKETPLACE_HTTP__WRITE_TIMEOUT` | `10s` |
| `MARKETPLACE_HTTP__IDLE_TIMEOUT` | `60s` |
| `MARKETPLACE_POSTGRES__CONNECT_TIMEOUT` | `5s` |
| `MARKETPLACE_POSTGRES__QUERY_TIMEOUT` | `5s` |
| `MARKETPLACE_JWT__ACCESS_TTL` | `15m` |
| `MARKETPLACE_JWT__REFRESH_TTL` | `168h` |
| `MARKETPLACE_MINIO__OPERATION_TIMEOUT` | `10s` |

DSN PostgreSQL, JWT-секрет и ключи MinIO обязательны. Compose передаёт их из `.env` и своих настроек. Процесс Go сам `.env` не читает. Для изменения остальных настроек в контейнере добавь соответствующую переменную в `backend.environment` в `compose.yaml`.

Таймаут подключения задаётся в pgx. `statement_timeout` ограничивает отдельный SQL-запрос на стороне PostgreSQL, но не ожидание свободного соединения в пуле. Для Hunspell есть таймаут 2 секунды, для MinIO — настраиваемый таймаут операций.

## Локальная разработка

Нужны Go версии из `go.mod`, Hunspell и работающие PostgreSQL/MinIO. На Ubuntu Hunspell устанавливается через `sudo apt install hunspell`.

Сначала можно запустить весь проект через Docker: он применит миграции и подготовит бакет. Локальный Go-сервер на 8080 сможет работать рядом с контейнерным API на 8081.

Из корня проекта:

```bash
set -a
source .env
set +a

export PGHOST=localhost
export PGPORT="$POSTGRES_PORT"
export PGDATABASE="$POSTGRES_DB"
export PGUSER="$POSTGRES_USER"
export PGPASSWORD="$POSTGRES_PASSWORD"
export MARKETPLACE_POSTGRES__DSN="host=localhost port=$POSTGRES_PORT sslmode=disable"
export MARKETPLACE_JWT__SECRET="$JWT_SECRET"
export MARKETPLACE_MINIO__ENDPOINT="localhost:$MINIO_API_PORT"
export MARKETPLACE_MINIO__ACCESS_KEY="$MINIO_ROOT_USER"
export MARKETPLACE_MINIO__SECRET_KEY="$MINIO_ROOT_PASSWORD"
export MARKETPLACE_MINIO__BUCKET="$MINIO_BUCKET"

cd backend
go run .
```

После изменения SQL выполни из `backend`:

```bash
"$(go env GOPATH)/bin/sqlc" generate
```

Для новой миграции и обновления моков:

```bash
"$(go env GOPATH)/bin/goose" -dir migrations -s create migration_name sql
"$(go env GOPATH)/bin/mockery" --config .mockery.yml
```

В Docker goose v3.30.2 уже установлен. Для локальной генерации используется mockery v3.9.2. Версия sqlc отдельно не закреплена.

## Тесты

Из `backend`:

```bash
go test ./...
go test -race ./...
go vet ./...
```

Из корня проекта:

```bash
sudo docker compose --profile test run --build --rm tests
```

Нужен образ `marketplace-minio:local`; он появляется после запуска проекта или `sudo docker compose build minio`.

Юнит-тесты используют моки mockery. Интеграционный набор поднимает временные PostgreSQL и MinIO и применяет настоящие миграции. Проверяются авторизация, права владельца, поиск и фильтры, пагинация, избранное, загрузка и удаление файлов, подписанные ссылки, ротация refresh и откат транзакции. Проверка с `pg_sleep` подтверждает работу `statement_timeout`.

Интеграционные тесты отделены тегом `integration`, поэтому обычный `go test ./...` не требует Docker. При доступном текущему пользователю Docker можно запустить их напрямую из `backend`:

```bash
go test -tags=integration -count=1 -timeout=10m -v ./integration
```

## Логи и метрики

zap пишет события запуска и причины внутренних ошибок. Middleware записывает метод, путь, статус и длительность запроса. Пароли, тела запросов и токены специально в логи не добавляются.

Метрики доступны на `/metrics` у бэкенда. Prometheus собирает их по `backend:8080/metrics`, Grafana показывает запросы в секунду, статусы, долю 5xx, среднее время, p95, память и горутины. Через Nginx сайта `/metrics` не проксируется.

## Что можно улучшить

PostgreSQL и MinIO не участвуют в одной транзакции: при частичном сбое могут остаться записи без файла или объекты без нужной записи. Также пока нет общего дедлайна HTTP-операции, graceful shutdown, фоновой очистки истёкших refresh и поиска с ранжированием.
