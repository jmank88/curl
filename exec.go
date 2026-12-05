package curl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type Config struct {
	Cmds    bool // Print command. Redundant with Nop or Verbose.
	Nop     bool // Print command without running.
	Pretty  bool // Pretty JSON formatting.
	Verbose bool // Verbose logs.

	Headers []string  // Extra HTTP headers (passed via -H).
	Args    []string  // Extra curl arguments.
	Stderr  io.Writer // Where to write error logs.
}

// Do calls Config.Do with the zero value defaults.
func Do(ctx context.Context, method, url string, data []byte, args ...string) ([]byte, error) {
	return Config{}.Do(ctx, method, url, data, args...)
}

// Do constructs a curl command for method and url with optional body data and extra args,
// and executes it, unless Config.Nop is true.
func (c Config) Do(ctx context.Context, method, url string, data []byte, args ...string) ([]byte, error) {
	if c.Stderr == nil {
		c.Stderr = os.Stderr
	}

	cmdArgs := make([]string, 0, len(args)+2*len(c.Headers)+len(c.Args)+8)
	cmdArgs = append(cmdArgs, args...)
	for _, h := range c.Headers {
		cmdArgs = append(cmdArgs, "-H", h)
	}
	cmdArgs = append(cmdArgs, c.Args...)
	cmdArgs = append(cmdArgs, "-sS") // --silent --show-error
	if c.Verbose {
		cmdArgs = append(cmdArgs, "-v")
	}
	if method != "" && method != "GET" {
		cmdArgs = append(cmdArgs, "-X", method)
	}
	if data != nil {
		cmdArgs = append(cmdArgs, "--data-raw", string(data))
	}
	if strings.HasPrefix(url, "-") {
		cmdArgs = append(cmdArgs, "--")
	}
	cmdArgs = append(cmdArgs, url)

	if c.Nop || c.Cmds || c.Verbose {
		_, _ = fmt.Fprintln(c.Stderr, formatCommand("curl", cmdArgs))
	}
	if c.Nop {
		return nil, nil
	}

	cmd := exec.CommandContext(ctx, "curl", cmdArgs...)
	cmd.Stderr = c.Stderr
	b, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	if c.Verbose {
		_, _ = fmt.Fprintln(c.Stderr, string(b))
	}
	return b, nil
}

// Get calls Config.Get with the zero value defaults.
func Get(ctx context.Context, url string, args ...string) ([]byte, error) {
	return Config{}.Get(ctx, url, args...)
}

// Get constructs a curl command to GET url using args, and executes it, unless Config.Nop is true.
func (c Config) Get(ctx context.Context, url string, args ...string) ([]byte, error) {
	return c.Do(ctx, "GET", url, nil, args...)
}

// GetJSON calls Config.GetJSON with the zero value defaults.
func GetJSON(ctx context.Context, url string, resp any, args ...string) error {
	return Config{}.GetJSON(ctx, url, resp, args...)
}

// GetJSON calls Get with an Accept JSON header, and unmarshals the response into resp.
func (c Config) GetJSON(ctx context.Context, url string, resp any, args ...string) error {
	callArgs := make([]string, 0, len(args)+2)
	callArgs = append(callArgs, "-H", "Accept: application/json")
	callArgs = append(callArgs, args...)
	respB, err := c.Get(ctx, url, callArgs...)
	if err != nil {
		return fmt.Errorf("failed to get: %w", err)
	}
	if !c.Nop && resp != nil {
		if err := json.Unmarshal(respB, resp); err != nil {
			return fmt.Errorf("failed to unmarshal response: %w: %s", err, string(respB))
		}
	}
	return nil
}

// Post calls Config.Post with the zero value defaults.
func Post(ctx context.Context, url string, data []byte, args ...string) ([]byte, error) {
	return Config{}.Post(ctx, url, data, args...)
}

// Post constructs a curl command to POST data to url using args, and executes it, unless Config.Nop is true.
func (c Config) Post(ctx context.Context, url string, data []byte, args ...string) ([]byte, error) {
	return c.Do(ctx, "POST", url, data, args...)
}

// PostJSON calls Config.PostJSON with the zero value defaults.
func PostJSON(ctx context.Context, url string, req, resp any, args ...string) error {
	return Config{}.PostJSON(ctx, url, req, resp, args...)
}

// PostJSON calls Post with req marshalled as JSON, and unmarshals the response into resp.
func (c Config) PostJSON(ctx context.Context, url string, req, resp any, args ...string) error {
	reqB, err := c.marshalJSON(req)
	if err != nil {
		return fmt.Errorf("failed to marshal json: %w", err)
	}
	callArgs := make([]string, 0, len(args)+2)
	callArgs = append(callArgs, "-H", "Content-Type: application/json")
	callArgs = append(callArgs, args...)
	respB, err := c.Post(ctx, url, reqB, callArgs...)
	if err != nil {
		return fmt.Errorf("failed to post: %w", err)
	}
	if !c.Nop && resp != nil {
		if err := json.Unmarshal(respB, resp); err != nil {
			return fmt.Errorf("failed to unmarshal response: %w: %s", err, string(respB))
		}
	}
	return nil
}

func (c Config) marshalJSON(req any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if c.Pretty {
		e.SetIndent("", "  ")
	}
	if err := e.Encode(req); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

func formatCommand(name string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, shellQuote(name))
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if strings.ContainsFunc(s, func(r rune) bool { return !isSafeShellChar(r) }) {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}

func isSafeShellChar(c rune) bool {
	switch c {
	case '-', '_', '.', '/', ':', '=', '@', '%', '+', ',':
		return true
	default:
		return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
}
