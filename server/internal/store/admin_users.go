package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// NewUser describes a user to create. Empty fields fall back to the defaults
// (role "user", status "active", daily goal 20, display name = username).
type NewUser struct {
	Username     string
	PasswordHash string
	DisplayName  string
	Role         string
	Status       string
	DailyGoal    int
}

// UserUpdate holds optional admin edits to a user. Only non-nil fields are
// applied.
type UserUpdate struct {
	DisplayName  *string
	Role         *string
	Status       *string
	DailyGoal    *int
	PasswordHash *string
}

// CreateUserWithOptions inserts a user with explicit role, status and daily
// goal.
func (s *Store) CreateUserWithOptions(ctx context.Context, in NewUser) (model.User, error) {
	role := in.Role
	if role == "" {
		role = model.RoleUser
	}
	status := in.Status
	if status == "" {
		status = model.StatusActive
	}
	dailyGoal := in.DailyGoal
	if dailyGoal == 0 {
		dailyGoal = model.DefaultDailyGoal
	}
	displayName := in.DisplayName
	if displayName == "" {
		displayName = in.Username
	}
	now := model.Now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(username, password_hash, display_name, role, status, daily_goal, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Username, in.PasswordHash, displayName, role, status, dailyGoal, now, now)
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

// UpdateUserAdmin applies any non-nil fields (including role, status and a new
// password hash) and returns the updated user. A password change also advances
// token_version, which invalidates the tokens issued before it.
func (s *Store) UpdateUserAdmin(ctx context.Context, id int64, upd UserUpdate) (model.User, error) {
	u, err := s.GetUserByID(ctx, id)
	if err != nil {
		return model.User{}, err
	}
	if upd.DisplayName != nil {
		u.DisplayName = *upd.DisplayName
	}
	if upd.Role != nil {
		u.Role = *upd.Role
	}
	if upd.Status != nil {
		u.Status = *upd.Status
	}
	if upd.DailyGoal != nil {
		u.DailyGoal = *upd.DailyGoal
	}
	passwordChanged := upd.PasswordHash != nil
	if passwordChanged {
		u.PasswordHash = *upd.PasswordHash
	}
	u.UpdatedAt = model.Now()
	// The token version is advanced in the same statement as the new hash,
	// so no request can observe the changed password with the old version.
	versionBump := 0
	if passwordChanged {
		versionBump = 1
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET display_name = ?, role = ?, status = ?, daily_goal = ?, password_hash = ?, token_version = token_version + ?, updated_at = ? WHERE id = ?`,
		u.DisplayName, u.Role, u.Status, u.DailyGoal, u.PasswordHash, versionBump, u.UpdatedAt, id); err != nil {
		return model.User{}, fmt.Errorf("update user: %w", err)
	}
	if passwordChanged {
		// Report the stored token version rather than a derived one.
		return s.GetUserByID(ctx, id)
	}
	return u, nil
}

// UserCounts aggregates user counts for the admin overview.
type UserCounts struct {
	Total    int
	Active   int
	Pending  int
	Disabled int
	Admins   int
}

// UserCounts returns total, per-status and admin counts.
func (s *Store) UserCounts(ctx context.Context) (UserCounts, error) {
	var c UserCounts
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'active' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'disabled' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN role = 'admin' THEN 1 ELSE 0 END), 0)
		FROM users`).Scan(&c.Total, &c.Active, &c.Pending, &c.Disabled, &c.Admins)
	if err != nil {
		return UserCounts{}, fmt.Errorf("count users: %w", err)
	}
	return c, nil
}

// CountActiveAdmins returns the number of active admin accounts.
func (s *Store) CountActiveAdmins(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin' AND status = 'active'`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count active admins: %w", err)
	}
	return n, nil
}

// CountAdmins returns the number of admin accounts regardless of status.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count admins: %w", err)
	}
	return n, nil
}

