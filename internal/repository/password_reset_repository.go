package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Yasin4261/food-delivery/internal/domain"
)

// PasswordResetRepository is the PostgreSQL adapter for
// domain.PasswordResetRepository.
type PasswordResetRepository struct {
	db *sql.DB
}

// NewPasswordResetRepository builds a PasswordResetRepository.
func NewPasswordResetRepository(db *sql.DB) *PasswordResetRepository {
	return &PasswordResetRepository{db: db}
}

// Create inserts a reset token and back-fills its id and created_at.
func (r *PasswordResetRepository) Create(ctx context.Context, t *domain.PasswordResetToken) error {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
		RETURNING id, created_at`, t.UserID, t.TokenHash, t.ExpiresAt).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return fmt.Errorf("create reset token: %w", err)
	}
	return nil
}

// FindByHash returns the token with the given hash, or ErrResetTokenNotFound.
func (r *PasswordResetRepository) FindByHash(ctx context.Context, tokenHash string) (*domain.PasswordResetToken, error) {
	t := &domain.PasswordResetToken{}
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, token_hash, expires_at, used_at, created_at
		FROM password_reset_tokens WHERE token_hash = $1`, tokenHash).
		Scan(&t.ID, &t.UserID, &t.TokenHash, &t.ExpiresAt, &t.UsedAt, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrResetTokenNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find reset token: %w", err)
	}
	return t, nil
}

// Redeem replaces the password and consumes the token atomically.
func (r *PasswordResetRepository) Redeem(ctx context.Context, token *domain.PasswordResetToken, passwordHash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin password reset: %w", err)
	}
	defer tx.Rollback()

	// Lock the user first, in the same order as account deletion.
	var userID int
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = $1 AND is_active FOR UPDATE`, token.UserID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrInvalidResetToken
	}
	if err != nil {
		return fmt.Errorf("lock reset user: %w", err)
	}

	var consumedID int
	err = tx.QueryRowContext(ctx, `
        UPDATE password_reset_tokens SET used_at = clock_timestamp()
        WHERE id = $1 AND user_id = $2 AND used_at IS NULL AND expires_at > clock_timestamp()
        RETURNING id`, token.ID, userID).Scan(&consumedID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrInvalidResetToken
	}
	if err != nil {
		return fmt.Errorf("consume password reset: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
        UPDATE users SET password_hash = $2, session_version = session_version + 1, updated_at = now()
        WHERE id = $1`, userID, passwordHash); err != nil {
		return fmt.Errorf("update reset password: %w", err)
	}
	return tx.Commit()
}
