"""Проверка полей, хеш пароля и список активных id."""

from __future__ import annotations

import threading
from hashlib import pbkdf2_hmac
from secrets import token_bytes

PBKDF2_ROUNDS = 200_000
MAX_ACTIVE_USERS = 5
SQLITE_INT_MAX = 2**63 - 1

_active_lock = threading.Lock()
_active_users: list[int] = []


def require_name(name: object) -> str:
    """Возвращает имя, если это непустая строка."""
    if not isinstance(name, str) or not name.strip():
        raise ValueError("name must be a non-empty string")
    return name


def require_user_id(user_id: object) -> int:
    """Возвращает id, если это положительное целое в диапазоне SQLite INTEGER."""
    if (
        isinstance(user_id, bool)
        or not isinstance(user_id, int)
        or user_id < 1
        or user_id > SQLITE_INT_MAX
    ):
        raise ValueError("user_id must be a positive int")
    return user_id


def copy_tags(tags: list[str] | None) -> list[str]:
    """Копирует список строковых тегов и дописывает ``new``, не меняя список вызывающего."""
    if tags is None:
        stored: list[str] = []
    elif isinstance(tags, list) and all(isinstance(item, str) for item in tags):
        stored = list(tags)
    else:
        raise TypeError("tags must be a list of strings or None")
    stored.append("new")
    return stored


def hash_password(password: str) -> tuple[bytes, bytes]:
    """Возвращает соль и PBKDF2-HMAC-SHA256. Исходный пароль не сохраняется."""
    if not isinstance(password, str) or password == "":
        raise ValueError("password must be a non-empty string")
    salt = token_bytes(16)
    digest = pbkdf2_hmac("sha256", password.encode("utf-8"), salt, PBKDF2_ROUNDS)
    return salt, digest


def set_active(user_id: int) -> None:
    """Добавляет id и оставляет пять последних значений."""
    with _active_lock:
        _active_users.append(user_id)
        overflow = len(_active_users) - MAX_ACTIVE_USERS
        if overflow > 0:
            del _active_users[:overflow]


def get_active_users() -> list[int]:
    """Возвращает копию списка активных id."""
    with _active_lock:
        return list(_active_users)
