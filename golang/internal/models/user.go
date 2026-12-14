// Package models содержит модель пользователя.
package models

// User — запись из таблицы users. Tags декодированы из JSON.
type User struct {
	ID   int64    `json:"id"`
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}
