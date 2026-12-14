"""Проверки HTTP API и слоя базы."""

from __future__ import annotations

import hashlib
import sqlite3
import tempfile
import unittest
from pathlib import Path

from app import create_app, database, utils


class ApiTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.old_db = database.DB_PATH
        database.DB_PATH = Path(self.tmp.name) / "users.db"
        with utils._active_lock:
            self.old_active = list(utils._active_users)
            utils._active_users.clear()
        self.client = create_app().test_client()

    def tearDown(self) -> None:
        database.DB_PATH = self.old_db
        with utils._active_lock:
            utils._active_users[:] = self.old_active
        self.tmp.cleanup()

    def test_create_and_read(self) -> None:
        created = self.client.post("/user", json={"name": "Анна", "tags": ["admin"]})
        self.assertEqual(created.status_code, 201)
        user_id = created.get_json()["id"]

        got = self.client.get(f"/user/{user_id}")
        self.assertEqual(got.status_code, 200)
        self.assertEqual(
            got.get_json(),
            {"id": user_id, "name": "Анна", "tags": ["admin", "new"]},
        )

    def test_tags_must_be_strings_and_caller_list_stays(self) -> None:
        tags = ["admin", 1]
        response = self.client.post("/user", json={"name": "Анна", "tags": tags})
        self.assertEqual(response.status_code, 400)
        self.assertEqual(response.get_json()["error"], "tags must be a list of strings or None")
        self.assertEqual(tags, ["admin", 1])

        created = self.client.post("/user", json={"name": "Анна", "tags": None})
        self.assertEqual(created.status_code, 201)
        user_id = created.get_json()["id"]
        self.assertEqual(self.client.get(f"/user/{user_id}").get_json()["tags"], ["new"])

    def test_id_edges_are_json(self) -> None:
        cases = {
            "/user/0": 400,
            "/user/-1": 400,
            "/user/-0": 400,
            f"/user/{2**63}": 400,
            f"/user/{2**63 - 1}": 404,
            "/user/abc": 404,
        }
        for path, status in cases.items():
            response = self.client.get(path)
            self.assertEqual(response.status_code, status, path)
            self.assertEqual(response.content_type, "application/json")
            if status == 400:
                self.assertEqual(response.get_json(), {"error": "user_id must be a positive int"})
            else:
                self.assertEqual(response.get_json(), {"error": "not found"})

        missing = self.client.get("/missing")
        self.assertEqual(missing.status_code, 404)
        self.assertEqual(missing.get_json(), {"error": "not found"})

    def test_corrupt_tags_are_internal_error(self) -> None:
        created = self.client.post("/user", json={"name": "Анна"})
        user_id = created.get_json()["id"]
        conn = sqlite3.connect(database.DB_PATH)
        try:
            conn.execute("UPDATE users SET tags = ? WHERE id = ?", ("{", user_id))
            conn.commit()
        finally:
            conn.close()

        response = self.client.get(f"/user/{user_id}")
        self.assertEqual(response.status_code, 500)
        self.assertEqual(response.get_json(), {"error": "internal error"})

        conn = sqlite3.connect(database.DB_PATH)
        try:
            conn.execute("UPDATE users SET tags = ? WHERE id = ?", ('[1, "new"]', user_id))
            conn.commit()
        finally:
            conn.close()
        mixed = self.client.get(f"/user/{user_id}")
        self.assertEqual(mixed.status_code, 500)
        self.assertEqual(mixed.get_json(), {"error": "internal error"})

    def test_get_user_by_name_returns_lowest_id(self) -> None:
        first = database.add_user("Same", ["a"])
        second = database.add_user("Same", ["b"])
        found = database.get_user_by_name("Same")
        self.assertIsNotNone(found)
        assert found is not None
        self.assertEqual(found.id, first)
        self.assertNotEqual(found.id, second)
        self.assertEqual(found.tags, ["a", "new"])

    def test_active_keeps_last_five_marks(self) -> None:
        created = self.client.post("/user", json={"name": "Анна"})
        user_id = created.get_json()["id"]
        for _ in range(6):
            marked = self.client.post(f"/user/{user_id}/active")
            self.assertEqual(marked.status_code, 200)
        self.assertEqual(self.client.get("/active").get_json(), {"active": [user_id] * 5})

    def test_body_limit(self) -> None:
        payload = b'{"name":"' + b"a" * (1 << 20) + b'"}'
        response = self.client.post("/user", data=payload, content_type="application/json")
        self.assertEqual(response.status_code, 413)
        self.assertEqual(response.get_json(), {"error": "request body is too large"})

    def test_password_hash_matches_pbkdf2(self) -> None:
        user_id = database.add_user("Анна", None)
        database.store_password(user_id, "s3cret")
        database.store_password(user_id, "rotated")
        conn = sqlite3.connect(database.DB_PATH)
        try:
            salt, digest = conn.execute(
                "SELECT salt, password_hash FROM passwords WHERE user_id = ?",
                (user_id,),
            ).fetchone()
        finally:
            conn.close()
        expected = hashlib.pbkdf2_hmac("sha256", b"rotated", salt, utils.PBKDF2_ROUNDS)
        self.assertEqual(digest, expected)
        with self.assertRaises(LookupError):
            database.store_password(999, "s3cret")


if __name__ == "__main__":
    unittest.main()
