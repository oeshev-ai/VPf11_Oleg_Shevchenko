# Пользователи (Go)

Тот же HTTP-сервис, что и Flask-приложение в корне репозитория: создание пользователей, чтение по id и список из пяти последних активных id. Данные пишутся в SQLite. Пароль в HTTP не принимается.

Нужен Go 1.26 или новее. Драйвер SQLite — `modernc.org/sqlite`, сборка без CGO.

## Запуск

Из каталога `golang`:

```bash
go run .
```

Сервер слушает `http://127.0.0.1:5000`. Файл `users.db` создаётся в текущем каталоге при старте.

Другой адрес и файл базы:

```bash
go run . -addr 127.0.0.1:8080 -db data\users.db
```

Сборка отдельного файла:

```bash
go build -o userserver.exe .
.\userserver.exe
```

Остановить сервер: Ctrl+C в том же терминале.

## Docker

Сборка из каталога `golang`. В контейнере сервер слушает `0.0.0.0:5000`, база лежит в `/data/users.db`.

```bash
docker build -t users-go .
docker run --rm -p 5000:5000 users-go
```

Чтобы база пережила перезапуск, смонтируйте каталог, доступный пользователю контейнера (uid 1000):

```bash
mkdir -p /var/lib/users
chown 1000:1000 /var/lib/users
docker run --rm -p 5000:5000 -v /var/lib/users:/data users-go
```

## Запросы

Машиночитаемое описание — [openapi.yaml](../openapi.yaml) в корне репозитория, OpenAPI 3.1.

Тело `POST /user` — JSON с заголовком `Content-Type: application/json`, не больше 1 МиБ. Ошибка разбора или проверки полей возвращает `400` и `{"error":"..."}`. Неизвестный id возвращает `404` и `{"error":"not found"}`. Тело больше 1 МиБ возвращает `413`.

### Создать пользователя

`POST /user`

```json
{"name": "Анна", "tags": ["admin"]}
```

Поле `tags` необязательно. К сохраняемому списку дописывается `"new"`. Пустое имя и `tags` не в виде списка строк отклоняются. Имена могут повторяться.

Ответ `201`:

```json
{"id": 1}
```

### Прочитать пользователя

`GET /user/<id>`

Ответ `200`:

```json
{"id": 1, "name": "Анна", "tags": ["admin", "new"]}
```

Нечисловой фрагмент пути отвечает `404` и `{"error":"not found"}`. Ноль, отрицательный id и id больше 9223372036854775807 отвечают `400`.

### Отметить активным

`POST /user/<id>/active`

Пользователь должен уже существовать. В памяти процесса хранятся пять последних id. Список не пишется в базу и очищается при перезапуске.

Ответ `200`:

```json
{"active": [1]}
```

### Список активных

`GET /active`

Ответ `200`:

```json
{"active": [1]}
```

Пример в PowerShell:

```powershell
Invoke-RestMethod http://127.0.0.1:5000/user -Method Post -ContentType "application/json" -Body '{"name":"Анна","tags":["admin"]}'
Invoke-RestMethod http://127.0.0.1:5000/user/1
Invoke-RestMethod http://127.0.0.1:5000/user/1/active -Method Post
Invoke-RestMethod http://127.0.0.1:5000/active
```

Тот же сценарий через curl:

```bash
curl -X POST http://127.0.0.1:5000/user -H "Content-Type: application/json" -d "{\"name\": \"Анна\", \"tags\": [\"admin\"]}"
curl http://127.0.0.1:5000/user/1
curl -X POST http://127.0.0.1:5000/user/1/active
curl http://127.0.0.1:5000/active
```

## Состав

| Путь | Назначение |
|---|---|
| `main.go` | Запуск. Флаги `-addr` и `-db`. |
| `internal/models` | Модель `User`. |
| `internal/routes` | Маршруты HTTP. |
| `internal/database` | Запись и чтение SQLite. |
| `internal/utils` | Проверка полей, хеш пароля, список активных id. |

`database.DB.StorePassword` записывает соль и PBKDF2-HMAC-SHA256 (200000 итераций) в таблицу `passwords`. Исходный пароль не сохраняется. Повторный вызов заменяет хеш. У этой операции нет HTTP-маршрута.

Схема:

```text
users(id INTEGER PRIMARY KEY, name TEXT NOT NULL, tags TEXT NOT NULL)
passwords(user_id INTEGER PRIMARY KEY, salt BLOB NOT NULL, password_hash BLOB NOT NULL)
```

`tags` хранится строкой JSON. `passwords.user_id` ссылается на `users.id`.

Проверка:

```bash
go test ./...
```
