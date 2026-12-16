package credentials

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func githubappServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ghu_minted","expires_in":600,"token_type":"bearer"}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}
