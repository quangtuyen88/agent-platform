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
