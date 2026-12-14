"""Запись и чтение пользователей в SQLite."""

from __future__ import annotations

import json
import sqlite3
import threading
from contextlib import contextmanager
from pathlib import Path

from app.models import User
from app.utils import copy_tags, hash_password, require_name, require_user_id

DB_PATH = Path("users.db")

_db_lock = threading.Lock()


def _connect() -> sqlite3.Connection:
    conn = sqlite3.connect(DB_PATH, timeout=5.0)
    conn.row_factory = sqlite3.Row
    conn.execute("PRAGMA foreign_keys = ON")
    return conn


def _ensure_schema(conn: sqlite3.Connection) -> None:
    conn.execute(
        """
        CREATE TABLE IF NOT EXISTS users (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT NOT NULL,
            tags TEXT NOT NULL
        )
        """
    )
    conn.execute(
        """
        CREATE TABLE IF NOT EXISTS passwords (
            user_id INTEGER PRIMARY KEY,
            salt BLOB NOT NULL,
            password_hash BLOB NOT NULL,
            FOREIGN KEY (user_id) REFERENCES users(id)
        )
        """
    )


@contextmanager
def _transaction():
    with _db_lock:
        conn = _connect()
        try:
            _ensure_schema(conn)
            yield conn
            conn.commit()
        except Exception:
            conn.rollback()
            raise
        finally:
            conn.close()


def add_user(name: str, tags: list[str] | None = None) -> int:
    """Добавляет пользователя и возвращает его числовой id."""
    checked_name = require_name(name)
    payload = json.dumps(copy_tags(tags), ensure_ascii=False)
    with _transaction() as conn:
        cur = conn.execute(
            "INSERT INTO users (name, tags) VALUES (?, ?)",
            (checked_name, payload),
        )
        row_id = cur.lastrowid
    if row_id is None:
        raise RuntimeError("SQLite did not return a row id")
    return int(row_id)


def get_user_by_id(user_id: int) -> User | None:
    """Возвращает пользователя по id. Если записи нет, возвращает None."""
    checked_id = require_user_id(user_id)
    return _fetch_user("SELECT id, name, tags FROM users WHERE id = ?", (checked_id,))


def get_user_by_name(name: str) -> User | None:
    """Возвращает запись с таким именем и наименьшим id либо None."""
    return _fetch_user(
        "SELECT id, name, tags FROM users WHERE name = ? ORDER BY id LIMIT 1",
        (name,),
    )


def store_password(user_id: int, password: str) -> None:
    """Сохраняет соль и хеш пароля. Повторный вызов заменяет предыдущую запись."""
    checked_id = require_user_id(user_id)
    salt, digest = hash_password(password)
    with _transaction() as conn:
        exists = conn.execute(
            "SELECT 1 FROM users WHERE id = ?",
            (checked_id,),
        ).fetchone()
        if exists is None:
            raise LookupError(f"user {checked_id} does not exist")
        conn.execute(
            """
            INSERT INTO passwords (user_id, salt, password_hash)
            VALUES (?, ?, ?)
            ON CONFLICT(user_id) DO UPDATE SET
                salt = excluded.salt,
                password_hash = excluded.password_hash
            """,
            (checked_id, salt, digest),
        )


def _fetch_user(query: str, params: tuple) -> User | None:
    with _transaction() as conn:
        row = conn.execute(query, params).fetchone()
    if row is None:
        return None
    return User(id=row["id"], name=row["name"], tags=_load_tags(row["tags"]))


def _load_tags(raw: str) -> list[str]:
    parsed = json.loads(raw)
    if not isinstance(parsed, list) or any(not isinstance(item, str) for item in parsed):
        raise RuntimeError("stored tags are not a list of strings")
    return parsed
