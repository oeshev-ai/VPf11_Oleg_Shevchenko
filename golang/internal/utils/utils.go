// Package utils проверяет поля, считает хеш пароля и хранит список активных id.
package utils

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"golang.org/x/crypto/pbkdf2"
)

const (
	pbkdf2Rounds = 200_000
	maxActive    = 5
	SaltLen      = 16
	HashLen      = 32
)

// Тексты ошибок совпадают с Python-слоем utils.
var (
	ErrName     = errors.New("name must be a non-empty string")
	ErrUserID   = errors.New("user_id must be a positive int")
	ErrPassword = errors.New("password must be a non-empty string")
	ErrTags     = errors.New("tags must be a list of strings or None")
	ErrJSON     = errors.New("JSON object is required")
)

// RequireName отклоняет пустую строку и строку из пробелов.
func RequireName(name string) error {
	if strings.TrimSpace(name) == "" {
		return ErrName
	}
	return nil
}

// RequireUserID отклоняет ноль и отрицательные id.
func RequireUserID(id int64) error {
	if id < 1 {
		return ErrUserID
	}
	return nil
}

// CopyTags копирует теги и дописывает "new". Исходный срез не меняется.
func CopyTags(tags []string) []string {
	stored := append([]string{}, tags...)
	return append(stored, "new")
}

// HashPassword возвращает соль и PBKDF2-HMAC-SHA256.
func HashPassword(password string) (salt, sum []byte, err error) {
	if password == "" {
		return nil, nil, ErrPassword
	}
	salt = make([]byte, SaltLen)
	if _, err = rand.Read(salt); err != nil {
		return nil, nil, err
	}
	sum = pbkdf2.Key([]byte(password), salt, pbkdf2Rounds, HashLen, sha256.New)
	return salt, sum, nil
}

// Marshal кодирует JSON без экранирования HTML и без завершающего перевода строки.
func Marshal(v any) ([]byte, error) {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimSuffix(buf.String(), "\n")), nil
}

// Active хранит пять последних id в памяти процесса.
type Active struct {
	mu  sync.Mutex
	ids []int64
}

// NewActive возвращает пустой список активных id.
func NewActive() *Active {
	return &Active{}
}

// Set добавляет id и оставляет пять последних значений.
func (a *Active) Set(userID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ids = append(a.ids, userID)
	if overflow := len(a.ids) - maxActive; overflow > 0 {
		a.ids = append([]int64(nil), a.ids[overflow:]...)
	}
}

// List возвращает копию списка активных id.
func (a *Active) List() []int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.ids) == 0 {
		return []int64{}
	}
	out := make([]int64, len(a.ids))
	copy(out, a.ids)
	return out
}
