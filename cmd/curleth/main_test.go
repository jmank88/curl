package main

import (
	"encoding/json"
	"flag"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

var update = flag.Bool("update", false, "update testscript golden files")

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"curleth": main,
	})
}

func TestScript(t *testing.T) {
	if err := filepath.WalkDir("testdata", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		match, err := filepath.Glob(filepath.Join(path, "*.txtar"))
		if err != nil {
			return err
		}
		if len(match) == 0 {
			return nil
		}
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			testscript.Run(t, testscript.Params{
				Dir:           path,
				UpdateScripts: *update,
			})
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTypedParams(t *testing.T) {
	tests := []struct {
		name   string
		method string
		in     []string
		want   []any
	}{
		{
			name:   "booleans null decimal hex strings",
			method: "eth_getBlockByNumber",
			in:     []string{"0", "28349565", "true", "false", "null", "latest", "-1", "+5"},
			want:   []any{"0x0", "0x1b0947d", true, false, nil, "latest", "-1", "+5"},
		},
		{
			name:   "raw json object and array",
			method: "eth_feeHistory",
			in:     []string{"10", "latest", `[25,50,75]`, `{"a":1}`, `{invalid`},
			want:   []any{"0xa", "latest", json.RawMessage(`[25,50,75]`), json.RawMessage(`{"a":1}`), `{invalid`},
		},
		{
			name:   "sendRawTransactionSync integer timeout",
			method: "eth_sendRawTransactionSync",
			in:     []string{"0xdeadbeef", "5000"},
			want:   []any{"0xdeadbeef", int64(5000)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := typedParams(tc.method, tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("typedParams(%q, %v) = %#v, want %#v", tc.method, tc.in, got, tc.want)
			}
		})
	}
}

func TestLiveHTTP(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not found in PATH")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "eth_getBlockByNumber":
			if got := r.Header.Get("X-Api-Key"); got != "secret" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"missing key"}`))
				return
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"number":"0x1","hash":"0xabc"}}`))
		case "eth_call":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"execution reverted"}}`))
		default:
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x1"}`))
		}
	}))
	t.Cleanup(srv.Close)

	// Closed server URL triggers a deterministic curl connection-refused exit error.
	deadSrv := httptest.NewServer(http.NotFoundHandler())
	deadURL := deadSrv.URL
	deadSrv.Close()

	const script = `# Pretty response and custom header
exec curleth -p -id 1 -H 'X-Api-Key: secret' eth getBlockByNumber latest false $RPC_URL
cmp stdout pretty.json

# Plain (non-pretty) response
exec curleth -id 1 eth chainId $RPC_URL
cmp stdout chain_id.txt

# JSON-RPC -32000 error exits non-zero with Server error
! exec curleth -id 1 eth call -to 0x1 $RPC_URL
stderr 'jsonrpc error: -32000 \(Server error\): execution reverted'

# Non-JSON-RPC gateway error exits non-zero with raw payload
! exec curleth -id 1 eth getBlockByNumber latest false $RPC_URL
stderr 'missing key'

# Curl connection error propagates curl exit code
! exec curleth -id 1 eth chainId $DEAD_URL
stderr 'exit status'

-- pretty.json --
{
  "number": "0x1",
  "hash": "0xabc"
}
-- chain_id.txt --
"0x1"
`

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "live.txtar"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	testscript.Run(t, testscript.Params{
		Dir: dir,
		Setup: func(e *testscript.Env) error {
			e.Setenv("RPC_URL", srv.URL)
			e.Setenv("DEAD_URL", deadURL)
			return nil
		},
	})
}
