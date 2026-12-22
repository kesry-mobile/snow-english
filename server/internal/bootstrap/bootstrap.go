// Package bootstrap initializes server state that comes from environment
// configuration: the initial admin account and the initial registration mode.
package bootstrap

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/kesry-mobile/snow-english/server/internal/auth"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	// DefaultAdminUsername is the account created on first start when no admin
	// exists and no bootstrap credentials are configured.
	DefaultAdminUsername = "admin"
	// RandomPasswordLength is the length of a generated admin password
	// (URL-safe characters).
	RandomPasswordLength = 24
)

// EnsureAdmin guarantees that an admin account exists.
//
//   - When a role=admin account already exists, nothing is changed and nothing
//     is printed (passwords are never reset on later starts).
//   - Otherwise, when username and password are both provided, that account is
//     created (or an existing account with that username is promoted) to
//     role=admin, status=active. Only the username is logged.
//   - Otherwise a new "admin" account is created with a random 24-character
//     password and the credentials are written to the console (the optional
//     out writer, defaulting to os.Stdout) once.
func EnsureAdmin(ctx context.Context, st *store.Store, username, password string, logger *slog.Logger, outs ...io.Writer) error {
	var out io.Writer = os.Stdout
	if len(outs) > 0 && outs[0] != nil {
		out = outs[0]
	}
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if (username == "") != (password == "") {
		return fmt.Errorf("admin username and password must be provided together")
	}
	admins, err := st.CountAdmins(ctx)
	if err != nil {
		return fmt.Errorf("count admins: %w", err)
	}
	if admins > 0 {
		logger.Info("bootstrap admin already exists", "admins", admins)
		return nil
	}
	if username != "" {
		return ensureConfiguredAdmin(ctx, st, username, password, logger)
	}
	return createRandomAdmin(ctx, st, logger, out)
}

// ensureConfiguredAdmin creates (or promotes) the account configured through
// SNOW_ADMIN_USERNAME / SNOW_ADMIN_PASSWORD. An existing account's password is
// never changed.
func ensureConfiguredAdmin(ctx context.Context, st *store.Store, username, password string, logger *slog.Logger) error {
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

// createRandomAdmin creates the default "admin" account with a random
// password and prints the credentials to out. When a non-admin account with
// that username already exists it is promoted and its password is replaced by
// the generated one, so the printed credentials always work.
func createRandomAdmin(ctx context.Context, st *store.Store, logger *slog.Logger, out io.Writer) error {
	password, err := randomPassword(RandomPasswordLength)
	if err != nil {
		return fmt.Errorf("generate admin password: %w", err)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}
	username := DefaultAdminUsername
	role := model.RoleAdmin
	status := model.StatusActive
	_, err = st.CreateUserWithOptions(ctx, store.NewUser{
		Username:     username,
		PasswordHash: hash,
		DisplayName:  username,
		Role:         role,
		Status:       status,
		DailyGoal:    model.DefaultDailyGoal,
	})
	if errors.Is(err, store.ErrUsernameTaken) {
		user, gerr := st.GetUserByUsername(ctx, username)
		if gerr != nil {
			return fmt.Errorf("load existing user %q: %w", username, gerr)
		}
		if _, uerr := st.UpdateUserAdmin(ctx, user.ID, store.UserUpdate{
			Role:         &role,
			Status:       &status,
			PasswordHash: &hash,
		}); uerr != nil {
			return fmt.Errorf("promote existing user %q: %w", username, uerr)
		}
	} else if err != nil {
		return fmt.Errorf("create admin user %q: %w", username, err)
	}
	if out == nil {
		out = io.Discard
	}
	fmt.Fprintf(out, "首次启动已创建管理员账号 username=%s password=%s\n", username, password)
	logger.Info("bootstrap admin user created", "username", username, "randomPassword", true)
	return nil
}

// randomPassword returns n URL-safe random characters (crypto/rand).
func randomPassword(n int) (string, error) {
	if n <= 0 {
		n = RandomPasswordLength
	}
	raw := make([]byte, (n*3+3)/4)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	if len(encoded) < n {
		return "", fmt.Errorf("random password too short")
	}
	return encoded[:n], nil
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
