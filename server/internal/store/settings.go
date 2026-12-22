package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const settingRegistrationMode = "registration_mode"

// GetSetting returns a value from app_settings, or ErrNotFound.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select setting: %w", err)
	}
	return value, nil
}

// SetSetting writes a value to app_settings (insert or update).
func (s *Store) SetSetting(ctx context.Context, key, value, updatedAt string) error {
	if updatedAt == "" {
		updatedAt = model.Now()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO app_settings(key, value, updated_at) VALUES(?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, updatedAt)
	if err != nil {
		return fmt.Errorf("set setting %s: %w", key, err)
	}
	return nil
}

// InitRegistrationMode writes the initial registration mode only when
// app_settings.registration_mode does not exist yet. It reports whether a row
// was inserted.
func (s *Store) InitRegistrationMode(ctx context.Context, mode, now string) (bool, error) {
	if mode == "" {
		mode = model.RegistrationOpen
	}
	if !model.ValidRegistrationMode(mode) {
		return false, fmt.Errorf("invalid registration mode %q", mode)
	}
	if now == "" {
		now = model.Now()
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO app_settings(key, value, updated_at) VALUES(?, ?, ?)`,
		settingRegistrationMode, mode, now)
	if err != nil {
		return false, fmt.Errorf("init registration mode: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("init registration mode rows: %w", err)
	}
	return n > 0, nil
}

// GetRegistrationMode returns the current registration mode, defaulting to
// "open" when unset or invalid.
func (s *Store) GetRegistrationMode(ctx context.Context) (string, error) {
	v, err := s.GetSetting(ctx, settingRegistrationMode)
	if errors.Is(err, ErrNotFound) {
		return model.RegistrationOpen, nil
	}
	if err != nil {
		return "", err
	}
	if !model.ValidRegistrationMode(v) {
		return model.RegistrationOpen, nil
	}
	return v, nil
}

// SetRegistrationMode updates the registration mode.
func (s *Store) SetRegistrationMode(ctx context.Context, mode, now string) error {
	if !model.ValidRegistrationMode(mode) {
		return fmt.Errorf("invalid registration mode %q", mode)
	}
	return s.SetSetting(ctx, settingRegistrationMode, mode, now)
}
