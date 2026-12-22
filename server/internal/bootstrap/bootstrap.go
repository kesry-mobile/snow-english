// Package bootstrap initializes server state that comes from environment
// configuration: the initial admin account and the initial registration mode.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/kesry-mobile/snow-english/server/internal/auth"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// EnsureAdmin creates the bootstrap admin account or promotes an existing
// account with the same username to role=admin, status=active. An existing
// account's password is never changed. It is a no-op when username or
// password is empty. Only the username is ever logged.
func EnsureAdmin(ctx context.Context, st *store.Store, username, password string, logger *slog.Logger) error {
	if username == "" || password == "" {
		return nil
	}
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if !auth.ValidUsername(username) {
		return fmt.Errorf("SNOW_ADMIN_USERNAME %q is invalid: must be 3-32 characters of [A-Za-z0-9_]", username)
	}
	if err := auth.ValidatePassword(password); err != nil {
		return fmt.Errorf("SNOW_ADMIN_PASSWORD is invalid: must be 8-128 characters")
	}
	user, err := st.GetUserByUsername(ctx, username)
	switch {
	case errors.Is(err, store.ErrNotFound):
		hash, herr := auth.HashPassword(password)
		if herr != nil {
			return fmt.Errorf("hash admin password: %w", herr)
		}
		if _, cerr := st.CreateUserWithOptions(ctx, store.NewUser{
			Username:     username,
			PasswordHash: hash,
			DisplayName:  username,
			Role:         model.RoleAdmin,
			Status:       model.StatusActive,
			DailyGoal:    model.DefaultDailyGoal,
		}); cerr != nil {
			return fmt.Errorf("create admin user %q: %w", username, cerr)
		}
		logger.Info("bootstrap admin user created", "username", username)
		return nil
	case err != nil:
		return fmt.Errorf("load admin user %q: %w", username, err)
	}
	if user.Role == model.RoleAdmin && user.Status == model.StatusActive {
		logger.Info("bootstrap admin user ready", "username", username)
		return nil
	}
	role := model.RoleAdmin
	status := model.StatusActive
	if _, uerr := st.UpdateUserAdmin(ctx, user.ID, store.UserUpdate{Role: &role, Status: &status}); uerr != nil {
		return fmt.Errorf("promote admin user %q: %w", username, uerr)
	}
	logger.Info("bootstrap admin user updated", "username", username)
	return nil
}

// InitRegistrationMode writes the initial registration mode into app_settings
// only when it has not been set yet. It reports whether a value was inserted.
func InitRegistrationMode(ctx context.Context, st *store.Store, mode string) (bool, error) {
	if mode == "" {
		mode = model.RegistrationOpen
	}
	if !model.ValidRegistrationMode(mode) {
		return false, fmt.Errorf("invalid registration mode %q", mode)
	}
	inserted, err := st.InitRegistrationMode(ctx, mode, model.Now())
	if err != nil {
		return false, fmt.Errorf("init registration mode: %w", err)
	}
	return inserted, nil
}
