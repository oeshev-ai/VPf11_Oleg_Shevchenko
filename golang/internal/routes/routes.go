// Package routes содержит HTTP-маршруты сервера.
package routes

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"regexp"
	"strconv"

	"vpf11/userserver/internal/database"
	"vpf11/userserver/internal/utils"
)

const maxBodyBytes = 1 << 20

var idPattern = regexp.MustCompile(`^-?[0-9]+$`)

// NewHandler собирает маршруты POST /user, GET /user/{id},
// POST /user/{id}/active и GET /active.
func NewHandler(db *database.DB, active *utils.Active) http.Handler {
	mux := http.NewServeMux()
	h := &handler{db: db, active: active}
	mux.HandleFunc("POST /user", h.addUser)
	mux.HandleFunc("GET /user/{uid}", h.getUser)
	mux.HandleFunc("POST /user/{uid}/active", h.markActive)
	mux.HandleFunc("GET /active", h.listActive)
	return limitBody(mux)
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

type handler struct {
	db     *database.DB
	active *utils.Active
}

func (h *handler) addUser(w http.ResponseWriter, r *http.Request) {
	name, tags, err := readCreateBody(r)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeJSON(w, http.StatusRequestEntityTooLarge, errorBody{Error: "request body is too large"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error()})
		return
	}
	id, err := h.db.AddUser(name, tags)
	if errors.Is(err, utils.ErrName) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal error"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (h *handler) getUser(w http.ResponseWriter, r *http.Request) {
	id, status := parseUserID(r.PathValue("uid"))
	if status != 0 {
		writeIDError(w, status)
		return
	}
	user, err := h.db.GetUserByID(id)
	if errors.Is(err, utils.ErrUserID) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal error"})
		return
	}
	if user == nil {
		writeJSON(w, http.StatusNotFound, errorBody{Error: "not found"})
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *handler) markActive(w http.ResponseWriter, r *http.Request) {
	id, status := parseUserID(r.PathValue("uid"))
	if status != 0 {
		writeIDError(w, status)
		return
	}
	user, err := h.db.GetUserByID(id)
	if errors.Is(err, utils.ErrUserID) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal error"})
		return
	}
	if user == nil {
		writeJSON(w, http.StatusNotFound, errorBody{Error: "not found"})
		return
	}
	h.active.Set(id)
	writeJSON(w, http.StatusOK, activeBody{Active: h.active.List()})
}

func (h *handler) listActive(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, activeBody{Active: h.active.List()})
}

func writeIDError(w http.ResponseWriter, status int) {
	if status == http.StatusBadRequest {
		writeJSON(w, status, errorBody{Error: utils.ErrUserID.Error()})
		return
	}
	writeJSON(w, status, errorBody{Error: "not found"})
}

func parseUserID(raw string) (int64, int) {
	if !idPattern.MatchString(raw) {
		return 0, http.StatusNotFound
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return 0, http.StatusBadRequest
	}
	return id, 0
}

func readCreateBody(r *http.Request) (string, []string, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return "", nil, utils.ErrJSON
	}
	dec := json.NewDecoder(r.Body)
	var payload map[string]json.RawMessage
	if err := dec.Decode(&payload); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return "", nil, err
		}
		return "", nil, utils.ErrJSON
	}
	if payload == nil {
		return "", nil, utils.ErrJSON
	}
	if dec.More() {
		return "", nil, utils.ErrJSON
	}

	name := ""
	if raw, ok := payload["name"]; ok {
		if err := json.Unmarshal(raw, &name); err != nil {
			return "", nil, utils.ErrName
		}
	}
	if err := utils.RequireName(name); err != nil {
		return "", nil, err
	}

	rawTags, ok := payload["tags"]
	if !ok || string(rawTags) == "null" {
		return name, nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(rawTags, &items); err != nil {
		return "", nil, utils.ErrTags
	}
	tags := make([]string, 0, len(items))
	for _, item := range items {
		var tag string
		if err := json.Unmarshal(item, &tag); err != nil {
			return "", nil, utils.ErrTags
		}
		tags = append(tags, tag)
	}
	return name, tags, nil
}

type errorBody struct {
	Error string `json:"error"`
}

type activeBody struct {
	Active []int64 `json:"active"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := utils.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
