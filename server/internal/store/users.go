package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const userColumns = `id, username, password_hash, display_name, daily_goal, created_at, updated_at`

func scanUser(sc interface{ Scan(...any) error }) (model.User, error) {
	var u model.User
	err := sc.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.DailyGoal, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}

// CreateUser inserts a new user with the default daily goal.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash, displayName string) (model.User, error) {
	now := model.Now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(username, password_hash, display_name, daily_goal, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
		username, passwordHash, displayName, model.DefaultDailyGoal, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return model.User{}, ErrUsernameTaken
		}
		return model.User{}, fmt.Errorf("insert user: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return model.User{}, fmt.Errorf("insert user id: %w", err)
	}
	return s.GetUserByID(ctx, id)
}

// GetUserByID returns the user with the given id.
func (s *Store) GetUserByID(ctx context.Context, id int64) (model.User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("select user: %w", err)
	}
	return u, nil
}

// GetUserByUsername returns the user with the given username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (model.User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("select user: %w", err)
	}
	return u, nil
}

// UpdateUser applies the non-nil fields and returns the updated user.
func (s *Store) UpdateUser(ctx context.Context, id int64, displayName *string, dailyGoal *int) (model.User, error) {
	u, err := s.GetUserByID(ctx, id)
	if err != nil {
		return model.User{}, err
	}
	if displayName != nil {
		u.DisplayName = *displayName
	}
	if dailyGoal != nil {
		u.DailyGoal = *dailyGoal
	}
	u.UpdatedAt = model.Now()
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET display_name = ?, daily_goal = ?, updated_at = ? WHERE id = ?`,
		u.DisplayName, u.DailyGoal, u.UpdatedAt, id); err != nil {
		return model.User{}, fmt.Errorf("update user: %w", err)
	}
	return u, nil
}

// UserCount returns the total number of registered users.
func (s *Store) UserCount(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}
