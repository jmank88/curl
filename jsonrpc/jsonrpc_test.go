package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/jmank88/curl"
)

func TestErrorFormat(t *testing.T) {
	tests := []struct {
		err  Error
		want string
	}{
		{Error{Code: -32700, Message: "bad json"}, "jsonrpc error: -32700 (Parse error): bad json"},
		{Error{Code: -32600, Message: "bad req"}, "jsonrpc error: -32600 (Invalid Request): bad req"},
		{Error{Code: -32601, Message: "nope"}, "jsonrpc error: -32601 (Method not found): nope"},
		{Error{Code: -32602, Message: "bad arg"}, "jsonrpc error: -32602 (Invalid params): bad arg"},
		{Error{Code: -32603, Message: "boom"}, "jsonrpc error: -32603 (Internal error): boom"},
		{Error{Code: -32000, Message: "execution reverted"}, "jsonrpc error: -32000 (Server error): execution reverted"},
		{Error{Code: -32050, Message: "mid range"}, "jsonrpc error: -32050 (Server error): mid range"},
		{Error{Code: -32099, Message: "low bound"}, "jsonrpc error: -32099 (Server error): low bound"},
		{Error{Code: -32100, Message: "out of range"}, "jsonrpc error: -32100 (Unrecognized error): out of range"},
		{Error{Code: -31999, Message: "out of range"}, "jsonrpc error: -31999 (Unrecognized error): out of range"},
		{Error{Code: 3, Message: "reverted", Data: json.RawMessage(`"0x08c379a0"`)}, `jsonrpc error: 3 (Unrecognized error): reverted: "0x08c379a0"`},
		{Error{Code: -32000, Message: "null data", Data: json.RawMessage(`null`)}, "jsonrpc error: -32000 (Server error): null data"},
	}
	for _, tc := range tests {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("Error(%+v).Error() = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestRequest(t *testing.T) {
	t.Run("zero params marshals as empty array", func(t *testing.T) {
		cfg := Config{ID: 7}
		req := cfg.Request("eth_blockNumber")
		b, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		want := `{"jsonrpc":"2.0","id":7,"method":"eth_blockNumber","params":[]}`
		if string(b) != want {
			t.Errorf("got %s, want %s", b, want)
		}
	})

	t.Run("negative ID generates bounded random ID", func(t *testing.T) {
		cfg := Config{ID: -1}
		for range 50 {
			req := cfg.Request("eth_chainId")
			if req.ID < 0 || req.ID >= maxRandomID {
				t.Fatalf("random ID %d out of range [0, %d)", req.ID, maxRandomID)
			}
		}
	})
}

func requireCurl(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not found in PATH")
	}
}

func TestDoAndBatch(t *testing.T) {
	requireCurl(t)

	t.Run("Do and DoInto success", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req Request
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("Decode: %v", err)
			}
			if req.Method != "eth_chainId" {
				t.Errorf("Method = %q, want eth_chainId", req.Method)
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x1"}`))
		}))
		defer srv.Close()

		cfg := Config{ID: 1}
		raw, err := cfg.Do(context.Background(), srv.URL, "eth_chainId")
		if err != nil {
			t.Fatalf("Do: %v", err)
		}
		if string(raw) != `"0x1"` {
			t.Errorf("raw = %s, want %q", raw, `"0x1"`)
		}

		var chainID string
		if err := cfg.DoInto(context.Background(), srv.URL, &chainID, "eth_chainId"); err != nil {
			t.Fatalf("DoInto: %v", err)
		}
		if chainID != "0x1" {
			t.Errorf("chainID = %q, want 0x1", chainID)
		}
	})

	t.Run("Do allows JSON null result", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":null}`))
		}))
		defer srv.Close()

		raw, err := Do(context.Background(), srv.URL, "eth_getTransactionReceipt", "0x00")
		if err != nil {
			t.Fatalf("Do: %v", err)
		}
		if string(raw) != "null" {
			t.Errorf("raw = %q, want null", raw)
		}
	})

	t.Run("Do returns *Error on jsonrpc error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"execution reverted","data":"0xdead"}}`))
		}))
		defer srv.Close()

		_, err := Do(context.Background(), srv.URL, "eth_call")
		var rpcErr *Error
		if !errors.As(err, &rpcErr) {
			t.Fatalf("expected *Error, got %T: %v", err, err)
		}
		if want := `jsonrpc error: -32000 (Server error): execution reverted: "0xdead"`; rpcErr.Error() != want {
			t.Errorf("Error() = %q, want %q", rpcErr.Error(), want)
		}
	})

	t.Run("Do errors on non-jsonrpc JSON payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
		}))
		defer srv.Close()

		_, err := Do(context.Background(), srv.URL, "eth_blockNumber")
		if err == nil || !strings.Contains(err.Error(), "Unauthorized") {
			t.Errorf("expected error mentioning Unauthorized, got %v", err)
		}
	})

	t.Run("Nop skips network call", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := Config{
			Config: curl.Config{Nop: true, Stderr: &stderr},
			ID:     1,
		}
		raw, err := cfg.Do(context.Background(), "https://example.invalid", "eth_chainId")
		if err != nil || raw != nil {
			t.Fatalf("Nop Do = (%v, %v), want (nil, nil)", raw, err)
		}
		if !strings.Contains(stderr.String(), `"method":"eth_chainId"`) {
			t.Errorf("stderr missing method: %q", stderr.String())
		}
	})

	t.Run("Batch round-trip and single-error response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[{"jsonrpc":"2.0","id":1,"result":"0x1"},{"jsonrpc":"2.0","id":2,"result":"0x2"}]`))
		}))
		defer srv.Close()

		cfg := Config{ID: 1}
		r1 := cfg.Request("eth_chainId")
		cfg.ID = 2
		r2 := cfg.Request("eth_blockNumber")
		resps, err := cfg.Batch(context.Background(), srv.URL, r1, r2)
		if err != nil {
			t.Fatalf("Batch: %v", err)
		}
		if len(resps) != 2 || string(resps[0].Result) != `"0x1"` || string(resps[1].Result) != `"0x2"` {
			t.Errorf("unexpected batch responses: %+v", resps)
		}

		errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"batch disabled"}}`))
		}))
		defer errSrv.Close()

		_, err = cfg.Batch(context.Background(), errSrv.URL, r1)
		var rpcErr *Error
		if !errors.As(err, &rpcErr) || rpcErr.Code != -32600 {
			t.Errorf("expected *Error -32600, got %v", err)
		}
	})
}
