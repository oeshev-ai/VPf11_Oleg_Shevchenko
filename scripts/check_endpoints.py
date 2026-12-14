"""Проверяет каждый HTTP-эндпоинт.

Адрес сервера — первый аргумент или переменная BASE_URL.
По умолчанию http://127.0.0.1:5000.
"""

from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request

BASE = (
    sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:5000")
).rstrip("/")


def call(method: str, path: str, body: dict | None, expect: int) -> dict:
    data = None if body is None else json.dumps(body).encode("utf-8")
    request = urllib.request.Request(
        BASE + path,
        data=data,
        headers={"Content-Type": "application/json", "Accept": "application/json"},
        method=method,
    )
    try:
        with urllib.request.urlopen(request) as response:
            status = response.status
            raw = response.read()
    except urllib.error.HTTPError as exc:
        status = exc.code
        raw = exc.read()
    except urllib.error.URLError as exc:
        raise SystemExit(f"нет соединения с {BASE}: {exc.reason}") from exc

    payload = decode_body(raw)
    if status != expect:
        raise SystemExit(f"{method} {path}: статус {status}, ожидался {expect}, тело {payload}")
    print(f"ok {method} {path} -> {status} {payload}")
    return payload


def decode_body(raw: bytes) -> dict:
    if not raw:
        return {}
    try:
        payload = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise SystemExit(f"ответ не JSON: {raw[:200]!r}") from exc
    if not isinstance(payload, dict):
        raise SystemExit(f"ожидался JSON-объект: {payload!r}")
    return payload


def main() -> None:
    created = call("POST", "/user", {"name": "Анна", "tags": ["admin"]}, 201)
    user_id = created["id"]

    user = call("GET", f"/user/{user_id}", None, 200)
    if user["name"] != "Анна" or user["tags"] != ["admin", "new"]:
        raise SystemExit(f"неверная запись пользователя: {user}")
    call("GET", "/user/999999", None, 404)

    call("POST", "/user", {"name": "   "}, 400)

    active = call("POST", f"/user/{user_id}/active", None, 200)
    if user_id not in active["active"]:
        raise SystemExit(f"id {user_id} нет в списке активных: {active}")
    call("POST", "/user/999999/active", None, 404)

    listed = call("GET", "/active", None, 200)
    if user_id not in listed["active"]:
        raise SystemExit(f"id {user_id} нет в GET /active: {listed}")

    bad_tags = call("POST", "/user", {"name": "Анна", "tags": ["admin", 1]}, 400)
    if bad_tags.get("error") != "tags must be a list of strings or None":
        raise SystemExit(f"неверный ответ на tags: {bad_tags}")

    negative = call("GET", "/user/-1", None, 400)
    if negative.get("error") != "user_id must be a positive int":
        raise SystemExit(f"неверный ответ на отрицательный id: {negative}")

    huge = call("GET", f"/user/{2**63}", None, 400)
    if huge.get("error") != "user_id must be a positive int":
        raise SystemExit(f"неверный ответ на большой id: {huge}")

    missing = call("GET", "/user/abc", None, 404)
    if missing.get("error") != "not found":
        raise SystemExit(f"неверный ответ на нечисловой id: {missing}")

    print("все эндпоинты ответили как ожидается")


if __name__ == "__main__":
    main()
