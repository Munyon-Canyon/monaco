package wire

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func Open(ctx context.Context, log *slog.Logger) (Backend, error) {
	usdc := os.Getenv("USDC_MINT")
	if usdc == "" {
		return Backend{}, errs.New(errs.InvalidInput, "USDC_MINT is not set")
	}
	uow, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return Backend{}, err
	}
	return New(Config{
		USDC: usdc, WebhookSecret: os.Getenv("SOLANA_WEBHOOK_SECRET"), External: NotBuilt(), UoW: uow, Log: log,
		Now: time.Now,
	}), nil
}
