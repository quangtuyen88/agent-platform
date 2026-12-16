package githubapp

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type httpWriter = http.ResponseWriter

type httpReq = http.Request

func newServer(t *testing.T, fn func(http.ResponseWriter, *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(fn))
	t.Cleanup(srv.Close)
	return srv
}

// Keep io imported if a future test reads bodies through this helper file.
var _ = io.EOF
