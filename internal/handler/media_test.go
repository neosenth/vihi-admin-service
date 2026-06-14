package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestMintMediaToken verifies the token matches what the CDN auth worker expects:
// three base64url segments, HS256 header, an unexpired exp, and a valid HMAC.
func TestMintMediaToken(t *testing.T) {
	const secret = "test-secret"
	tok, err := mintMediaToken(secret, time.Hour)
	if err != nil {
		t.Fatalf("mintMediaToken: %v", err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 segments, got %d", len(parts))
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode header: %v", err)
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		t.Fatalf("header json: %v", err)
	}
	if header.Alg != "HS256" {
		t.Fatalf("alg = %q, want HS256", header.Alg)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var payload struct {
		Iat int64 `json:"iat"`
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		t.Fatalf("payload json: %v", err)
	}
	if payload.Exp <= time.Now().Unix() {
		t.Fatalf("token already expired: exp=%d", payload.Exp)
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if parts[2] != want {
		t.Fatalf("signature mismatch")
	}
}

func TestMediaProxyRewriteURL(t *testing.T) {
	p := NewMediaProxy("media.vihi.neosenth.com", "secret")
	cases := []struct {
		in, want string
	}{
		{"https://media.vihi.neosenth.com/videos/abc/master.m3u8", "/cdn/videos/abc/master.m3u8"},
		{"https://media.vihi.neosenth.com/videos/abc/default.jpg?x=1", "/cdn/videos/abc/default.jpg?x=1"},
		{"https://other.example.com/x.jpg", "https://other.example.com/x.jpg"},
		{"", ""},
	}
	for _, c := range cases {
		if got := p.RewriteURL(c.in); got != c.want {
			t.Errorf("RewriteURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	// Unconfigured proxy is a no-op.
	if got := (&MediaProxy{}).RewriteURL("https://media.vihi.neosenth.com/x.jpg"); got != "https://media.vihi.neosenth.com/x.jpg" {
		t.Errorf("disabled proxy should not rewrite, got %q", got)
	}
}
