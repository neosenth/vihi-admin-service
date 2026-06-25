package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MediaProxy is a same-origin reverse proxy for auth-gated CDN media.
//
// The CDN (a Cloudflare Worker) requires a short-lived HS256 token (query param
// or cookie). The admin console runs on a private host that is neither a
// vihi.neosenth.com subdomain (so a media cookie can't be set) nor in the CDN's
// CORS allowlist (so hls.js can't fetch cross-origin). Proxying media through
// admin-service under /cdn keeps every media request same-origin and injects a
// freshly-minted token on the upstream side — so thumbnails (<img>) and HLS
// (hls.js, whose relative segment URLs resolve back through /cdn) both work
// without any token handling in the browser.
type MediaProxy struct {
	cdnDomain string
	secret    string
	client    *http.Client
}

func NewMediaProxy(cdnDomain, secret string) *MediaProxy {
	return &MediaProxy{
		cdnDomain: cdnDomain,
		secret:    secret,
		client:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Enabled reports whether the proxy is configured (CDN domain + signing secret).
func (p *MediaProxy) Enabled() bool {
	return p != nil && p.cdnDomain != "" && p.secret != ""
}

// RewriteURL turns an absolute CDN media URL into a same-origin /cdn path so the
// browser fetches it through this proxy. Non-CDN or empty URLs are returned
// unchanged (and an unconfigured proxy is a no-op).
func (p *MediaProxy) RewriteURL(raw string) string {
	if !p.Enabled() || raw == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if !strings.EqualFold(u.Host, p.cdnDomain) {
		return raw
	}
	out := "/cdn/" + strings.TrimPrefix(u.Path, "/")
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out
}

// UnrewriteURL is the inverse of RewriteURL: it turns a same-origin /cdn path
// back into the absolute CDN URL (dropping any token query) so curated image
// URLs are persisted in canonical form, even if the console echoes a proxy path
// on save. Absolute or empty URLs are returned unchanged.
func (p *MediaProxy) UnrewriteURL(raw string) string {
	if !p.Enabled() || raw == "" {
		return raw
	}
	if !strings.HasPrefix(raw, "/cdn/") {
		return raw
	}
	key := strings.TrimPrefix(raw, "/cdn/")
	if i := strings.IndexByte(key, '?'); i >= 0 {
		key = key[:i]
	}
	return "https://" + p.cdnDomain + "/" + key
}

// ServeHTTP handles GET/HEAD /cdn/<key>, streaming the object from the CDN with a
// minted access token injected.
func (p *MediaProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !p.Enabled() {
		http.Error(w, "media proxy not configured", http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/cdn/")
	if key == "" || strings.Contains(key, "..") || strings.Contains(key, "\\") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	token, err := mintMediaToken(p.secret, 6*time.Hour)
	if err != nil {
		http.Error(w, "token error", http.StatusInternalServerError)
		return
	}
	upstream := url.URL{Scheme: "https", Host: p.cdnDomain, Path: "/" + key}
	q := r.URL.Query()
	q.Set("token", token)
	upstream.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(r.Context(), r.Method, upstream.String(), nil)
	if err != nil {
		http.Error(w, "upstream error", http.StatusInternalServerError)
		return
	}
	// Forward Range so video seeking works when the CDN honours it.
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		http.Error(w, "upstream fetch failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified", "Cache-Control"} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// Rewrite HLS playlists so any absolute CDN URLs point back through this
	// same-origin proxy (relative URIs already resolve against /cdn). Playlists
	// are tiny, so buffering them is cheap; everything else streams.
	if r.Method == http.MethodGet && resp.StatusCode == http.StatusOK && strings.HasSuffix(strings.ToLower(key), ".m3u8") {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			http.Error(w, "playlist read failed", http.StatusBadGateway)
			return
		}
		rewritten := p.rewritePlaylist(body)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(rewritten)))
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(rewritten)
		return
	}

	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

// rewritePlaylist replaces absolute CDN media URLs in an HLS playlist with the
// same-origin /cdn path so child playlists, segments, keys and maps load through
// this proxy. Relative URIs are left untouched (they resolve correctly already).
func (p *MediaProxy) rewritePlaylist(body []byte) []byte {
	s := string(body)
	for _, scheme := range []string{"https://", "http://"} {
		s = strings.ReplaceAll(s, scheme+p.cdnDomain+"/", "/cdn/")
	}
	return []byte(s)
}

// mintMediaToken builds an HS256 JWT ({iat, exp}) matching the CDN auth worker's
// expectations. Returns "" when no secret is configured.
func mintMediaToken(secret string, ttl time.Duration) (string, error) {
	if secret == "" {
		return "", fmt.Errorf("media auth secret not configured")
	}
	now := time.Now()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadJSON, err := json.Marshal(map[string]int64{"iat": now.Unix(), "exp": now.Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadJSON)
	signingInput := header + "." + payload
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}
