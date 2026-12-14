"""HTTP-маршруты пользователей."""

from __future__ import annotations

import json
import re

from flask import Blueprint, current_app, jsonify, request

from app import database, utils

bp = Blueprint("users", __name__)

_ID_RE = re.compile(r"^-?[0-9]+$")


def _json_body() -> dict | tuple:
    payload = request.get_json(silent=True)
    if not isinstance(payload, dict):
        return jsonify({"error": "JSON object is required"}), 400
    return payload


def _parse_user_id(raw: str) -> int | tuple:
    if _ID_RE.fullmatch(raw) is None:
        return jsonify({"error": "not found"}), 404
    try:
        parsed = int(raw, 10)
    except ValueError:
        return jsonify({"error": "user_id must be a positive int"}), 400
    try:
        return utils.require_user_id(parsed)
    except ValueError as exc:
        return jsonify({"error": str(exc)}), 400


def _existing_user(raw: str):
    parsed = _parse_user_id(raw)
    if isinstance(parsed, tuple):
        return parsed
    try:
        user = database.get_user_by_id(parsed)
    except json.JSONDecodeError:
        current_app.logger.error("stored tags are not valid JSON")
        return jsonify({"error": "internal error"}), 500
    except RuntimeError:
        current_app.logger.error("stored tags are not a list of strings")
        return jsonify({"error": "internal error"}), 500
    except ValueError as exc:
        return jsonify({"error": str(exc)}), 400
    if user is None:
        return jsonify({"error": "not found"}), 404
    return user


@bp.post("/user")
def add_user():
    """Создаёт пользователя. Тело: {"name": "...", "tags": ["..."]}."""
    body = _json_body()
    if isinstance(body, tuple):
        return body

    name = body.get("name", "")
    tags = body.get("tags")
    try:
        user_id = database.add_user(name, tags)
    except (TypeError, ValueError) as exc:
        return jsonify({"error": str(exc)}), 400

    return jsonify({"id": user_id}), 201


@bp.get("/user/<uid>")
def get_user(uid: str):
    """Возвращает пользователя по числовому id."""
    found = _existing_user(uid)
    if isinstance(found, tuple):
        return found
    return jsonify(found.to_dict()), 200


@bp.post("/user/<uid>/active")
def mark_active(uid: str):
    """Помечает существующего пользователя активным."""
    found = _existing_user(uid)
    if isinstance(found, tuple):
        return found
    utils.set_active(found.id)
    return jsonify({"active": utils.get_active_users()}), 200


@bp.get("/active")
def list_active():
    """Возвращает снимок списка активных пользователей."""
    return jsonify({"active": utils.get_active_users()}), 200
