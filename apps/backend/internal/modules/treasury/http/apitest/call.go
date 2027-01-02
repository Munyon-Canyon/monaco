package apitest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Request struct{ Path, Token, Key, Body string }

func Post(ctx context.Context, routes map[string]http.Handler, request Request) (isAccepted bool, body []byte) {
	mux := http.NewServeMux()
	for pattern, handler := range routes {
		mux.Handle(pattern, handler)
	}
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, request.Path, strings.NewReader(request.Body))
	r.Header.Set("Authorization", "Bearer "+request.Token)
	r.Header.Set(idem.Header, request.Key)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, r)
	return recorder.Code == http.StatusAccepted, recorder.Body.Bytes()
}
