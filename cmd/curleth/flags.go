package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/posener/complete"
)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

type filterObj struct {
	FromBlock string `json:"fromBlock,omitempty"`
	ToBlock   string `json:"toBlock,omitempty"`
	BlockHash string `json:"blockHash,omitempty"`
	Address   any    `json:"address,omitempty"`
	Topics    []any  `json:"topics,omitempty"`
}

type txObj struct {
	Type                 string          `json:"type,omitempty"`
	ChainID              string          `json:"chainId,omitempty"`
	From                 string          `json:"from,omitempty"`
	To                   string          `json:"to,omitempty"`
	Gas                  string          `json:"gas,omitempty"`
	GasPrice             string          `json:"gasPrice,omitempty"`
	MaxPriorityFeePerGas string          `json:"maxPriorityFeePerGas,omitempty"`
	MaxFeePerGas         string          `json:"maxFeePerGas,omitempty"`
	MaxFeePerBlobGas     string          `json:"maxFeePerBlobGas,omitempty"`
	Value                string          `json:"value,omitempty"`
	Data                 string          `json:"data,omitempty"`
	Input                string          `json:"input,omitempty"`
	Nonce                string          `json:"nonce,omitempty"`
	AccessList           json.RawMessage `json:"accessList,omitempty"`
	BlobVersionedHashes  []string        `json:"blobVersionedHashes,omitempty"`
}

var (
	newFilterFlags = filterCompleteFlags(false)
	getLogsFlags   = filterCompleteFlags(true)
	txFlags        = txCompleteFlags()
)

func filterCompleteFlags(allowBlockHash bool) complete.Flags {
	flags := complete.Flags{
		"-from":    predictBlockNum,
		"-to":      predictBlockNum,
		"-address": complete.PredictAnything,
		"-topic":   complete.PredictAnything,
	}
	if allowBlockHash {
		flags["-blockHash"] = complete.PredictAnything
	}
	return flags
}

func txCompleteFlags() complete.Flags {
	return complete.Flags{
		"-type":                 complete.PredictAnything,
		"-chainId":              complete.PredictAnything,
		"-from":                 complete.PredictAnything,
		"-to":                   complete.PredictAnything,
		"-gas":                  complete.PredictAnything,
		"-gasPrice":             complete.PredictAnything,
		"-maxPriorityFeePerGas": complete.PredictAnything,
		"-maxFeePerGas":         complete.PredictAnything,
		"-maxFeePerBlobGas":     complete.PredictAnything,
		"-value":                complete.PredictAnything,
		"-data":                 complete.PredictAnything,
		"-input":                complete.PredictAnything,
		"-nonce":                complete.PredictAnything,
		"-accessList":           complete.PredictAnything,
		"-blobVersionedHashes":  complete.PredictAnything,
	}
}

func parseFilterFlags(name string, allowBlockHash bool, args []string) (filterObj, []string, bool, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	var (
		from, to, blockHash string
		addresses, topics   stringSliceFlag
	)
	fs.StringVar(&from, "from", "", "Start block number (decimal or hex) or tag (earliest, finalized, safe, latest, pending)")
	fs.StringVar(&to, "to", "", "End block number (decimal or hex) or tag (earliest, finalized, safe, latest, pending)")
	if allowBlockHash {
		fs.StringVar(&blockHash, "blockHash", "", "32-byte block hash (mutually exclusive with -from/-to)")
	}
	fs.Var(&addresses, "address", "Contract address (repeatable or comma-separated)")
	fs.Var(&topics, "topic", "Event topic (repeatable; use 'null' for wildcard or comma-separated/JSON array for OR)")

	if err := fs.Parse(args); err != nil {
		return filterObj{}, nil, false, err
	}
	if blockHash != "" && (from != "" || to != "") {
		return filterObj{}, nil, false, errors.New("-blockHash cannot be combined with -from or -to")
	}

	obj := filterObj{
		FromBlock: maybeDecimalToHex(from),
		ToBlock:   maybeDecimalToHex(to),
		BlockHash: blockHash,
	}

	var flatAddrs []string
	for _, a := range addresses {
		for _, part := range strings.Split(a, ",") {
			if part = strings.TrimSpace(part); part != "" {
				flatAddrs = append(flatAddrs, part)
			}
		}
	}
	if len(flatAddrs) == 1 {
		obj.Address = flatAddrs[0]
	} else if len(flatAddrs) > 1 {
		obj.Address = flatAddrs
	}

	for _, t := range topics {
		obj.Topics = append(obj.Topics, parseTopic(t))
	}

	return obj, fs.Args(), fs.NFlag() > 0, nil
}

