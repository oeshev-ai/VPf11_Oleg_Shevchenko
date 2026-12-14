"""Модель пользователя."""

from __future__ import annotations

from dataclasses import dataclass


@dataclass
class User:
    """Запись из таблицы users. Поле tags уже декодировано из JSON."""

    id: int
    name: str
    tags: list[str]

    def to_dict(self) -> dict:
        return {"id": self.id, "name": self.name, "tags": self.tags}
