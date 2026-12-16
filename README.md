# Blog Management System

Дипломный проект: REST API блог-платформы на Go — регистрация и вход (JWT),
посты, комментарии, отложенное логирование действий пользователей в файл
через канал и горутину, PostgreSQL, Docker.

## Технологический стек

- **Язык:** Go 1.21+ (модуль собирается под Go 1.26)
- **Роутер:** [chi](https://github.com/go-chi/chi)
- **БД:** PostgreSQL (драйвер pgx v5 через database/sql), миграции [golang-migrate](https://github.com/golang-migrate/migrate)
- **Кэш / рейт-лимитинг:** Redis ([go-redis](https://github.com/redis/go-redis))
- **Аутентификация:** JWT HS256 ([golang-jwt/jwt/v5](https://github.com/golang-jwt/jwt))
- **Хеширование паролей:** bcrypt ([golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto/bcrypt))
- **Валидация:** [go-playground/validator/v10](https://github.com/go-playground/validator)
- **Конфигурация:** переменные окружения + .env ([godotenv](https://github.com/joho/godotenv))
- **Контейнеризация:** Docker, Docker Compose

## Структура проекта

```
main.go                 точка входа: роутер, DI, graceful shutdown
internal/
  config/               загрузка конфигурации из env
  errors/apperrors/     сентинел-ошибки домена
  handler/              HTTP-хендлеры (auth, posts, comments) + маппинг ошибок
  logger/               EventLogger: канал + горутина-воркер, запись в log.txt
  middleware/           аутентификация (JWT), логирование, recovery, CORS
  model/                модели данных и DTO с валидацией
  repository/           слой доступа к данным (PostgreSQL)
  service/              бизнес-логика (users, posts, comments)
migrations/             SQL-миграции (применяются автоматически при старте)
pkg/
  auth/                 JWT-менеджер (выпуск и проверка токенов)
  database/             подключение к PostgreSQL, миграции
```

## Быстрый старт

### 1. Подготовка

```bash
git clone <repo-url>
cd diplom
cp .env.example .env   # при необходимости поправьте значения
go mod download
```

### 2. Запуск БД и приложения

Вариант А — всё в Docker:

```bash
docker compose up --build   # postgres + api
```

Вариант Б — локальный запуск (БД в Docker):

```bash
docker compose up -d postgres
go run main.go
```

Приложение доступно на http://localhost:8080.
Миграции применяются автоматически при старте (таблица schema_migrations
гарантирует однократное применение каждого файла).

### 3. Остановка

```bash
docker compose down          # остановить контейнеры
docker compose down -v       # удалить ещё и данные БД
```

## Миграции

Миграции управляются [golang-migrate](https://github.com/golang-migrate/migrate).
Схема БД описывается парами файлов `*.up.sql` / `*.down.sql` в каталоге `migrations/`:

```
000001_init_schema.up.sql        создание таблиц users, posts, comments
000002_add_foreign_keys.up.sql   внешние ключи (author_id, post_id)
000003_create_indexes.up.sql     индексы для выборок по email, author_id, post_id
```

Миграции применяются автоматически при старте приложения (до запуска сервера).
Состояние хранится в служебной таблице `schema_migrations` (версия + флаг `dirty`):
каждая миграция выполняется ровно один раз, в порядке номеров версий.

Чтобы добавить изменение схемы, положите новую пару файлов вида
`000004_description.up.sql` / `000004_description.down.sql` в `migrations/` и
перезапустите приложение (`go run main.go` или `docker compose up --build`).

## Swagger / OpenAPI

Интерактивная документация (OpenAPI) доступна после старта приложения:

```
http://localhost:8080/swagger/index.html
```

Спецификация (`docs/swagger.json`, `docs/swagger.yaml`) встроена в бинарник.
Для авторизации в Swagger UI используйте кнопку «Authorize» и вставьте токен
из `/login` или `/register` (в формате `Bearer <token>` или просто сам токен).

## API эндпоинты

Все эндпоинты доступны и в корне (`POST /register`), и под префиксом `/api`
(`POST /api/register`). Все ответы — JSON.

### Публичные

```
GET    /health                /api/health              -> {"status":"ok"}
POST   /register              /api/register            регистрация -> 201 + токен
POST   /login                 /api/login               вход -> 200 + токен
GET    /posts                 /api/posts               список постов (limit, offset)
GET    /posts/{id}            /api/posts/{id}          пост по ID
GET    /posts/author/{id}     /api/posts/author/{id}   посты автора (limit, offset)
GET    /posts/{id}/comments   /api/posts/{id}/comments комментарии поста
```

### Защищённые (заголовок `Authorization: Bearer <token>`)

```
POST   /posts                 /api/posts               создать пост -> 201
POST   /posts/{id}/comments   /api/posts/{id}/comments создать комментарий -> 201
GET    /profile               /api/profile             профиль текущего пользователя
```

### Пагинация

`GET /posts?limit=10&offset=0` — limit 1..100 (по умолчанию 10), offset >= 0.

### Рейт-лимитинг

Все запросы ограничены по частоте: до 100 запросов в минуту с одного IP
(фиксированное окно, хранится в Redis). При превышении возвращается
`429 Too Many Requests` с заголовком `Retry-After`. Задержка повтора растёт
логарифмически с количеством нарушений (максимум 60 секунд).

## Примеры запросов

```bash
# Health check
curl http://localhost:8080/api/health

# Регистрация -> 201, в ответе JWT-токен
curl -X POST http://localhost:8080/api/register \
  -H 'Content-Type: application/json' \
  -d '{"username":"testuser","email":"test@example.com","password":"password123"}'

# Вход
curl -X POST http://localhost:8080/api/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"test@example.com","password":"password123"}'

# Создание поста (требуется токен)
curl -X POST http://localhost:8080/api/posts \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"title":"My first post","content":"Hello, world!"}'

# Список постов с пагинацией
curl 'http://localhost:8080/api/posts?limit=10&offset=0'

# Комментарий к посту 1 (требуется токен)
curl -X POST http://localhost:8080/api/posts/1/comments \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"content":"Great post!"}'

# Комментарии поста 1
curl http://localhost:8080/api/posts/1/comments

# Профиль текущего пользователя
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/profile
```

## Формат ответов

Посты и комментарии возвращаются вместе с объектом автора:

```json
{
  "id": 1,
  "title": "My first post",
  "content": "Hello, world!",
  "author_id": 1,
  "author": {"id": 1, "username": "testuser", "email": "test@example.com", "created_at": "..."},
  "created_at": "2026-12-17T12:00:00Z"
}
```

Списки:

```json
{"posts": [...], "total": 42, "limit": 10, "offset": 0}
```

Ошибки:

```json
{"error": "Bad Request", "message": "invalid post id"}
```

Коды: 400 (валидация/некорректные параметры), 401 (нет/неверный токен,
неверный пароль), 403, 404 (не найдено), 409 (email/username занят),
500 (внутренняя ошибка).

## Отложенное логирование действий

При создании поста или комментария хендлер отправляет строку-событие в канал:

```
user 5 created post 12
user 5 created comment 7
```

Отдельная горутина-воркер читает события из канала (буфер 100) и с задержкой
~1.5 секунды пишет их в файл `log.txt` в формате `[время] событие`.
Отправка события неблокирующая: при переполнении буфера событие
сбрасывается с предупреждением в консоль. При остановке сервера (SIGINT/
SIGTERM) воркер корректно дописывает накопившиеся события уже без задержки
и завершает работу.

## Конфигурация (.env)

```env
# PostgreSQL (сервис postgres в docker-compose)
PG_USER=orbital
PG_PASSWORD=orbital
PG_DB=orbital

# Сервер
SERVER_HOST=0.0.0.0
SERVER_PORT=8080

# Redis (рейт-лимитинг)
REDIS_ADDR=localhost:6379

# JWT
JWT_SECRET=dev-secret-change-me
JWT_EXPIRY_HOURS=24

# БД для локального запуска (в docker compose подставляется автоматически)
DB_HOST=localhost
DB_PORT=5433
DB_USER=orbital
DB_PASSWORD=orbital
DB_NAME=orbital
DB_SSLMODE=disable

# Лог событий
EVENT_LOG_PATH=log.txt
```

## Полезные команды

```bash
go build ./...        # сборка
go vet ./...         # статический анализ
gofmt -l .           # проверка форматирования
go run main.go       # локальный запуск
docker compose up --build  # запуск в Docker
tail -f log.txt      # просмотр лога событий
```
