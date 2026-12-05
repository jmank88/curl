package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"

	"github.com/jmank88/curl"
)

const maxRandomID = 1 << 53 // IEEE-754 Number.MAX_SAFE_INTEGER bound for JS JSON-RPC proxies.

type Config struct {
	curl.Config

	ID int // JSONRPC ID - random if < 0.
}

// Do calls Config.Do with the zero value defaults.
func Do(ctx context.Context, url, method string, params ...any) ([]byte, error) {
	return Config{}.Do(ctx, url, method, params...)
}

// DoInto calls Config.DoInto with the zero value defaults.
func DoInto(ctx context.Context, url string, dst any, method string, params ...any) error {
	return Config{}.DoInto(ctx, url, dst, method, params...)
}

// Batch calls Config.Batch with the zero value defaults.
func Batch(ctx context.Context, url string, reqs ...Request) ([]Response, error) {
	return Config{}.Batch(ctx, url, reqs...)
}

func (c Config) Request(method string, params ...any) (req Request) {
	req.Version = "2.0"
	if c.ID < 0 {
		req.ID = rand.IntN(maxRandomID)
	} else {
		req.ID = c.ID
	}
	req.Method = method
	if params == nil {
		params = []any{}
	}
	req.Params = params
	return
}

// Do POSTs a request and returns the raw result bytes, or an error.
// Responses which contain errors will be of the type *Error.
func (c Config) Do(ctx context.Context, url string, method string, params ...any) ([]byte, error) {
	var raw json.RawMessage
	err := c.PostJSON(ctx, url, c.Request(method, params...), &raw)
	if err != nil {
		return nil, err
	}
	if c.Nop {
		return nil, nil
	}
	var resp Response
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal jsonrpc response: %w: %s", err, string(raw))
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	if len(resp.Result) == 0 {
		return nil, fmt.Errorf("missing jsonrpc result in response: %s", string(raw))
	}
	return resp.Result, nil
}

// DoInto calls Do and unmarshals the JSON result into dst.
func (c Config) DoInto(ctx context.Context, url string, dst any, method string, params ...any) error {
	res, err := c.Do(ctx, url, method, params...)
	if err != nil || c.Nop || dst == nil {
		return err
	}
	if err := json.Unmarshal(res, dst); err != nil {
		return fmt.Errorf("failed to unmarshal result: %w: %s", err, string(res))
	}
	return nil
}

// Batch POSTs a JSON-RPC 2.0 batch of requests and returns the responses.
// If the server responds with a single JSON-RPC error object, it is returned as *Error.
func (c Config) Batch(ctx context.Context, url string, reqs ...Request) ([]Response, error) {
	if len(reqs) == 0 {
		return nil, nil
	}
	var raw json.RawMessage
	if err := c.PostJSON(ctx, url, reqs, &raw); err != nil {
		return nil, err
	}
	if c.Nop {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var resp Response
		if err := json.Unmarshal(trimmed, &resp); err == nil && resp.Error != nil {
			return nil, resp.Error
		}
	}
	var resps []Response
	if err := json.Unmarshal(trimmed, &resps); err != nil {
		return nil, fmt.Errorf("failed to unmarshal batch response: %w: %s", err, string(raw))
	}
	return resps, nil
}

type Request struct {
	Version string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type Response struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *Error          `json:"error"`
}

// Error represents a jsonrpc error, and formats with full details and a code description.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Error returns an error string of the form:
//
//	jsonrpc error: <code> (<description>): <message>[: data]
func (e *Error) Error() string {
	desc := "Unrecognized error"
	switch e.Code {
	case -32700:
		desc = "Parse error"
	case -32600:
		desc = "Invalid Request"
	case -32601:
		desc = "Method not found"
	case -32602:
		desc = "Invalid params"
	case -32603:
		desc = "Internal error"
	default:
		if -32000 >= e.Code && e.Code >= -32099 {
			desc = "Server error"
		}
	}

	s := fmt.Sprintf("jsonrpc error: %d (%s): %s", e.Code, desc, e.Message)
	if len(e.Data) == 0 || string(e.Data) == "null" {
		return s
	}
	return fmt.Sprintf("%s: %s", s, e.Data)
}
