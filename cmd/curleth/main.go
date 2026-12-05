package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/posener/complete"

	"github.com/jmank88/curl/jsonrpc"
)

const env = "CURLETH"

var cfg jsonrpc.Config

func init() {
	flag.BoolVar(&cfg.Cmds, "x", false, "Print command")
	flag.BoolVar(&cfg.Nop, "n", false, "Print command without running")
	flag.BoolVar(&cfg.Pretty, "p", false, "Pretty JSON formatting")
	flag.BoolVar(&cfg.Verbose, "v", false, "Verbose logs")
	flag.IntVar(&cfg.ID, "id", -1, "JSONRPC ID - random if < 0")
	flag.Var((*stringSliceFlag)(&cfg.Headers), "H", "Extra HTTP header (repeatable, e.g. 'Authorization: Bearer ...')")
}

var cmd = complete.Command{
	Flags: complete.Flags{
		"-x":  complete.PredictNothing,
		"-n":  complete.PredictNothing,
		"-p":  complete.PredictNothing,
		"-v":  complete.PredictNothing,
		"-id": complete.PredictAnything,
		"-H":  complete.PredictAnything,
	},
	Sub: complete.Commands{
		"eth": {Sub: complete.Commands{
			"accounts":                         {},
			"blobBaseFee":                      {},
			"blockNumber":                      {},
			"call":                             {Flags: txFlags, Args: txCallBlockPredictor{}},
			"chainId":                          {},
			"coinbase":                         {},
			"config":                           {},
			"createAccessList":                 {Flags: txFlags, Args: txCallBlockPredictor{}},
			"estimateGas":                      {Flags: txFlags, Args: txCallBlockPredictor{}},
			"feeHistory":                       {Args: predictor{predictHex, predictBlockNum}},
			"gasPrice":                         {},
			"getBalance":                       {Args: predictor{predictHex, predictBlockNum}},
			"getBlockAccessList":               {Args: predictor{predictBlockNum}},
			"getBlockByHash":                   {Args: predictor{predictHex, predictBool}},
			"getBlockByNumber":                 {Args: predictor{predictBlockNum, predictBool}},
			"getBlockReceipts":                 {Args: predictor{predictBlockNum}},
			"getBlockTransactionCountByHash":   {Args: predictor{predictHex}},
			"getBlockTransactionCountByNumber": {Args: predictor{predictBlockNum}},
			"getCode":                          {Args: predictor{predictHex, predictBlockNum}},
			"getFilterChanges":                 {Args: predictor{predictHex}},
			"getFilterLogs":                    {Args: predictor{predictHex}},
			"getLogs":                          {Flags: getLogsFlags},
			"getProof":                         {Args: predictor{predictHex, predictHex, predictBlockNum}},
			"getStorageAt":                     {Args: predictor{predictHex, predictHex, predictBlockNum}},
			"getStorageValues":                 {Args: predictor{predictHex, predictBlockNum}},
			"getTransactionByBlockHashAndIndex": {
				Args: predictor{predictHex, predictHex},
			},
			"getTransactionByBlockNumberAndIndex": {
				Args: predictor{predictBlockNum, predictHex},
			},
			"getTransactionByHash":          {Args: predictor{predictHex}},
			"getTransactionCount":           {Args: predictor{predictHex, predictBlockNum}},
			"getTransactionReceipt":         {Args: predictor{predictHex}},
			"getUncleByBlockHashAndIndex":   {Args: predictor{predictHex, predictHex}},
			"getUncleByBlockNumberAndIndex": {Args: predictor{predictBlockNum, predictHex}},
			"getUncleCountByBlockHash":      {Args: predictor{predictHex}},
			"getUncleCountByBlockNumber":    {Args: predictor{predictBlockNum}},
			"getWork":                       {},
			"hashrate":                      {},
			"maxPriorityFeePerGas":          {},
			"mining":                        {},
			"newBlockFilter":                {},
			"newFilter":                     {Flags: newFilterFlags},
			"newPendingTransactionFilter":   {},
			"protocolVersion":               {},
			"sendRawTransaction":            {Args: predictor{predictHex}},
			"sendRawTransactionSync":        {Args: predictor{predictHex}},
			"sendTransaction":               {Flags: txFlags},
			"sign":                          {Args: predictor{predictHex, predictHex}},
			"signTransaction":               {Flags: txFlags},
			"simulateV1":                    {Args: predictor{predictHex, predictBlockNum}},
			"submitHashrate":                {Args: predictor{predictHex, predictHex}},
			"submitWork":                    {Args: predictor{predictHex, predictHex, predictHex}},
			"syncing":                       {},
			"uninstallFilter":               {Args: predictor{predictHex}},
		}},
		"net": {Sub: complete.Commands{
			"listening": {},
			"peerCount": {},
			"version":   {},
		}},
		"web3": {Sub: complete.Commands{
			"clientVersion": {},
			"sha3":          {Args: predictor{predictHex}},
		}},
		"debug": {Sub: complete.Commands{
			"getBadBlocks":          {},
			"getRawBlock":           {Args: predictor{predictBlockNum}},
			"getRawBlockAccessList": {Args: predictor{predictBlockNum}},
			"getRawHeader":          {Args: predictor{predictBlockNum}},
			"getRawReceipts":        {Args: predictor{predictBlockNum}},
			"getRawTransaction":     {Args: predictor{predictHex}},
			"traceBlockByHash":      {Args: predictor{predictHex}},
			"traceBlockByNumber":    {Args: predictor{predictBlockNum}},
			"traceCall":             {Flags: txFlags, Args: txCallBlockPredictor{}},
			"traceTransaction":      {Args: predictor{predictHex}},
		}},
		"txpool": {Sub: complete.Commands{
			"content":     {},
			"contentFrom": {Args: predictor{predictHex}},
			"inspect":     {},
			"status":      {},
		}},
	},
}

