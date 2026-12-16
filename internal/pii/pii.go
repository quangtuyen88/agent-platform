// Package pii tokenizes personal data before it leaves the VPC and restores it
// on the way back. When PresidioURL is set, entity spans come from Microsoft
// Presidio's /analyze API. Otherwise a local detector is used. The vault is
// not written to logs.
package pii

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	emailRE = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	ssnRE   = regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`)
	phoneRE = regexp.MustCompile(`\+\d[\d\-\s]{8,}\d`)
)

// Vault maps placeholder tokens back to the original spans.
type Vault struct {
	pairs map[string]string
}

// Masker finds PII and replaces it with reversible tokens.
type Masker interface {
	Mask(ctx context.Context, text string) (string, Vault, error)
}

// Restore puts the original spans back. Unknown tokens are left in place.
func Restore(text string, vault Vault) string {
	if len(vault.pairs) == 0 {
		return text
	}
	keys := make([]string, 0, len(vault.pairs))
	for token := range vault.pairs {
		keys = append(keys, token)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, token := range keys {
		text = strings.ReplaceAll(text, token, vault.pairs[token])
	}
	return text
}

// Empty reports whether the vault holds nothing.
func (v Vault) Empty() bool { return len(v.pairs) == 0 }

// Local detects emails, US SSNs, and E.164-like phone numbers.
type Local struct{}

// Mask replaces matches with <PII:n> tokens.
func (Local) Mask(_ context.Context, text string) (string, Vault, error) {
	masked, vault := maskSpans(text, localSpans(text))
	return masked, vault, nil
}

// Presidio calls a Presidio analyzer and tokenizes the returned spans.
type Presidio struct {
	BaseURL string
	HTTP    *http.Client
}

type span struct {
	start int
	end   int
	value string
}

func (p Presidio) Mask(ctx context.Context, text string) (string, Vault, error) {
	client := p.HTTP
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	body, _ := json.Marshal(map[string]string{"text": text, "language": "en"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.BaseURL, "/")+"/analyze", bytes.NewReader(body))
	if err != nil {
		return "", Vault{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", Vault{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", Vault{}, err
	}
	if res.StatusCode != http.StatusOK {
		return "", Vault{}, fmt.Errorf("presidio analyze status %d", res.StatusCode)
	}
	var found []struct {
		Start int `json:"start"`
		End   int `json:"end"`
	}
	if err := json.Unmarshal(raw, &found); err != nil {
		return "", Vault{}, err
	}
	spans := make([]span, 0, len(found))
	for _, item := range found {
		if item.Start < 0 || item.End > len(text) || item.Start >= item.End {
			continue
		}
		spans = append(spans, span{start: item.Start, end: item.End, value: text[item.Start:item.End]})
	}
	masked, vault := maskSpans(text, spans)
	return masked, vault, nil
}

func localSpans(text string) []span {
	var spans []span
	for _, re := range []*regexp.Regexp{emailRE, ssnRE, phoneRE} {
		for _, loc := range re.FindAllStringIndex(text, -1) {
			spans = append(spans, span{start: loc[0], end: loc[1], value: text[loc[0]:loc[1]]})
		}
	}
	return spans
}

func maskSpans(text string, spans []span) (string, Vault) {
	sort.Slice(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	vault := Vault{pairs: map[string]string{}}
	next := 1
	for _, item := range spans {
		if overlapsLater(spans, item) {
			continue
		}
		token := fmt.Sprintf("<PII:%d>", next)
		next++
		vault.pairs[token] = item.value
		text = text[:item.start] + token + text[item.end:]
	}
	return text, vault
}

func overlapsLater(spans []span, item span) bool {
	for _, other := range spans {
		if other.start == item.start && other.end == item.end {
			continue
		}
		if other.start <= item.start && other.end >= item.end && (other.start < item.start || other.end > item.end) {
			return true
		}
	}
	return false
}