func parseTopic(t string) any {
	t = strings.TrimSpace(t)
	if t == "" || t == "null" {
		return nil
	}
	if strings.HasPrefix(t, "[") && json.Valid([]byte(t)) {
		return json.RawMessage(t)
	}
	if strings.Contains(t, ",") {
		parts := strings.Split(t, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return t
}

func parseTxFlags(name string, args []string) (txObj, []string, bool, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	var (
		obj        txObj
		accessList string
		blobHashes stringSliceFlag
	)
	fs.StringVar(&obj.Type, "type", "", "Transaction type (decimal or hex)")
	fs.StringVar(&obj.ChainID, "chainId", "", "Chain ID (decimal or hex)")
	fs.StringVar(&obj.From, "from", "", "Sender address")
	fs.StringVar(&obj.To, "to", "", "Recipient address")
	fs.StringVar(&obj.Gas, "gas", "", "Gas limit (decimal or hex)")
	fs.StringVar(&obj.GasPrice, "gasPrice", "", "Legacy gas price in wei (decimal or hex)")
	fs.StringVar(&obj.MaxPriorityFeePerGas, "maxPriorityFeePerGas", "", "EIP-1559 max priority fee per gas in wei (decimal or hex)")
	fs.StringVar(&obj.MaxFeePerGas, "maxFeePerGas", "", "EIP-1559 max fee per gas in wei (decimal or hex)")
	fs.StringVar(&obj.MaxFeePerBlobGas, "maxFeePerBlobGas", "", "EIP-4844 max fee per blob gas in wei (decimal or hex)")
	fs.StringVar(&obj.Value, "value", "", "Value transferred in wei (decimal or hex)")
	fs.StringVar(&obj.Data, "data", "", "Hex-encoded call data")
	fs.StringVar(&obj.Input, "input", "", "Hex-encoded transaction input (Execution APIs alias for data)")
	fs.StringVar(&obj.Nonce, "nonce", "", "Account nonce (decimal or hex)")
	fs.StringVar(&accessList, "accessList", "", "EIP-2930 access list as a JSON array")
	fs.Var(&blobHashes, "blobVersionedHashes", "EIP-4844 blob versioned hash (repeatable or comma-separated)")

	if err := fs.Parse(args); err != nil {
		return txObj{}, nil, false, err
	}

	obj.Type = maybeDecimalToHex(obj.Type)
	obj.ChainID = maybeDecimalToHex(obj.ChainID)
	obj.Gas = maybeDecimalToHex(obj.Gas)
	obj.GasPrice = maybeDecimalToHex(obj.GasPrice)
	obj.MaxPriorityFeePerGas = maybeDecimalToHex(obj.MaxPriorityFeePerGas)
	obj.MaxFeePerGas = maybeDecimalToHex(obj.MaxFeePerGas)
	obj.MaxFeePerBlobGas = maybeDecimalToHex(obj.MaxFeePerBlobGas)
	obj.Value = maybeDecimalToHex(obj.Value)
	obj.Nonce = maybeDecimalToHex(obj.Nonce)

	if accessList != "" {
		trimmed := strings.TrimSpace(accessList)
		if !strings.HasPrefix(trimmed, "[") || !json.Valid([]byte(trimmed)) {
			return txObj{}, nil, false, errors.New("-accessList must be a valid JSON array")
		}
		obj.AccessList = json.RawMessage(trimmed)
	}

	for _, h := range blobHashes {
		for _, part := range strings.Split(h, ",") {
			if part = strings.TrimSpace(part); part != "" {
				obj.BlobVersionedHashes = append(obj.BlobVersionedHashes, part)
			}
		}
	}

	return obj, fs.Args(), fs.NFlag() > 0, nil
}

func parseMethodArgs(ns, m string, rest []string, envURL string) (url string, params []any, help bool, err error) {
	method := ns + "_" + m
	flagName := fmt.Sprintf("curleth %s %s", ns, m)

	var (
		obj      any
		hasObj   bool
		hasFlags bool
		posArgs  = rest
	)

	switch method {
	case "eth_getLogs":
		obj, posArgs, hasFlags, err = parseFilterFlags(flagName, true, rest)
		hasObj = true
	case "eth_newFilter":
		obj, posArgs, hasFlags, err = parseFilterFlags(flagName, false, rest)
		hasObj = true
	case "eth_call", "eth_estimateGas", "eth_sendTransaction", "eth_signTransaction", "eth_createAccessList", "debug_traceCall":
		obj, posArgs, hasFlags, err = parseTxFlags(flagName, rest)
		hasObj = true
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", nil, true, nil
		}
		return "", nil, false, err
	}

	url = envURL
	if url == "" {
		if len(posArgs) == 0 {
			return "", nil, false, fmt.Errorf("missing url argument (set %s or pass url as last argument)", env)
		}
		url = posArgs[len(posArgs)-1]
		posArgs = posArgs[:len(posArgs)-1]
	}

	if hasObj && (hasFlags || len(posArgs) == 0 || !strings.HasPrefix(posArgs[0], "{")) {
		params = append([]any{obj}, typedParams(method, posArgs)...)
	} else {
		params = typedParams(method, posArgs)
	}
	return url, params, false, nil
}
