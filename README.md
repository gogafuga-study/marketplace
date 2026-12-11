

Небольшой маркетплейс на Go. Можно зарегистрироваться, выложить товар с фотографиями, найти нужный товар и добавить его в избранное.

## Что есть

- Регистрация, вход, JWT и refresh-токены.
- Создание, редактирование и удаление своих товаров.
- Категории, поиск, фильтры по цене, сортировка и пагинация.
- Несколько фотографий у товара, хранение в MinIO.
- Избранное и список своих товаров.
- Фронтенд на React и TypeScript.
- Swagger, логи через zap, Prometheus и Grafana.
- Юнит-тесты, интеграционные тесты через Testcontainers и workflow GitHub Actions.

## Запуск

Для запуска нужны Docker и Docker Compose. Go, Node.js и Hunspell отдельно устанавливать не нужно.

```bash
git clone https://github.com/gogafuga-study/marketplace.git
cd marketplace
cp .env.example .env
```

Это команды для первого запуска. Если `.env` уже есть, не заменяй его: там лежат твои настройки.

В `.env` замени `JWT_SECRET` случайной строкой. Получить её можно так:

```bash
openssl rand -hex 32
```

Остальные значения из примера подходят для локального запуска. Пароли в `.env.example` нужны только для разработки. Сам `.env` в Git не попадает.

Дальше из корня проекта:

```bash
sudo docker compose up -d --build --wait
```

Если Docker работает без `sudo`, его можно убрать. Первая сборка может занять несколько минут: кроме приложения собирается MinIO из исходников, закреплённых по commit SHA. Следующие сборки используют кеш.

Миграции применяются автоматически. Отдельный контейнер создаёт приватный бакет. После выполнения `migrate` и `minio-init` завершаются — `Exited (0)` для них нормально.

На чистой базе уже будут категории, но не будет пользователей и товаров. Зарегистрируйся на сайте и создай свой товар.

| Что открыть | Адрес |
|---|---|
| Сайт | http://localhost:8088 |
| Swagger | http://localhost:8088/docs/ |
| API напрямую | http://localhost:8081/api |
| MinIO Console | http://localhost:9001 |
| Prometheus | http://localhost:9090 |
| Grafana | http://localhost:3000 |

Grafana: логин `marketplace`, пароль `marketplace-grafana-dev` из примера. Дашборд **DANIILberries — API** добавляется автоматически.

MinIO: значения `MINIO_ROOT_USER` и `MINIO_ROOT_PASSWORD` из `.env`. В примере это `marketplace` и `marketplace-minio-dev`.

## Как всё связано

```mermaid
flowchart LR
    Browser[Браузер] --> Nginx["Nginx: сайт и Swagger"]
    Nginx -->|/api| API[Go API]
    API --> PG[(PostgreSQL)]
    API --> MinIO[(MinIO)]
    Browser -->|Подписанная ссылка на фото| MinIO
    Prometheus[Prometheus] -->|GET /metrics| API
    Grafana[Grafana] -->|Запрос метрик| Prometheus
```

В Docker сервисы обращаются друг к другу по именам: `backend:8080`, `postgres:5432`, `minio:9000`. Порты из таблицы — для доступа с компьютера.

## База данных

```mermaid
erDiagram
    users ||--o{ products : seller_id
    categories ||--o{ products : category_id
    products ||--o{ product_images : product_id
    users ||--o{ favorites : user_id
    products ||--o{ favorites : product_id
    users ||--o{ refresh_tokens : user_id

    users {
        bigint id PK
        text email UK
        text username
        text password_hash
        timestamptz created_at
    }
    categories {
        bigint id PK
        text name UK
    }
    products {
        bigint id PK
        bigint seller_id FK
        bigint category_id FK
        text title
        text description
        bigint price
        timestamptz created_at
        timestamptz updated_at
    }
    product_images {
        bigint id PK
        bigint product_id FK
        text object_key UK
        text content_type
        bigint size_bytes
        timestamptz created_at
    }
    favorites {
        bigint user_id PK,FK
        bigint product_id PK,FK
        timestamptz created_at
    }
    refresh_tokens {
        bigint id PK
        bigint user_id FK
        text token_hash UK
        timestamptz expires_at
        timestamptz created_at
    }
```

У `favorites` составной ключ из пользователя и товара. Поэтому повторное добавление не создаёт дубликат. Цена хранится целым числом в рублях.

Файлы находятся в MinIO, а в PostgreSQL — ключи и информация о них. Бакет приватный, API выдаёт подписанные ссылки на 15 минут.

## Тесты

Обычные тесты бэкенда выполняются из `backend`. Нужен Go версии из `backend/go.mod`:

```bash
cd backend
go test ./...
```

Интеграционные тесты выполняются из корня:

```bash
sudo docker compose --profile test run --build --rm tests
```

Они создают отдельные временные PostgreSQL и MinIO. Рабочие товары и фотографии не затрагиваются. Если проект ещё не собирался, сначала выполни `sudo docker compose build minio`.

Для тестов фронта нужен Node.js 22.12+:

```bash
cd frontend
npm ci
npm test
```

GitHub Actions настроен на push и pull request: проверяет Go-код, запускает тесты с `-race`, собирает бэкенд и фронт, отдельно запускает интеграционные тесты. Результат запуска смотри во вкладке Actions репозитория.

## Полезные команды

Все команды ниже — из корня проекта.

```bash
# Состояние контейнеров
sudo docker compose ps -a

# Логи бэкенда
sudo docker compose logs -f backend

# Пересобрать бэкенд после изменения Go-кода
sudo docker compose up -d --build --no-deps --wait backend

# Пересобрать фронт или Swagger
sudo docker compose up -d --build --no-deps --wait frontend

# Остановить проект, сохранив данные
sudo docker compose stop

# Запустить уже собранный проект
sudo docker compose up -d --wait
```

После добавления миграции используй полный запуск с `--build`, чтобы сначала обновилась схема БД. Пересборка одного бэкенда с `--no-deps` миграции не запускает.

PostgreSQL, MinIO и мониторинг сохраняют данные в именованных Docker volumes. Для обычной остановки удалять эти тома не нужно.

Если порт занят, измени его в `.env`. При изменении `MINIO_API_PORT` поменяй также порт в `MINIO_PUBLIC_ENDPOINT`: это адрес MinIO для браузера.

## Структура

```text
marketplace/
├── backend/          # Go API, SQL, миграции и тесты
├── frontend/         # React, Swagger и Nginx
├── deploy/
│   ├── minio/        # Сборка MinIO и mc
│   └── monitoring/   # Prometheus и Grafana
├── .github/workflows/ci.yml
├── .env.example
└── compose.yaml
```

Подробнее: [бэкенд](backend/README.md) и [фронтенд](frontend/README.md).

## Ограничения

- PostgreSQL и MinIO не участвуют в одной транзакции. При сбое между удалением файла и записи данные могут разойтись.
- Исправление опечаток рассчитано на отдельные слова и первую страницу поиска.
- Ссылки с `localhost` работают на компьютере, где запущен проект. Для другого устройства понадобится доступный ему адрес MinIO и настройка сетевого доступа.
- HTTPS, оплата, доставка и корзина не реализованы.

Фронтенд сделан с помощью AI. Бэкенд разрабатывался самостоятельно с помощью объяснений и ревью; часть тестов и инфраструктуры подготовлена с помощью AI.