const adminUserSelect = `SELECT u.id, u.username, u.display_name, u.role, u.status, u.daily_goal, u.created_at, u.updated_at,
	(SELECT COUNT(*) FROM wordbook w WHERE w.user_id = u.id),
	(SELECT COUNT(*) FROM passages p WHERE p.user_id = u.id),
	(SELECT COUNT(*) FROM checkins c WHERE c.user_id = u.id)
	FROM users u`

func scanAdminUser(sc interface{ Scan(...any) error }) (model.AdminUser, error) {
	var a model.AdminUser
	err := sc.Scan(&a.ID, &a.Username, &a.DisplayName, &a.Role, &a.Status, &a.DailyGoal, &a.CreatedAt, &a.UpdatedAt,
		&a.Stats.Wordbook, &a.Stats.Passages, &a.Stats.Checkins)
	return a, err
}

// escapeLike escapes LIKE wildcards in a user-supplied search string. Queries
// using it must specify ESCAPE '\'.
func escapeLike(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

// ListAdminUsers returns users ordered by id, optionally filtered by status and
// a case-insensitive substring of username/displayName.
func (s *Store) ListAdminUsers(ctx context.Context, status, q string, afterID int64, limit int) ([]model.AdminUser, bool, error) {
	query := adminUserSelect + ` WHERE 1 = 1`
	args := []any{}
	if status != "" {
		query += ` AND u.status = ?`
		args = append(args, status)
	}
	if q != "" {
		pattern := "%" + escapeLike(q) + "%"
		query += ` AND (u.username LIKE ? ESCAPE '\' OR u.display_name LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	if afterID > 0 {
		query += ` AND u.id > ?`
		args = append(args, afterID)
	}
	query += ` ORDER BY u.id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list admin users: %w", err)
	}
	defer rows.Close()
	items := []model.AdminUser{}
	for rows.Next() {
		a, err := scanAdminUser(rows)
		if err != nil {
			return nil, false, fmt.Errorf("scan admin user: %w", err)
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate admin users: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// AdminUserByID returns one user with stats, or ErrNotFound.
func (s *Store) AdminUserByID(ctx context.Context, id int64) (model.AdminUser, error) {
	row := s.db.QueryRowContext(ctx, adminUserSelect+` WHERE u.id = ?`, id)
	a, err := scanAdminUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AdminUser{}, ErrNotFound
	}
	if err != nil {
		return model.AdminUser{}, fmt.Errorf("select admin user: %w", err)
	}
	return a, nil
}

// UserStats returns the wordbook/passage/checkin counters for one user.
func (s *Store) UserStats(ctx context.Context, userID int64) (model.AdminUserStats, error) {
	var st model.AdminUserStats
	err := s.db.QueryRowContext(ctx,
		`SELECT
			(SELECT COUNT(*) FROM wordbook WHERE user_id = ?),
			(SELECT COUNT(*) FROM passages WHERE user_id = ?),
			(SELECT COUNT(*) FROM checkins WHERE user_id = ?)`,
		userID, userID, userID).Scan(&st.Wordbook, &st.Passages, &st.Checkins)
	if err != nil {
		return model.AdminUserStats{}, fmt.Errorf("user stats: %w", err)
	}
	return st, nil
}

// DeleteUser removes a user and all of their data (wordbook, progress,
// check-ins, passages with their sentences and sentence_words) in a single
// transaction.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete user: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	stmts := []string{
		`DELETE FROM sentence_words WHERE user_id = ?`,
		`DELETE FROM sentences WHERE user_id = ?`,
		`DELETE FROM passages WHERE user_id = ?`,
		`DELETE FROM wordbook WHERE user_id = ?`,
		`DELETE FROM word_progress WHERE user_id = ?`,
		`DELETE FROM checkins WHERE user_id = ?`,
	}
	for _, stmt := range stmts {
		if _, err := tx.ExecContext(ctx, stmt, id); err != nil {
			return fmt.Errorf("delete user data: %w", err)
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete user rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete user: %w", err)
	}
	committed = true
	return nil
}
