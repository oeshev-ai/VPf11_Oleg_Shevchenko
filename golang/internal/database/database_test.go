package database

import (
	"bytes"
	"crypto/sha256"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/pbkdf2"
	"vpf11/userserver/internal/utils"
)

func TestAddUserKeepsCallerTags(t *testing.T) {
	db := openTest(t)
	tags := []string{"admin"}
	id, err := db.AddUser("O'Brien", tags)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != "admin" {
		t.Fatalf("caller tags changed: %v", tags)
	}
	user, err := db.GetUserByName("O'Brien")
	if err != nil || user == nil || user.ID != id {
		t.Fatalf("user %+v err %v", user, err)
	}
	if user.Tags[0] != "admin" || user.Tags[1] != "new" {
		t.Fatalf("tags %v", user.Tags)
	}
	missing, err := db.GetUserByName("missing")
	if err != nil || missing != nil {
		t.Fatalf("missing %+v err %v", missing, err)
	}
	if _, err := db.AddUser("   ", nil); err != utils.ErrName {
		t.Fatalf("empty name err %v", err)
	}
}

func TestStorePassword(t *testing.T) {
	db := openTest(t)
	id, err := db.AddUser("Анна", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.StorePassword(id, "s3cret"); err != nil {
		t.Fatal(err)
	}
	if err := db.StorePassword(id, "rotated"); err != nil {
		t.Fatal(err)
	}
	if err := db.StorePassword(999, "s3cret"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing user err %v", err)
	}

	var salt, hash []byte
	if err := db.db.QueryRow(
		`SELECT salt, password_hash FROM passwords WHERE user_id = ?`, id,
	).Scan(&salt, &hash); err != nil {
		t.Fatal(err)
	}
	if len(salt) != utils.SaltLen || len(hash) != utils.HashLen {
		t.Fatalf("salt %d hash %d", len(salt), len(hash))
	}
	sum := pbkdf2.Key([]byte("rotated"), salt, 200_000, utils.HashLen, sha256.New)
	if !bytes.Equal(sum, hash) {
		t.Fatal("stored hash does not match PBKDF2-HMAC-SHA256")
	}
	stored := string(salt) + string(hash)
	if strings.Contains(stored, "s3cret") || strings.Contains(stored, "rotated") || strings.Contains(stored, "terces") {
		t.Fatal("plaintext password is present in the password row")
	}
}

func openTest(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
