# Blog Management System

Дипломный проект: REST API блог-платформы на Go — регистрация и вход (JWT),
посты, комментарии, отложенное логирование действий пользователей в файл
через канал и горутину, PostgreSQL, Docker.

## Технологический стек

- **Язык:** Go 1.21+ (модуль собирается под Go 1.26)
- **Роутер:** [chi](https://github.com/go-chi/chi)
- **БД:** PostgreSQL (драйвер pgx v5 через database/sql)
- **миграции:** [golang-migrate](https://github.com/golang-migrate/migrate)
- **Кэш / рейт-лимитинг:** Redis ([go-redis](https://github.com/redis/go-redis))
- **Аутентификация:** JWT HS256 ([golang-jwt/jwt/v5](https://github.com/golang-jwt/jwt))
- **Хеширование паролей:** bcrypt ([golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto/bcrypt))
- **Валидация:** [go-playground/validator/v10](https://github.com/go-playground/validator)
- **Конфигурация:** переменные окружения + .env ([godotenv](https://github.com/joho/godotenv))
- **Контейнеризация:** Docker, Docker Compose


## Быстрый старт

### 1. Подготовка

```bash
git clone <repo-url>
cd diplom
cp .env.example .env   # при необходимости поправьте значения
go mod download
```

### 2. Запуск БД и приложения

Dсё в Docker:

```bash
docker compose up -d # 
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


## Swagger / OpenAPI

Документация (OpenAPI) :

```
http://localhost:8080/swagger/index.html
```


## API эндпоинты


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


### Рейт-лимитинг

Запросы ограничены по частоте: до 100 запросов в минуту с одного IP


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

Коды ошибок: 
- 400 (валидация/некорректные параметры)
- 401 (нет/неверный токен, неверный пароль), 
- 403, 404 (не найдено), 
- 409 (email/username занят),
