package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
)

var ErrDuplicateEmail = errors.New("email already registered")
var ErrNotFound = errors.New("not found")

type User struct {
	ID       int64  `json:"-"`
	Email    string `json:"email"`
	Password string `json:"-"`
}

type Store interface {
	CreateUser(context.Context, string, string) (User, error)
	FindUser(context.Context, string) (User, error)
	CreateSession(context.Context, int64, []byte, time.Time) error
	FindSession(context.Context, []byte, time.Time) (User, error)
	DeleteSession(context.Context, []byte) error
}

type SQLStore struct{ db *sql.DB }

func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{db: db} }

func (s *SQLStore) Migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			email VARCHAR(254) NOT NULL UNIQUE,
			password_hash VARCHAR(255) NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token_hash BINARY(32) NOT NULL PRIMARY KEY,
			user_id BIGINT NOT NULL,
			expires_at DATETIME NOT NULL,
			INDEX (expires_at),
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("create auth tables: %w", err)
		}
	}
	return nil
}

func (s *SQLStore) CreateUser(ctx context.Context, email, password string) (User, error) {
	result, err := s.db.ExecContext(ctx, "INSERT INTO users (email, password_hash) VALUES (?, ?)", email, password)
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return User{}, ErrDuplicateEmail
	}
	if err != nil {
		return User{}, err
	}
	id, err := result.LastInsertId()
	return User{ID: id, Email: email}, err
}

func (s *SQLStore) FindUser(ctx context.Context, email string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, "SELECT id, email, password_hash FROM users WHERE email = ?", email).Scan(&user.ID, &user.Email, &user.Password)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return user, err
}

func (s *SQLStore) CreateSession(ctx context.Context, userID int64, tokenHash []byte, expiry time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", time.Now().UTC()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions (user_id, token_hash, expires_at) VALUES (?, ?, ?)", userID, tokenHash, expiry.UTC())
	return err
}

func (s *SQLStore) FindSession(ctx context.Context, tokenHash []byte, now time.Time) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `SELECT users.id, users.email FROM sessions
		JOIN users ON sessions.user_id = users.id WHERE sessions.token_hash = ? AND sessions.expires_at > ?`, tokenHash, now.UTC()).Scan(&user.ID, &user.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return user, err
}

func (s *SQLStore) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}
