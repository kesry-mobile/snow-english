package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const userColumns = `id, username, password_hash, display_name, role, status, daily_goal, created_at, updated_at, COALESCE(token_version, 0)`

func scanUser(sc interface{ Scan(...any) error }) (model.User, error) {
	var u model.User
	err := sc.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.Role, &u.Status, &u.DailyGoal, &u.CreatedAt, &u.UpdatedAt, &u.TokenVersion)
	return u, err
}

// CreateUser inserts a new user with the default daily goal.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash, displayName string) (model.User, error) {
	return s.CreateUserWithOptions(ctx, NewUser{
		Username:     username,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
	})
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

// UpdateUserPassword replaces a user's password hash and invalidates every
// token issued before the change by advancing token_version in the same
// statement. It returns the updated user.
func (s *Store) UpdateUserPassword(ctx context.Context, id int64, passwordHash string) (model.User, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET password_hash = ?, token_version = token_version + 1, updated_at = ? WHERE id = ?`,
		passwordHash, model.Now(), id)
	if err != nil {
		return model.User{}, fmt.Errorf("update user password: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return model.User{}, fmt.Errorf("update user password rows: %w", err)
	}
	if affected == 0 {
		return model.User{}, ErrNotFound
	}
	return s.GetUserByID(ctx, id)
}

// UserCount returns the total number of registered users.
func (s *Store) UserCount(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}
