package bootstrap_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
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

// runEnsure calls EnsureAdmin and returns what was written to the console.
func runEnsure(t *testing.T, st *store.Store, username, password string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := bootstrap.EnsureAdmin(context.Background(), st, username, password, quietLogger(), &out)
	return out.String(), err
}

// printedPassword extracts the password from the first-start console line.
func printedPassword(t *testing.T, out string) string {
	t.Helper()
	const marker = "password="
	i := strings.Index(out, marker)
	if i < 0 {
		t.Fatalf("console output has no password: %q", out)
	}
	rest := out[i+len(marker):]
	if j := strings.IndexAny(rest, "\r\n "); j >= 0 {
		rest = rest[:j]
	}
	if rest == "" {
		t.Fatalf("console output has an empty password: %q", out)
	}
	return rest
}

func TestEnsureAdminCreatesAdminFromEnv(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	out, err := runEnsure(t, st, "root_admin", "{{SECRET_srr2x3ab}}")
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if out != "" {
		t.Fatalf("configured admin must not print credentials, got %q", out)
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

	// A second call on an existing admin is a no-op.
	before := u.UpdatedAt
	out, err = runEnsure(t, st, "root_admin", "{{SECRET_srr2x3ab}}")
	if err != nil {
		t.Fatalf("second EnsureAdmin: %v", err)
	}
	if out != "" {
		t.Fatalf("second EnsureAdmin printed credentials: %q", out)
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

func TestEnsureAdminSkipsWhenAdminExists(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	hash, err := auth.HashPassword("test-jwt-secret-0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	existing, err := st.CreateUserWithOptions(ctx, store.NewUser{
		Username: "carol", PasswordHash: hash, DisplayName: "Carol",
		Role: model.RoleAdmin, Status: model.StatusDisabled,
	})
	if err != nil {
		t.Fatalf("CreateUserWithOptions: %v", err)
	}

	// With an admin present (even a disabled one) nothing is created, changed
	// or printed, whether or not bootstrap credentials are configured.
	out, err := runEnsure(t, st, "root_admin", "{{SECRET_srr2x3ab}}")
	if err != nil {
		t.Fatalf("EnsureAdmin(env): %v", err)
	}
	if out != "" {
		t.Fatalf("existing admin must not print credentials, got %q", out)
	}
	out, err = runEnsure(t, st, "", "")
	if err != nil {
		t.Fatalf("EnsureAdmin(default): %v", err)
	}
	if out != "" {
		t.Fatalf("existing admin must not print credentials, got %q", out)
	}
	if n, err := st.UserCount(ctx); err != nil || n != 1 {
		t.Fatalf("UserCount = %d, %v, want 1 (no new users)", n, err)
	}
	if _, err := st.GetUserByUsername(ctx, "root_admin"); err == nil {
		t.Fatalf("EnsureAdmin created a new admin although one exists")
	}
	carol, err := st.GetUserByUsername(ctx, "carol")
	if err != nil {
		t.Fatalf("GetUserByUsername(carol): %v", err)
	}
	if carol.ID != existing.ID || carol.Role != model.RoleAdmin || carol.Status != model.StatusDisabled {
		t.Fatalf("existing admin was modified: %+v", carol)
	}
	if !auth.CheckPassword(carol.PasswordHash, "test-jwt-secret-0123456789abcdef0123456789abcdef") {
		t.Fatalf("existing admin password was reset")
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
	out, err := runEnsure(t, st, "alice", "{{SECRET_srr2x3ab}}")
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if out != "" {
		t.Fatalf("configured admin must not print credentials, got %q", out)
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

func TestEnsureAdminCreatesRandomAdminOnFirstStart(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	out, err := runEnsure(t, st, "", "")
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if !strings.Contains(out, "首次启动已创建管理员账号 username=admin password=") {
		t.Fatalf("console output = %q, want the first-start credentials line", out)
	}
	password := printedPassword(t, out)
	if len(password) != bootstrap.RandomPasswordLength {
		t.Fatalf("generated password length = %d, want %d", len(password), bootstrap.RandomPasswordLength)
	}
	for _, r := range password {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_", r) {
			t.Fatalf("generated password contains a non URL-safe character %q", r)
		}
	}
	u, err := st.GetUserByUsername(ctx, bootstrap.DefaultAdminUsername)
	if err != nil {
		t.Fatalf("GetUserByUsername(admin): %v", err)
	}
	if u.Role != model.RoleAdmin || u.Status != model.StatusActive {
		t.Fatalf("role/status = %q/%q, want admin/active", u.Role, u.Status)
	}
	if !auth.CheckPassword(u.PasswordHash, password) {
		t.Fatalf("printed password does not verify against the stored hash")
	}

	// Later starts neither print nor reset the password.
	out, err = runEnsure(t, st, "", "")
	if err != nil {
		t.Fatalf("second EnsureAdmin: %v", err)
	}
	if out != "" {
		t.Fatalf("second start printed credentials: %q", out)
	}
	after, err := st.GetUserByUsername(ctx, bootstrap.DefaultAdminUsername)
	if err != nil {
		t.Fatalf("GetUserByUsername(admin): %v", err)
	}
	if after.UpdatedAt != u.UpdatedAt || after.PasswordHash != u.PasswordHash {
		t.Fatalf("second start modified the admin account")
	}
	if n, err := st.UserCount(ctx); err != nil || n != 1 {
		t.Fatalf("UserCount = %d, %v, want 1", n, err)
	}
}

func TestEnsureAdminRandomPromotesExistingAdminUsername(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	hash, err := auth.HashPassword("test-jwt-secret-0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	// A regular user named "admin" exists but no admin role does.
	if _, err := st.CreateUserWithOptions(ctx, store.NewUser{
		Username: "admin", PasswordHash: hash, DisplayName: "Admin",
	}); err != nil {
		t.Fatalf("CreateUserWithOptions: %v", err)
	}
	out, err := runEnsure(t, st, "", "")
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	password := printedPassword(t, out)
	u, err := st.GetUserByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u.Role != model.RoleAdmin || u.Status != model.StatusActive {
		t.Fatalf("role/status = %q/%q, want admin/active", u.Role, u.Status)
	}
	if !auth.CheckPassword(u.PasswordHash, password) {
		t.Fatalf("printed password does not verify for the promoted user")
	}
	if auth.CheckPassword(u.PasswordHash, "test-jwt-secret-0123456789abcdef0123456789abcdef") {
		t.Fatalf("old password still works after promotion")
	}
	if n, err := st.UserCount(ctx); err != nil || n != 1 {
		t.Fatalf("UserCount = %d, %v, want 1", n, err)
	}
}

func TestEnsureAdminValidation(t *testing.T) {
	st := newStore(t)

	if _, err := runEnsure(t, st, "root_admin", ""); err == nil {
		t.Fatalf("username without password accepted")
	}
	if _, err := runEnsure(t, st, "", "{{SECRET_srr2x3ab}}"); err == nil {
		t.Fatalf("password without username accepted")
	}
	if _, err := runEnsure(t, st, "ab", "{{SECRET_srr2x3ab}}"); err == nil {
		t.Fatalf("invalid admin username accepted")
	}
	if _, err := runEnsure(t, st, "bad name", "{{SECRET_srr2x3ab}}"); err == nil {
		t.Fatalf("admin username with a space accepted")
	}
	if _, err := runEnsure(t, st, "root_admin", "short"); err == nil {
		t.Fatalf("short admin password accepted")
	}
	if n, err := st.UserCount(context.Background()); err != nil || n != 0 {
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
