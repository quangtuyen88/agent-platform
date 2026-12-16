// Package githubapp mints short-lived GitHub App user-to-server tokens.
// The refresh token and the minted access token stay in the credential proxy.
package githubapp

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ParsePrivateKey reads a PKCS1 or PKCS8 PEM. The caller is the credential
// proxy, which loaded the PEM from Secrets Manager. Do not log the bytes.
func ParsePrivateKey(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, fmt.Errorf("github app private key is not PEM")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse github app private key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("github app private key is not RSA")
	}
	return key, nil
}

// Token is a short-lived user access token or installation token.
type Token struct {
	AccessToken string
	TokenType   string
	TTL         time.Duration
}

// Broker talks to GitHub's OAuth and App endpoints. Base URLs are injectable
// so tests can use httptest.
type Broker struct {
	AppID        int64
	ClientID     string
	ClientSecret string
	PrivateKey   *rsa.PrivateKey
	TokenURL     string
	APIBase      string
	HTTP         *http.Client
	Now          func() time.Time
}

func (b *Broker) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

func (b *Broker) http() *http.Client {
	if b.HTTP != nil {
		return b.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// AppJWT returns a GitHub App JSON Web Token signed with the App private key.
// It is used for installation tokens (service accounts, Phase 3). User-to-server
// session calls use RefreshUserToken instead.
func (b *Broker) AppJWT() (string, error) {
	if b.PrivateKey == nil {
		return "", fmt.Errorf("github app private key is not loaded")
	}
	now := b.now()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims := fmt.Sprintf(`{"iat":%d,"exp":%d,"iss":"%d"}`, now.Add(-60*time.Second).Unix(), now.Add(5*time.Minute).Unix(), b.AppID)
	payload := base64.RawURLEncoding.EncodeToString([]byte(claims))
	signingInput := header + "." + payload
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, b.PrivateKey, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("sign app jwt: %w", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// RefreshUserToken exchanges a user refresh token for a short-lived user-to-server
// access token. The refresh token is not returned to callers of the proxy.
func (b *Broker) RefreshUserToken(ctx context.Context, refreshToken string) (Token, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return Token{}, fmt.Errorf("refresh token is empty")
	}
	if b.TokenURL == "" {
		return Token{}, fmt.Errorf("token url is empty")
	}
	body, err := json.Marshal(map[string]string{
		"client_id":     b.ClientID,
		"client_secret": b.ClientSecret,
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
	})
	if err != nil {
		return Token{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.TokenURL, bytes.NewReader(body))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	res, err := b.http().Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("refresh user token: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Token{}, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Token{}, fmt.Errorf("refresh user token: status %d", res.StatusCode)
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		TokenType   string `json:"token_type"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Token{}, fmt.Errorf("decode token response: %w", err)
	}
	if parsed.Error != "" || parsed.AccessToken == "" {
		return Token{}, fmt.Errorf("github refused the refresh grant")
	}
	ttl := time.Duration(parsed.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 8 * time.Hour
	}
	return Token{AccessToken: parsed.AccessToken, TokenType: parsed.TokenType, TTL: ttl}, nil
}

// InstallationToken mints an installation access token. Phase 1 sessions do not
// call this; service-account triggers in Phase 3 will.
func (b *Broker) InstallationToken(ctx context.Context, installationID int64, repositories []string) (Token, error) {
	jwt, err := b.AppJWT()
	if err != nil {
		return Token{}, err
	}
	if b.APIBase == "" {
		return Token{}, fmt.Errorf("api base is empty")
	}
	payload := map[string]any{}
	if len(repositories) > 0 {
		payload["repositories"] = repositories
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Token{}, err
	}
	url := strings.TrimRight(b.APIBase, "/") + "/app/installations/" + strconv.FormatInt(installationID, 10) + "/access_tokens"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	res, err := b.http().Do(req)
	if err != nil {
		return Token{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Token{}, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Token{}, fmt.Errorf("installation token: status %d", res.StatusCode)
	}
	var parsed struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Token{}, err
	}
	if parsed.Token == "" {
		return Token{}, fmt.Errorf("empty installation token")
	}
	ttl := time.Until(parsed.ExpiresAt)
	if ttl <= 0 {
		ttl = time.Hour
	}
	return Token{AccessToken: parsed.Token, TokenType: "bearer", TTL: ttl}, nil
}
