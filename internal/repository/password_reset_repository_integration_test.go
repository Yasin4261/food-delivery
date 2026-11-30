//go:build integration

package repository_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Yasin4261/food-delivery/internal/domain"
	"github.com/Yasin4261/food-delivery/internal/repository"
)

func TestPasswordResetRepository_RoundTrip(t *testing.T) {
	resetDB(t)
	repo := repository.NewPasswordResetRepository(testDB)
	user := seedUser(t, "reset@example.com")

	token := &domain.PasswordResetToken{
		UserID:    user.ID,
		TokenHash: "deadbeef",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := repo.Create(ctx(), token); err != nil {
		t.Fatalf("create: %v", err)
	}
	if token.ID == 0 || token.CreatedAt.IsZero() {
		t.Fatalf("create did not back-fill id/created_at: %+v", token)
	}

	got, err := repo.FindByHash(ctx(), "deadbeef")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if got.UserID != user.ID || got.UsedAt != nil || !got.Usable(time.Now()) {
		t.Errorf("unexpected token: %+v", got)
	}

	if err := repo.Redeem(ctx(), token, "new-hash"); err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if err := repo.Redeem(ctx(), token, "replayed-hash"); !errors.Is(err, domain.ErrInvalidResetToken) {
		t.Fatalf("replay: %v", err)
	}
	updated, err := repository.NewUserRepository(testDB).FindByID(ctx(), user.ID)
	if err != nil || updated.PasswordHash != "new-hash" {
		t.Fatalf("password did not persist: %v", err)
	}
	got, _ = repo.FindByHash(ctx(), "deadbeef")
	if got.UsedAt == nil || got.Usable(time.Now()) {
		t.Errorf("token should be consumed: %+v", got)
	}

	if _, err := repo.FindByHash(ctx(), "missing"); !errors.Is(err, domain.ErrResetTokenNotFound) {
		t.Errorf("find missing = %v, want ErrResetTokenNotFound", err)
	}
}

func TestPasswordResetRepository_RollbackAndConcurrentRedemption(t *testing.T) {
	resetDB(t)
	repo := repository.NewPasswordResetRepository(testDB)
	user := seedUser(t, "concurrent-reset@example.com")
	token := &domain.PasswordResetToken{UserID: user.ID, TokenHash: "concurrent", ExpiresAt: time.Now().Add(time.Hour)}
	if err := repo.Create(ctx(), token); err != nil {
		t.Fatal(err)
	}
	// A hash exceeding the column size fails after the token update.
	if err := repo.Redeem(ctx(), token, strings.Repeat("x", 256)); err == nil {
		t.Fatal("oversized hash should fail and roll back")
	}
	results := make(chan error, 2)
	for _, hash := range []string{"first-reset-hash", "second-reset-hash"} {
		go func() { results <- repo.Redeem(ctx(), token, hash) }()
	}
	first, second := <-results, <-results
	valid := first == nil && errors.Is(second, domain.ErrInvalidResetToken) ||
		second == nil && errors.Is(first, domain.ErrInvalidResetToken)
	if !valid {
		t.Fatalf("want one redemption and one invalid token, got %v and %v", first, second)
	}
}
