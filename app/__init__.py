"""Сборка Flask-приложения."""

from __future__ import annotations

from flask import Flask, jsonify
from werkzeug.exceptions import HTTPException

from app.routes import bp

_MAX_BODY_BYTES = 1 << 20

_HTTP_ERRORS = {
    404: "not found",
    405: "method not allowed",
    413: "request body is too large",
}


def create_app() -> Flask:
    app = Flask(__name__)
    app.config["MAX_CONTENT_LENGTH"] = _MAX_BODY_BYTES
    app.register_blueprint(bp)

    @app.errorhandler(Exception)
    def unhandled(exc: Exception):
        if isinstance(exc, HTTPException):
            message = _HTTP_ERRORS.get(exc.code or 500, "internal error")
            return jsonify({"error": message}), exc.code or 500
        app.logger.exception("unhandled error")
        return jsonify({"error": "internal error"}), 500

    return app
