package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/Yasin4261/food-delivery/internal/domain"
)

// RunCardRemovals retries provider-side deletions for anonymized accounts.
func RunCardRemovals(ctx context.Context, queue domain.CardRemovalQueue, gateway domain.PaymentGateway) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		id, card, err := queue.Claim(ctx)
		if err != nil {
			slog.Warn("could not claim queued saved-card removal")
		} else if id != 0 {
			requestCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := gateway.DeleteStoredCard(requestCtx, card.CardUserKey, card.CardToken)
			cancel()
			if err != nil {
				slog.Warn("saved-card removal will be retried", "operation_id", id)
			} else if err := queue.Done(ctx, id); err != nil {
				slog.Warn("could not acknowledge saved-card removal", "operation_id", id)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
