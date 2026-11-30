package domain

import "context"

// PasswordResetRepository is the port for password-reset token persistence.
type PasswordResetRepository interface {
	Create(ctx context.Context, token *PasswordResetToken) error
	// FindByHash returns the token with the given hash, or
	// ErrResetTokenNotFound.
	FindByHash(ctx context.Context, tokenHash string) (*PasswordResetToken, error)
	// Redeem consumes an eligible token and updates the active account in one transaction.
	Redeem(ctx context.Context, token *PasswordResetToken, passwordHash string) error
}
