package routes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"vpf11/userserver/internal/database"
	"vpf11/userserver/internal/models"
	"vpf11/userserver/internal/utils"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewHandler(db, utils.NewActive())
}

func TestCreateAndReadUser(t *testing.T) {
	h := newServer(t)

	res := postJSON(t, h, "/user", `{"name":"O'Brien","tags":["admin"]}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", res.Code, res.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	decode(t, res.Body.Bytes(), &created)

	got := httptest.NewRecorder()
	h.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/user/"+strconv.FormatInt(created.ID, 10), nil))
	if got.Code != http.StatusOK {
		t.Fatalf("status %d body %s", got.Code, got.Body.String())
	}
	var user models.User
	decode(t, got.Body.Bytes(), &user)
	if user.Name != "O'Brien" || len(user.Tags) != 2 || user.Tags[0] != "admin" || user.Tags[1] != "new" {
		t.Fatalf("user %+v", user)
	}
}

func TestValidation(t *testing.T) {
	h := newServer(t)

	if res := postJSON(t, h, "/user", `{"name":"   "}`); res.Code != http.StatusBadRequest {
		t.Fatalf("empty name status %d", res.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/user", bytes.NewBufferString(`{"name":"Анна"}`))
	got := httptest.NewRecorder()
	h.ServeHTTP(got, req)
	if got.Code != http.StatusBadRequest {
		t.Fatalf("missing content type status %d", got.Code)
	}

	if res := postJSON(t, h, "/user", `{"name":"bad","tags":"nope"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("bad tags status %d", res.Code)
	}

	missing := httptest.NewRecorder()
	h.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/user/99999", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status %d", missing.Code)
	}

	bad := httptest.NewRecorder()
	h.ServeHTTP(bad, httptest.NewRequest(http.MethodGet, "/user/abc", nil))
	if bad.Code != http.StatusNotFound {
		t.Fatalf("non-numeric status %d body %s", bad.Code, bad.Body.String())
	}

	zero := httptest.NewRecorder()
	h.ServeHTTP(zero, httptest.NewRequest(http.MethodGet, "/user/0", nil))
	if zero.Code != http.StatusBadRequest {
		t.Fatalf("zero status %d", zero.Code)
	}

	negative := httptest.NewRecorder()
	h.ServeHTTP(negative, httptest.NewRequest(http.MethodGet, "/user/-1", nil))
	if negative.Code != http.StatusBadRequest {
		t.Fatalf("negative status %d body %s", negative.Code, negative.Body.String())
	}

	huge := httptest.NewRecorder()
	h.ServeHTTP(huge, httptest.NewRequest(http.MethodGet, "/user/9223372036854775808", nil))
	if huge.Code != http.StatusBadRequest {
		t.Fatalf("huge status %d body %s", huge.Code, huge.Body.String())
	}

	if res := postJSON(t, h, "/user", `{"name":"bad","tags":["ok",1]}`); res.Code != http.StatusBadRequest {
		t.Fatalf("non-string tag status %d body %s", res.Code, res.Body.String())
	}
}

func TestBodyTooLarge(t *testing.T) {
	h := newServer(t)
	body := `{"name":"` + strings.Repeat("a", 1 << 20) + `"}`
	res := postJSON(t, h, "/user", body)
	if res.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d body %s", res.Code, res.Body.String())
	}
}

func TestActiveCap(t *testing.T) {
	h := newServer(t)
	var ids []int64
	for i := 0; i < 6; i++ {
		res := postJSON(t, h, "/user", `{"name":"u"}`)
		var created struct {
			ID int64 `json:"id"`
		}
		decode(t, res.Body.Bytes(), &created)
		ids = append(ids, created.ID)
		marked := httptest.NewRecorder()
		h.ServeHTTP(marked, httptest.NewRequest(http.MethodPost, "/user/"+strconv.FormatInt(created.ID, 10)+"/active", nil))
		if marked.Code != http.StatusOK {
			t.Fatalf("mark %d body %s", marked.Code, marked.Body.String())
		}
	}
	got := httptest.NewRecorder()
	h.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/active", nil))
	var body struct {
		Active []int64 `json:"active"`
	}
	decode(t, got.Body.Bytes(), &body)
	want := ids[len(ids)-5:]
	if len(body.Active) != len(want) {
		t.Fatalf("active %v want %v", body.Active, want)
	}
	for i := range want {
		if body.Active[i] != want[i] {
			t.Fatalf("active %v want %v", body.Active, want)
		}
	}
}

func TestUnknownActiveUser(t *testing.T) {
	h := newServer(t)
	got := httptest.NewRecorder()
	h.ServeHTTP(got, httptest.NewRequest(http.MethodPost, "/user/4/active", nil))
	if got.Code != http.StatusNotFound {
		t.Fatalf("status %d", got.Code)
	}
}

func postJSON(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	got := httptest.NewRecorder()
	h.ServeHTTP(got, req)
	return got
}

func decode(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
}
