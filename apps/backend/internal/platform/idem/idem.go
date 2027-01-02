package idem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	Header       = "Idempotency-Key"
	maxBodyBytes = 1 << 20
)

type Middleware struct {
	Store *Store
	Log   *slog.Logger
	User  func(r *http.Request) (uuid.UUID, error)
	Fail  func(w http.ResponseWriter, r *http.Request, err error)
}

func (m Middleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, key, hash, err := m.identify(w, r)
		if err != nil {
			m.Fail(w, r, err)
			return
		}
		claim, err := m.Store.Claim(r.Context(), user, key, hash)
		if err != nil {
			m.Fail(w, r, err)
			return
		}
		if claim.Stored != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(int(claim.Stored.Status))
			_, _ = w.Write(claim.Stored.Body)
			return
		}
		held := &heldReply{header: http.Header{}, status: http.StatusOK}
		next.ServeHTTP(held, r)
		if err := m.settle(context.WithoutCancel(r.Context()), claim, held); err != nil {
			m.Log.ErrorContext(r.Context(), "idempotency key not settled", slog.Any("error", err))
		}
		maps.Copy(w.Header(), held.header)
		w.WriteHeader(int(held.status))
		_, _ = w.Write(held.body.Bytes())
	})
}

func (m Middleware) identify(w http.ResponseWriter, r *http.Request) (uuid.UUID, string, []byte, error) {
	user, err := m.User(r)
	if err != nil {
		return uuid.Nil, "", nil, err
	}
	key, err := uuid.Parse(r.Header.Get(Header))
	if err != nil {
		return uuid.Nil, "", nil, errs.New(errs.InvalidInput, Header+" must be a uuid")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		return uuid.Nil, "", nil, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read request body")
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	hash := sha256.New()
	_, _ = fmt.Fprintf(hash, "%q %q %s\n", r.Method, r.URL.RequestURI(), user)
	_, _ = hash.Write(body)
	return user, key.String(), hash.Sum(nil), nil
}

func (m Middleware) settle(ctx context.Context, claim Claim, held *heldReply) error {
	isRefusedForNow := held.status == http.StatusUnauthorized || held.status == http.StatusTooManyRequests
	if isRefusedForNow || held.status >= http.StatusInternalServerError {
		return m.Store.Release(ctx, claim)
	}
	return m.Store.Complete(ctx, claim, Reply{Status: held.status, Body: held.body.Bytes()})
}

type heldReply struct {
	header    http.Header
	status    int32
	isStarted bool
	body      bytes.Buffer
}

func (h *heldReply) Header() http.Header { return h.header }

func (h *heldReply) WriteHeader(status int) {
	if !h.isStarted && status >= 100 && status <= 999 {
		h.status = int32(status)
		h.isStarted = true
	}
}

func (h *heldReply) Write(body []byte) (int, error) {
	h.isStarted = true
	_, _ = h.body.Write(body)
	return len(body), nil
}