func main() {
	os.Exit(Main())
}

func Main() int {
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		_, _ = fmt.Fprint(out, `Usage:
  curleth [flags...] (eth|net|web3|debug|txpool) (method) [method-flags...] [args...] [url]
Environment:
  CURLETH - set to omit url arg
Flags:
`)
		flag.CommandLine.PrintDefaults()
	}
	if complete.New(filepath.Base(os.Args[0]), cmd).Run() {
		return 0 // autocompleted
	}

	envURL := os.Getenv(env)
	args := flag.CommandLine.Args()
	if len(args) < 2 {
		s := "curleth [flags...] (eth|net|web3|debug|txpool) (method) [method-flags...] [args...]"
		if envURL == "" {
			s += " [url]"
		}
		need := 2
		if envURL == "" {
			need++
		}
		_, _ = fmt.Fprintf(os.Stderr, "Too few arguments %d, need at least %d: %s\n", len(args), need, s)
		return 1
	}

	ns, m := args[0], args[1]
	url, params, help, err := parseMethodArgs(ns, m, args[2:], envURL)
	if help {
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	resp, err := cfg.Do(ctx, url, ns+"_"+m, params...)
	if err != nil {
		if exit := new(exec.ExitError); errors.As(err, &exit) {
			_, _ = fmt.Fprintln(os.Stderr, exit.String())
			return exit.ExitCode()
		}
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if cfg.Nop {
		return 0
	}
	if cfg.Pretty {
		var buf bytes.Buffer
		if err := json.Indent(&buf, resp, "", "  "); err == nil {
			fmt.Println(buf.String())
			return 0
		}
	}
	fmt.Println(string(resp))
	return 0
}

func typedParams(method string, params []string) []any {
	ts := make([]any, len(params))
	for i, p := range params {
		ts[i] = typedParam(method, i, p)
	}
	return ts
}

func typedParam(method string, idx int, p string) any {
	// EIP-7966 eth_sendRawTransactionSync takes an optional integer timeout in milliseconds.
	if method == "eth_sendRawTransactionSync" && idx == 1 && isDecimalDigits(p) {
		if n, err := strconv.ParseInt(p, 10, 64); err == nil {
			return n
		}
	}
	switch p {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	if (strings.HasPrefix(p, "{") || strings.HasPrefix(p, "[")) && json.Valid([]byte(p)) {
		return json.RawMessage(p)
	}
	if hex, ok := decimalToHex(p); ok {
		return hex
	}
	return p
}

func isDecimalDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func decimalToHex(s string) (string, bool) {
	if !isDecimalDigits(s) {
		return "", false
	}
	v, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return "", false
	}
	return "0x" + v.Text(16), true
}

func maybeDecimalToHex(s string) string {
	if hex, ok := decimalToHex(s); ok {
		return hex
	}
	return s
}
