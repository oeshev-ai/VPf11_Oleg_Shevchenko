# Пользователи

Небольшой сервис на Flask: создаёт пользователей, читает их по id и ведёт короткий список активных id. Данные лежат в SQLite, пароли в HTTP API не принимаются.

## Состав

| Файл | Назначение |
|---|---|
| `api.py` | Точка входа. Объект приложения — `app`. |
| `app/models.py` | Модель `User`. |
| `app/routes.py` | Маршруты Flask. |
| `app/database.py` | Запись и чтение SQLite. |
| `app/utils.py` | Проверка полей, хеш пароля, список активных id. |
| `requirements.txt` | Внешняя зависимость: Flask. |
| `users.db` | Файл базы. Создаётся в текущем каталоге при первом обращении. |

Нужен Python 3.10 или новее. SQLite входит в стандартную библиотеку.

## Установка

Из каталога проекта:

```bash
python -m venv .venv
.venv\Scripts\activate
pip install -r requirements.txt
```

На macOS и Linux виртуальное окружение включается командой `source .venv/bin/activate`.

## Запуск

```bash
flask --app api run
```

Сервер слушает `http://127.0.0.1:5000`. Каталог, из которого запущена команда, становится местом файла `users.db`.

## Docker

Образ собирается из корня репозитория и запускает приложение через Gunicorn на порту 5000. Внутри контейнера один процесс, потому что список активных id хранится в памяти.

Локально:

```bash
docker build -t users .
docker run --rm -p 5000:5000 users
```

На сервере та же пара команд. Чтобы база пережила перезапуск контейнера, заранее создайте файл и отдайте его пользователю контейнера (uid 1000):

```bash
mkdir -p /var/lib/users
touch /var/lib/users/users.db
chown 1000:1000 /var/lib/users/users.db
docker run --rm -p 5000:5000 -v /var/lib/users/users.db:/app/users.db users
```

Проверка всех эндпоинтов, когда сервер уже слушает порт:

```bash
python scripts/check_endpoints.py http://127.0.0.1:5000
```

Другой адрес передаётся аргументом или переменной `BASE_URL`.

## HTTP API

Машиночитаемое описание — [openapi.yaml](openapi.yaml), OpenAPI 3.1.

Тело запросов — JSON, не больше 1 МиБ. Ошибка валидации возвращает `400` и `{"error": "..."}`. Ноль, отрицательный id и id больше 9223372036854775807 тоже возвращают `400`. Неизвестный id и нечисловой фрагмент пути возвращают `404` и `{"error": "not found"}`. Слишком большое тело возвращает `413`.

### Создать пользователя

`POST /user`

```json
{"name": "Анна", "tags": ["admin"]}
```

Поле `tags` необязательно. К сохраняемому списку всегда дописывается `"new"`. Пустое имя и `tags` не в виде списка отклоняются.

Ответ `201`:

```json
{"id": 1}
```

Имена могут повторяться. У каждой записи свой id.

### Прочитать пользователя

`GET /user/<id>`

Ответ `200`:

```json
{"id": 1, "name": "Анна", "tags": ["admin", "new"]}
```

Путь с нечисловым id отвечает `404` и `{"error": "not found"}`.

### Отметить активным

`POST /user/<id>/active`

Пользователь должен уже существовать. В памяти процесса хранятся пять последних id; более старые вытесняются. Список не пишется в базу и очищается при перезапуске.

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

Пример:

```bash
curl -X POST http://127.0.0.1:5000/user -H "Content-Type: application/json" -d "{\"name\": \"Анна\", \"tags\": [\"admin\"]}"
curl http://127.0.0.1:5000/user/1
curl -X POST http://127.0.0.1:5000/user/1/active
curl http://127.0.0.1:5000/active
```

## Слои

Функции базы можно вызывать без Flask. Файл базы — `database.DB_PATH` (`users.db` в текущем каталоге). Таблицы создаются при первом обращении.

| Функция | Результат |
|---|---|
| `database.add_user(name, tags=None)` | Новый id (`int`). В базу попадает копия `tags` с добавленным `"new"`. |
| `database.get_user_by_id(user_id)` | Объект `User` или `None`. |
| `database.get_user_by_name(name)` | То же для первого совпадения по имени, либо `None`. |
| `database.store_password(user_id, password)` | Соль и PBKDF2-HMAC-SHA256 (200000 итераций) в таблицу `passwords`. Исходный пароль не сохраняется. Повторный вызов заменяет хеш. Для неизвестного id — `LookupError`. |
| `utils.set_active(user_id)` | Добавляет id в общий список и оставляет пять последних. |
| `utils.get_active_users()` | Копия этого списка. |

`store_password` есть только в `app/database.py`. Отдельного маршрута для пароля и проверки пароля нет.

Схема:

```text
users(id INTEGER PRIMARY KEY, name TEXT NOT NULL, tags TEXT NOT NULL)
passwords(user_id INTEGER PRIMARY KEY, salt BLOB NOT NULL, password_hash BLOB NOT NULL)
```

`tags` хранится строкой JSON. `passwords.user_id` ссылается на `users.id`.
