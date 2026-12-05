package main

import (
	"strings"

	"github.com/posener/complete"
)

type predictor []arg

func (p predictor) Predict(args complete.Args) []string {
	l := len(args.Completed)
	if l >= len(p) {
		return nil
	}

	return p[l].predict(args.Last)
}

// txCallBlockPredictor predicts a trailing block parameter after tx flags
// (e.g. "curleth eth call -to 0x... <TAB>") or a raw JSON tx object
// (e.g. "curleth eth call '{"to":"0x..."}' <TAB>").
type txCallBlockPredictor struct{}

func (txCallBlockPredictor) Predict(args complete.Args) []string {
	var pos []string
	usedFlags := false
	for i := 0; i < len(args.Completed); i++ {
		tok := args.Completed[i]
		if strings.HasPrefix(tok, "-") {
			usedFlags = true
			if !strings.Contains(tok, "=") && i+1 < len(args.Completed) {
				i++ // skip flag value
			}
			continue
		}
		pos = append(pos, tok)
	}
	if usedFlags && len(pos) == 0 {
		return predictBlockNum.predict(args.Last)
	}
	if !usedFlags && len(pos) > 0 && looksLikeJSONObject(pos[0]) && looksLikeJSONObjectEnd(pos[len(pos)-1]) {
		return predictBlockNum.predict(args.Last)
	}
	return nil
}

func looksLikeJSONObject(s string) bool {
	s = strings.TrimLeft(s, `"'`)
	return strings.HasPrefix(s, "{")
}

func looksLikeJSONObjectEnd(s string) bool {
	s = strings.TrimRight(s, `"'`)
	return strings.HasSuffix(s, "}")
}

type arg []string

var (
	predictBool     = arg([]string{"true", "false"})
	predictBlockNum = arg([]string{"earliest", "finalized", "latest", "pending", "safe"})
	predictHex      = arg([]string{})
)

func (a arg) Predict(args complete.Args) []string {
	return a.predict(args.Last)
}

func (a arg) predict(s string) []string {
	if s == "" {
		return a
	}
	var p []string
	for _, o := range a {
		if strings.HasPrefix(o, s) {
			p = append(p, o)
		}
	}
	return p
}
