package githubapp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRefreshUserToken(t *testing.T) {
	var sawGrant string
	var sawRefresh bool
	srv := newServer(t, func(w httpWriter, r *httpReq) {
		if r.URL.Path != "/login/oauth/access_token" {
			t.Fatalf("path %s", r.URL.Path)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		sawGrant = body["grant_type"]
		sawRefresh = body["refresh_token"] == "ghr_refresh_value"
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ghu_minted","expires_in":1800,"token_type":"bearer"}`))
	})
	broker := &Broker{
		AppID:        42,
		ClientID:     "Iv1.test",
		ClientSecret: "client-secret",
		TokenURL:     srv.URL + "/login/oauth/access_token",
		HTTP:         srv.Client(),
	}
	tok, err := broker.RefreshUserToken(context.Background(), "ghr_refresh_value")
	if err != nil {
		t.Fatal(err)
	}
	if sawGrant != "refresh_token" || !sawRefresh {
		t.Fatalf("grant not forwarded")
	}
	if tok.AccessToken != "ghu_minted" || tok.TTL != 1800*time.Second {
		t.Fatalf("%+v", tok)
	}
}

func TestAppJWTSignsWithPrivateKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	broker := &Broker{AppID: 99, PrivateKey: key, Now: func() time.Time { return time.Unix(1_700_000_000, 0) }}
	jwt, err := broker.AppJWT()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatal(jwt)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"iss":"99"`) {
		t.Fatal(string(raw))
	}
}

func TestInstallationTokenUsesAppJWT(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var auth string
	srv := newServer(t, func(w httpWriter, r *httpReq) {
		auth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"ghs_install","expires_at":"2099-01-01T00:00:00Z"}`))
	})
	broker := &Broker{AppID: 7, PrivateKey: key, APIBase: srv.URL, HTTP: srv.Client()}
	tok, err := broker.InstallationToken(context.Background(), 15, []string{"acme/app"})
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "ghs_install" {
		t.Fatal(tok.AccessToken)
	}
	if !strings.HasPrefix(auth, "Bearer ") {
		t.Fatal(auth)
	}
}
