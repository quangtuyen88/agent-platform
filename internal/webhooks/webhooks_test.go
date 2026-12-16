package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestGitHubSignatureAndNormalize(t *testing.T) {
	body := []byte(`{"action":"labeled","label":{"name":"flaky-test"},"sender":{"login":"ada","type":"User"},"repository":{"full_name":"org/service-a"}}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write(body)
	header := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := VerifyGitHub("secret", body, header); err != nil {
		t.Fatal(err)
	}
	if err := VerifyGitHub("secret", body, "sha256=nope"); err == nil {
		t.Fatal("bad signature accepted")
	}
	event, err := NormalizeGitHub("issues.labeled", body)
	if err != nil {
		t.Fatal(err)
	}
	label := event["label"].(map[string]any)
	if label["name"] != "flaky-test" {
		t.Fatal(event)
	}
	if AuthorKind("agent-platform[bot]") != "agent" || AuthorKind("dependabot[bot]") != "bot" || AuthorKind("ada") != "human" {
		t.Fatal("author kind")
	}
	prBody := []byte(`{"action":"opened","sender":{"login":"agent-platform[bot]"},"repository":{"full_name":"acme/app"},"pull_request":{"number":7,"html_url":"https://github.com/acme/app/pull/7","merged":false,"user":{"login":"agent-platform[bot]"}}}`)
	prEvent, err := NormalizeGitHub("pull_request", prBody)
	if err != nil {
		t.Fatal(err)
	}
	if prEvent["type"] != "pull_request.opened" {
		t.Fatal(prEvent["type"])
	}
	repo, number, html, author, merged, ok := PullRequestFrom(prEvent)
	if !ok || repo != "acme/app" || number != 7 || html == "" || author != "agent" || merged {
		t.Fatal(repo, number, html, author, merged, ok)
	}
	alert, err := NormalizeAlertmanager([]byte(`{"status":"firing","alerts":[{"status":"firing","labels":{"severity":"critical"}}]}`))
	if err != nil || alert["type"] != "firing" {
		t.Fatal(alert, err)
	}
	labels := alert["commonLabels"].(map[string]any)
	if labels["severity"] != "critical" {
		t.Fatal(alert)
	}
}

func TestSlackAndAlertSignatures(t *testing.T) {
	now := time.Now()
	ts := now.Format("2006") // wrong on purpose first
	_ = ts
	stamp := now.Unix()
	body := "{}"
	mac := hmac.New(sha256.New, []byte("slack"))
	_, _ = mac.Write([]byte("v0:" + itoa(stamp) + ":" + body))
	header := "v0=" + hex.EncodeToString(mac.Sum(nil))
	if err := VerifySlack("slack", itoa(stamp), body, header, now); err != nil {
		t.Fatal(err)
	}
	if err := VerifySlack("slack", "1", body, header, now); err == nil {
		t.Fatal("stale slack timestamp accepted")
	}
	if err := VerifyAlertmanager("alert-secret", "Bearer alert-secret"); err != nil {
		t.Fatal(err)
	}
	if err := VerifyGitLab("gl", "gl"); err != nil {
		t.Fatal(err)
	}
	if err := VerifyGitLab("gl", "no"); err == nil {
		t.Fatal("gitlab token accepted")
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
