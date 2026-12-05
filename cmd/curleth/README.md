# curleth

CLI to simplify Ethereum JSONRPC over `curl`.

## Features

- Shell autocomplete (namespaces, methods, block tags, and subcommand flags)
- Hidden JSONRPC framing (decimal-to-hex conversion, raw JSON passthrough, and filter/tx flags)

## Install

`go install github.com/jmank88/curl/cmd/curleth@latest`

### Shell Autocomplete (optional)

Supports bash, zsh, and fish:

`curleth -install`

## How to use

`curleth [flags...] (eth|net|web3|debug|txpool) (method) [method-flags...] [args...] [url]`

### Environment

- `CURLETH`: can be used instead of passing `url` as the last argument.

### Flags
- `-H`: Extra HTTP header (repeatable, e.g. `-H 'Authorization: Bearer ...'`)
- `-id`: JSONRPC ID - random if `< 0` (default `-1`)
- `-install`: Install completion for `curleth` command
- `-n`: Print command without running
- `-p`: Pretty JSON formatting (both printed request and response output)
- `-uninstall`: Uninstall completion for `curleth` command
- `-v`: Verbose logs
- `-x`: Print command that is run
- `-y`: Don't prompt user for typing 'yes' when installing completion

### Method Flags & JSON Parameters

Filter methods (`eth getLogs`, `eth newFilter`) accept flags (`-from`, `-to`, `-address`, `-topic`, and `-blockHash` for `getLogs`), and transaction/call methods (`eth call`, `eth estimateGas`, `eth sendTransaction`, `eth signTransaction`, `eth createAccessList`, `debug traceCall`) accept transaction flags (`-from`, `-to`, `-gas`, `-gasPrice`, `-maxFeePerGas`, `-maxPriorityFeePerGas`, `-maxFeePerBlobGas`, `-value`, `-data`, `-input`, `-nonce`, `-type`, `-chainId`, `-accessList`, `-blobVersionedHashes`). Pass `-h` after a method (e.g. `curleth eth getLogs -h`) for full flag usage.

Arguments starting with `{` or `[` (valid JSON) or `null` are passed directly as JSON values rather than strings, enabling raw JSON objects, state overrides, and array parameters (such as `eth feeHistory` or `eth simulateV1`).

## Examples

```bash
$ export CURLETH=https://rpc.gochain.io

$ curleth -p eth getBlockByNumber latest false
{
  "difficulty": "0x12",
  "extraData": "0x46696e7320417474616368656400000000000000000000000000000000000000",
  "gasLimit": "0x822d320",
  "gasUsed": "0x0",
  "hash": "0x71dcde4b54dd0965b277b415a1960a5074fe886dc5339c9cc2a6f6d6dd3b0c88",
  ...
}

$ curleth -x -id 1 eth getBalance 0xEd7F2e81B0264177e0df8f275f97Fd74Fa51A896 latest
curl -H 'Content-Type: application/json' -sS -X POST --data-raw '{"jsonrpc":"2.0","id":1,"method":"eth_getBalance","params":["0xEd7F2e81B0264177e0df8f275f97Fd74Fa51A896","latest"]}' https://rpc.gochain.io
0x3da15d8c524996eb8eca

$ curleth eth getTransactionCount 0xEd7F2e81B0264177e0df8f275f97Fd74Fa51A896 latest
0xf

$ curleth eth getLogs -from 28349500 -to latest -address 0xEd7F2e81B0264177e0df8f275f97Fd74Fa51A896

$ curleth eth call -to 0xEd7F2e81B0264177e0df8f275f97Fd74Fa51A896 -data 0x06fdde03 safe

$ curleth eth feeHistory 10 latest '[25,50,75]'
```
