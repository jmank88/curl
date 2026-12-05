package curl

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestShellQuote(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"curl", "curl"},
		{"-sS", "-sS"},
		{"https://rpc.gochain.io", "https://rpc.gochain.io"},
		{"", "''"},
		{"Content-Type: application/json", "'Content-Type: application/json'"},
		{`{"jsonrpc":"2.0","id":1}`, `'{"jsonrpc":"2.0","id":1}'`},
		{"it's", `'it'\''s'`},
		{"https://rpc.example.com?key=a&b=2", "'https://rpc.example.com?key=a&b=2'"},
		{"line1\nline2", "'line1\nline2'"},
	}
	for _, tc := range tests {
		if got := shellQuote(tc.in); got != tc.want {
			t.Errorf("shellQuote(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestConfigNop(t *testing.T) {
	t.Run("PostJSON with headers and args", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := Config{
			Nop:     true,
			Headers: []string{"Authorization: Bearer tok"},
			Args:    []string{"--max-time", "5"},
			Stderr:  &stderr,
		}
		req := struct {
			A string `json:"a"`
		}{A: "x&y<z>"}

		if err := cfg.PostJSON(context.Background(), "https://example.com", req, nil); err != nil {
			t.Fatalf("PostJSON: %v", err)
		}
		want := "curl -H 'Content-Type: application/json' -H 'Authorization: Bearer tok' --max-time 5 -sS -X POST --data-raw '{\"a\":\"x&y<z>\"}' https://example.com\n"
		if got := stderr.String(); got != want {
			t.Errorf("stderr =\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("Get omits -X and --data-raw", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := Config{Nop: true, Stderr: &stderr}
		if _, err := cfg.Get(context.Background(), "https://example.com"); err != nil {
			t.Fatalf("Get: %v", err)
		}
		want := "curl -sS https://example.com\n"
		if got := stderr.String(); got != want {
			t.Errorf("stderr = %q, want %q", got, want)
		}
	})

	t.Run("URL starting with dash gets -- separator", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := Config{Nop: true, Stderr: &stderr}
		if _, err := cfg.Get(context.Background(), "-bad"); err != nil {
			t.Fatalf("Get: %v", err)
		}
		want := "curl -sS -- -bad\n"
		if got := stderr.String(); got != want {
			t.Errorf("stderr = %q, want %q", got, want)
		}
	})

	t.Run("does not mutate caller args slice", func(t *testing.T) {
		var stderr bytes.Buffer
		backing := make([]string, 2, 10)
		backing[0], backing[1] = "-H", "X-Test: 1"
		orig := slices.Clone(backing[:cap(backing)])

		cfg := Config{Nop: true, Stderr: &stderr}
		if _, err := cfg.Post(context.Background(), "https://example.com", []byte("hi"), backing...); err != nil {
			t.Fatalf("Post: %v", err)
		}
		if !slices.Equal(backing[:cap(backing)], orig) {
			t.Errorf("caller backing array mutated: got %v, want %v", backing[:cap(backing)], orig)
		}
	})
}

func requireCurl(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not found in PATH")
	}
}

func TestHTTPIntegration(t *testing.T) {
	requireCurl(t)

	t.Run("PostJSON round-trip and headers", func(t *testing.T) {
		type payload struct {
			Msg string `json:"msg"`
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("method = %s, want POST", r.Method)
			}
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer secret" {
				t.Errorf("Authorization = %q, want Bearer secret", got)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("ReadAll: %v", err)
			}
			var in payload
			if err := json.Unmarshal(body, &in); err != nil {
				t.Errorf("Unmarshal body %q: %v", body, err)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(payload{Msg: "echo:" + in.Msg})
		}))
		defer srv.Close()

		var stderr bytes.Buffer
		cfg := Config{
			Cmds:    true,
			Headers: []string{"Authorization: Bearer secret"},
			Stderr:  &stderr,
		}
		var out payload
		if err := cfg.PostJSON(context.Background(), srv.URL, payload{Msg: "a&b"}, &out); err != nil {
			t.Fatalf("PostJSON: %v", err)
		}
		if out.Msg != "echo:a&b" {
			t.Errorf("out.Msg = %q, want %q", out.Msg, "echo:a&b")
		}
		if !strings.Contains(stderr.String(), "curl ") {
			t.Errorf("expected printed curl command in stderr, got %q", stderr.String())
		}
	})

	t.Run("PostJSON rejects non-pointer resp and handles null/nil", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"msg":"ok"}`))
		}))
		defer srv.Close()

		type payload struct {
			Msg string `json:"msg"`
		}
		var nonPtr payload
		if err := PostJSON(context.Background(), srv.URL, payload{}, nonPtr); err == nil {
			t.Errorf("expected error when passing non-pointer resp, got nil")
		}
		if err := PostJSON(context.Background(), srv.URL, payload{}, nil); err != nil {
			t.Errorf("expected nil error when resp is nil, got %v", err)
		}
	})

	t.Run("Post sends literal @-prefixed data via --data-raw", func(t *testing.T) {
		var gotBody string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			_, _ = w.Write([]byte("ok"))
		}))
		defer srv.Close()

		resp, err := Post(context.Background(), srv.URL, []byte("@/etc/passwd"))
		if err != nil {
			t.Fatalf("Post: %v", err)
		}
		if string(resp) != "ok" {
			t.Errorf("resp = %q, want ok", resp)
		}
		if gotBody != "@/etc/passwd" {
			t.Errorf("server received %q, want literal %q", gotBody, "@/etc/passwd")
		}
	})

	t.Run("GetJSON round-trip", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("method = %s, want GET", r.Method)
			}
			if got := r.Header.Get("Accept"); got != "application/json" {
				t.Errorf("Accept = %q, want application/json", got)
			}
			_, _ = w.Write([]byte(`{"status":"healthy"}`))
		}))
		defer srv.Close()

		var out map[string]string
		if err := GetJSON(context.Background(), srv.URL, &out); err != nil {
			t.Fatalf("GetJSON: %v", err)
		}
		if out["status"] != "healthy" {
			t.Errorf("out = %v, want status=healthy", out)
		}
	})
}
