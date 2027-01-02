package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type LoginMethod string

const (
	Email  LoginMethod = "email"
	Apple  LoginMethod = "apple"
	Google LoginMethod = "google"
	Phone  LoginMethod = "phone"
)

type Wallet struct {
	ID      string
	Address string
}

type Privy interface {
	VerifyToken(ctx context.Context, token string) (privyUserID string, err error)
	LoginMethods(ctx context.Context, privyUserID string) ([]LoginMethod, error)
	FindOrCreateWallet(ctx context.Context, privyUserID string) (Wallet, error)
}

func BearerToken(r *http.Request) (string, error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", errs.New(errs.Unauthorized, "the request carries no bearer token")
	}
	return token, nil
}
