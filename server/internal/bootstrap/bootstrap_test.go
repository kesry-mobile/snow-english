package bootstrap_test

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/auth"
	"github.com/kesry-mobile/snow-english/server/internal/bootstrap"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "bootstrap-test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return st
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestEnsureAdminCreatesAdmin(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	if err := bootstrap.EnsureAdmin(ctx, st, "root_admin", "{{SECRET_srr2x3ab}}", quietLogger()); err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	u, err := st.GetUserByUsername(ctx, "root_admin")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u.Role != model.RoleAdmin || u.Status != model.StatusActive {
		t.Fatalf("role/status = %q/%q, want admin/active", u.Role, u.Status)
	}
	if u.DisplayName != "root_admin" {
		t.Fatalf("display name = %q, want username", u.DisplayName)
	}
	if !auth.CheckPassword(u.PasswordHash, "{{SECRET_srr2x3ab}}") {
		t.Fatalf("bootstrap password does not verify")
	}

	// A second call on an existing active admin is a no-op.
	before := u.UpdatedAt
	if err := bootstrap.EnsureAdmin(ctx, st, "root_admin", "{{SECRET_srr2x3ab}}", quietLogger()); err != nil {
		t.Fatalf("second EnsureAdmin: %v", err)
	}
	after, err := st.GetUserByUsername(ctx, "root_admin")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if after.UpdatedAt != before || after.Role != model.RoleAdmin || after.Status != model.StatusActive {
		t.Fatalf("second EnsureAdmin modified the admin: %+v", after)
	}
	if n, err := st.UserCount(ctx); err != nil || n != 1 {
		t.Fatalf("UserCount = %d, %v, want 1", n, err)
	}
}

func TestEnsureAdminPromotesExistingUserWithoutResettingPassword(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	hash, err := auth.HashPassword("test-jwt-secret-0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUserWithOptions(ctx, store.NewUser{
		Username: "alice", PasswordHash: hash, DisplayName: "Alice",
	}); err != nil {
		t.Fatalf("CreateUserWithOptions: %v", err)
	}
	if err := bootstrap.EnsureAdmin(ctx, st, "alice", "{{SECRET_srr2x3ab}}", quietLogger()); err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	u, err := st.GetUserByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u.Role != model.RoleAdmin || u.Status != model.StatusActive {
		t.Fatalf("role/status = %q/%q, want admin/active", u.Role, u.Status)
	}
	if u.DisplayName != "Alice" {
		t.Fatalf("display name changed: %q", u.DisplayName)
	}
	if !auth.CheckPassword(u.PasswordHash, "test-jwt-secret-0123456789abcdef0123456789abcdef") {
		t.Fatalf("existing password was reset by EnsureAdmin")
	}
	if auth.CheckPassword(u.PasswordHash, "{{SECRET_srr2x3ab}}") {
		t.Fatalf("bootstrap password replaced the existing password")
	}
}

func TestEnsureAdminReactivatesDisabledAdmin(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	hash, err := auth.HashPassword("test-jwt-secret-0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUserWithOptions(ctx, store.NewUser{
		Username: "carol", PasswordHash: hash, DisplayName: "Carol",
		Role: model.RoleAdmin, Status: model.StatusDisabled,
	}); err != nil {
		t.Fatalf("CreateUserWithOptions: %v", err)
	}
	if err := bootstrap.EnsureAdmin(ctx, st, "carol", "{{SECRET_srr2x3ab}}", quietLogger()); err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	u, err := st.GetUserByUsername(ctx, "carol")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u.Role != model.RoleAdmin || u.Status != model.StatusActive {
		t.Fatalf("role/status = %q/%q, want admin/active", u.Role, u.Status)
	}
	if !auth.CheckPassword(u.PasswordHash, "test-jwt-secret-0123456789abcdef0123456789abcdef") {
		t.Fatalf("existing password was reset by EnsureAdmin")
	}
}

func TestEnsureAdminValidation(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	if err := bootstrap.EnsureAdmin(ctx, st, "", "", quietLogger()); err != nil {
		t.Fatalf("empty config should be a no-op: %v", err)
	}
	if err := bootstrap.EnsureAdmin(ctx, st, "ab", "{{SECRET_srr2x3ab}}", quietLogger()); err == nil {
		t.Fatalf("invalid admin username accepted")
	}
	if err := bootstrap.EnsureAdmin(ctx, st, "bad name", "{{SECRET_srr2x3ab}}", quietLogger()); err == nil {
		t.Fatalf("admin username with a space accepted")
	}
	if err := bootstrap.EnsureAdmin(ctx, st, "root_admin", "short", quietLogger()); err == nil {
		t.Fatalf("short admin password accepted")
	}
	if n, err := st.UserCount(ctx); err != nil || n != 0 {
		t.Fatalf("invalid bootstrap created %d users", n)
	}
}

func TestInitRegistrationMode(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	mode, err := st.GetRegistrationMode(ctx)
	if err != nil || mode != model.RegistrationOpen {
		t.Fatalf("default mode = %q, %v, want open", mode, err)
	}
	inserted, err := bootstrap.InitRegistrationMode(ctx, st, model.RegistrationApproval)
	if err != nil || !inserted {
		t.Fatalf("InitRegistrationMode = %v, %v, want inserted", inserted, err)
	}
	if mode, err := st.GetRegistrationMode(ctx); err != nil || mode != model.RegistrationApproval {
		t.Fatalf("mode = %q, %v, want approval", mode, err)
	}
	// A later init must not overwrite an existing setting.
	inserted, err = bootstrap.InitRegistrationMode(ctx, st, model.RegistrationClosed)
	if err != nil || inserted {
		t.Fatalf("second InitRegistrationMode = %v, %v, want not inserted", inserted, err)
	}
	if mode, _ := st.GetRegistrationMode(ctx); mode != model.RegistrationApproval {
		t.Fatalf("mode was overwritten to %q", mode)
	}
	if _, err := bootstrap.InitRegistrationMode(ctx, st, "bogus"); err == nil {
		t.Fatalf("invalid registration mode accepted")
	}

	// An empty mode defaults to open on a fresh database.
	fresh := newStore(t)
	inserted, err = bootstrap.InitRegistrationMode(ctx, fresh, "")
	if err != nil || !inserted {
		t.Fatalf("empty mode init = %v, %v, want inserted", inserted, err)
	}
	if mode, _ := fresh.GetRegistrationMode(ctx); mode != model.RegistrationOpen {
		t.Fatalf("mode = %q, want open", mode)
	}
}
