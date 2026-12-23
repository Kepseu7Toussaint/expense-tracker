package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"expense-tracker/internal/models"
)

// ErrEmailTaken возвращается при регистрации с уже занятым email.
var ErrEmailTaken = errors.New("email уже зарегистрирован")

// UserRepository работает с пользователями.
type UserRepository struct{ db *sql.DB }

// NewUserRepository создаёт репозиторий пользователей.
func NewUserRepository(db *sql.DB) *UserRepository { return &UserRepository{db: db} }

// Create добавляет пользователя. Занятый email определяет сама база (UNIQUE),
// поэтому две одновременные регистрации не создадут дубликат.
func (r *UserRepository) Create(ctx context.Context, email, passwordHash string) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (email, password_hash) VALUES (?, ?) ON CONFLICT (email) DO NOTHING`,
		email, passwordHash)
	if err != nil {
		return fmt.Errorf("создание пользователя: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEmailTaken
	}
	return nil
}

// GetByEmail ищет пользователя по email.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (models.User, error) {
	var u models.User
	err := r.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, fmt.Errorf("поиск пользователя: %w", err)
	}
	return u, nil
}

// SessionRepository хранит сессии в базе, поэтому вход переживает перезапуск сервера.
type SessionRepository struct{ db *sql.DB }

// NewSessionRepository создаёт репозиторий сессий.
func NewSessionRepository(db *sql.DB) *SessionRepository { return &SessionRepository{db: db} }

// Create сохраняет сессию и заодно удаляет просроченные.
func (r *SessionRepository) Create(ctx context.Context, sessionID string, userID int64, expiresAt time.Time) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, time.Now().Unix()); err != nil {
		return fmt.Errorf("очистка сессий: %w", err)
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (session_id, user_id, expires_at) VALUES (?, ?, ?)`,
		sessionID, userID, expiresAt.Unix())
	if err != nil {
		return fmt.Errorf("создание сессии: %w", err)
	}
	return nil
}

// GetUser возвращает владельца действующей сессии. Просроченная сессия не находится.
func (r *SessionRepository) GetUser(ctx context.Context, sessionID string) (models.User, error) {
	var u models.User
	err := r.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.password_hash
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.session_id = ? AND s.expires_at > ?`, sessionID, time.Now().Unix()).
		Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, fmt.Errorf("проверка сессии: %w", err)
	}
	return u, nil
}

// Delete удаляет сессию (выход из системы).
func (r *SessionRepository) Delete(ctx context.Context, sessionID string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE session_id = ?`, sessionID); err != nil {
		return fmt.Errorf("удаление сессии: %w", err)
	}
	return nil
}
