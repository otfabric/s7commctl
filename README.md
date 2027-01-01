# s7commctl

[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Go Reference](https://pkg.go.dev/badge/github.com/otfabric/s7commctl.svg)](https://pkg.go.dev/github.com/otfabric/s7commctl)
[![License](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![CI](https://github.com/otfabric/s7commctl/actions/workflows/ci.yml/badge.svg)](https://github.com/otfabric/s7commctl/actions/workflows/ci.yml)
[![Codecov](https://codecov.io/gh/otfabric/s7commctl/graph/badge.svg)](https://codecov.io/gh/otfabric/s7commctl)
[![Release](https://img.shields.io/github/v/release/otfabric/s7commctl?label=release)](https://github.com/otfabric/s7commctl/releases)

A professional Siemens S7 communication CLI for ISO-on-TCP (port 102), implemented in pure Go.

## Install

```bash
curl -fsSL https://get.otfabric.io/s7commctl | sh
```

```powershell
irm https://get.otfabric.io/s7commctl.ps1 | iex
```

Linux (amd64, arm64, armv7), macOS (Intel, Apple silicon) and Windows (amd64, arm64). The installer verifies the release's SHA-256 checksum, installs per user without `sudo` (`~/.local/bin`, Windows `%LOCALAPPDATA%\OTFabric\bin`), and upgrades in place when run again. Pin a version with `OTF_VERSION=x.y.z`; for CI, containers and device images use `OTF_UNMANAGED_INSTALL=<dir>`; all options: [otfabric/install](https://github.com/otfabric/install#options). For offline machines, the archives and checksums are on [Releases](https://github.com/otfabric/s7commctl/releases).

The container image `ghcr.io/otfabric/s7commctl` for Linux on amd64 and arm64, from v0.18.0 on, is made for `serve` in tests: [docs/container.md](docs/container.md). What is tested where: [Notes and limitations](#notes-and-limitations).

### Shell completion

Enum flags (e.g. `--area`, `--format`, `--type`, `--confirm`, `--profile`) complete with their allowed values, `pcap-decode --file` with `.pcap` files.

```bash
# bash (needs the bash-completion package)
mkdir -p ~/.local/share/bash-completion/completions
s7commctl completion bash > ~/.local/share/bash-completion/completions/s7commctl

# zsh: a directory on your fpath, then restart the shell
mkdir -p ~/.zsh/completions && s7commctl completion zsh > ~/.zsh/completions/_s7commctl
# and once in ~/.zshrc:  fpath=(~/.zsh/completions $fpath); autoload -U compinit && compinit

# fish
mkdir -p ~/.config/fish/completions && s7commctl completion fish > ~/.config/fish/completions/s7commctl.fish
```

```powershell
# PowerShell: add this line to your profile ($PROFILE)
s7commctl completion powershell | Out-String | Invoke-Expression
```

## Table of contents

- [Install](#install)
  - [Shell completion](#shell-completion)
- [What it does](#what-it-does)
- [Requirements implementation status](#requirements-implementation-status)
- [Repository layout](#repository-layout)
- [Requirements](#requirements)
- [Build](#build)
- [Quality targets](#quality-targets)
- [Usage](#usage)
  - [Command tree](#command-tree)
  - [Exit codes](#exit-codes)
  - [Timeouts](#timeouts)
- [Common examples](#common-examples)
- [Configuration via environment variables](#configuration-via-environment-variables)
- [Safety model](#safety-model)
- [Testing](#testing)
- [CI](#ci)
- [Output schema conventions (JSON)](#output-schema-conventions-json)
- [Notes and limitations](#notes-and-limitations)
- [License](#license)

## What it does

s7commctl provides a practical operator and engineering toolset for:

- Discovery of reachable S7 devices on a subnet
- Device identification using SZL queries
- Memory reads and writes (with safety controls)
- Block listing, block metadata, and block upload
- Diagnostics (CPU state, protection level, diagnostic buffer)
- Fingerprinting of negotiated connection capabilities
- TIA Portal exports, offline: what a project has, what changed, and Go code from it
- A simulated controller from such an export, to test a client without a PLC

## Requirements implementation status

Current status:

- Implemented
	- Discovery workflow with TCP/102 probing, rack/slot probing, negotiated PDU/TSAP reporting
	- Identify command using SZL-backed device metadata (CPU/order/module/firmware where exposed)
	- Read for DB, I, Q, M, T, C and extended areas (DATA_RECORD, S7200AO, IEC_COUNTER_200, IEC_TIMER_200); on T and C, `--offset` is the timer or counter number and `--size` counts elements of two bytes
	- Typed reads and writes of 28 data types; a STRING or WSTRING within its declared maximum, a BOOL as one bit (`--bit` required)
	- Write safety model: explicit `--dangerous`, a confirmation prompt that names the target and the value, optional `--force`
	- Block management: list, DB listing, block info, block upload (OB/DB/FB/FC/SFB/SFC support path)
	- Diagnostics: CPU state, protection level, diagnostic buffer
	- Fingerprinting: CPU generation heuristic, PDU, AMQ calling/called, TSAP/rack/slot detection
	- TSAP strategy: manual TSAP, auto rack/slot, brute rack/slot probing
	- Safety controls: public exposure warning, rate limit option, configurable timeout
	- Output modes: human/table, JSON, quiet, hex dump
	- Advanced commands: sniff, pcap-decode, replay scaffold, periodic record
	- TIA Portal exports, offline: `project` (inspect, validate, diff) and `generate` (Go code; experimental)
	- `compare marker`: whether the layout markers in a controller are those of the project, after a download (read only)
	- A simulated controller from TIA Portal exports: `serve` (experimental). It is no PLC and runs no PLC program
- Partial
	- Discovery CPU type extraction is not guaranteed on every target/model


Protocol stack:

- TCP (port 102)
- TPKT (RFC1006)
- COTP (ISO 8073)
- S7comm

For an introduction to S7comm concepts and how the CLI maps onto them, see **[PROTOCOL.md](PROTOCOL.md)**. For read-only command examples against a single host, see **[EXAMPLES.md](EXAMPLES.md)**.

## Repository layout

- cmd/s7commctl: Cobra CLI commands
- internal/app/config: CLI flag/env configuration
- internal/app/validate: input validation and typed parsing
- internal/app/output: renderers for json/table/text/hex output
- internal/app/plcproject: opens and compares the exports of a TIA Portal project
- e2e: tests with the built binary
- interop: clients of others against `serve` in the container image
- packaging: the container image and its test
- main.go: CLI entrypoint
- go.mod: tool module with dependency on `otfabric/go-s7comm`

Library code is consumed from the separate `otfabric/go-s7comm` module.

## Requirements

- Go 1.26+
- Network connectivity to S7 targets on TCP/102

The library dependency `github.com/otfabric/go-s7comm` is a regular versioned module requirement in `go.mod`, which names the version; no local `replace` or sibling checkout is needed.

## Build

```bash
make build
```

Binary output:

- bin/s7commctl

## Quality targets

The project includes a full quality gate target:

```bash
make quality
```

This runs:

- formatting (`fmt`), then staticcheck and golangci-lint
- vet
- tests
- coverage

Quality targets execute for this module (`.`).

Other useful targets:

```bash
make fmt
make test
make vet
make lint
make build
```

## Usage

```bash
s7commctl --help
```

Every command and flag is listed in [docs/commands.md](docs/commands.md).

### Command tree

```text
s7commctl
├── discover
├── identify
├── read
├── write
├── blocks
├── list
│   ├── blocks
│   ├── db
│   └── areas
├── block
│   ├── info
│   └── upload
├── diagnostic
├── fingerprint
├── probe
│   └── rackslot
├── scan
│   └── read-ranges
├── compare
│   ├── marker
│   └── read
├── profile
├── project
│   ├── inspect
│   ├── validate
│   └── diff
├── generate
│   ├── go
│   └── marker
├── serve
├── record
├── sniff
├── pcap-decode
├── replay
├── completion
└── version
```

### Exit codes

Exit codes follow the organisation table and are listed, with the mapping from older versions, in [docs/exitcodes.md](docs/exitcodes.md): 0 success, 1 a completed operation that reports a non-success, 2 usage, 3 invalid input, 4 connection, 5 timeout, 6 protocol, 9 permission, 10 internal, 130 interrupted.

Note: Cobra is configured so that usage/help is not printed on runtime failures (only on validation errors).

### Timeouts

On the commands that connect to one PLC (`identify`, `read`, `write`, `blocks`, `list blocks`, `list db`, `block info`, `block upload`, `diagnostic`, `fingerprint`, `scan read-ranges`, `record`), `--timeout` (milliseconds, default 5000, `S7COMMCTL_TIMEOUT`) bounds connecting (TCP, COTP and S7 setup). Each request after it, sending one request and receiving its answer, has a bound of its own, which `--request-timeout` (milliseconds, `S7COMMCTL_REQUEST_TIMEOUT`, since v0.12.0) sets. A command of several requests (identify, a read or write larger than the PDU, a block list or upload of several packets) bounds each of them; the pauses of `--rate-limit-ms` are not requests.

| `--request-timeout` | Each request is bounded by |
|---|---|
| not set (the default) | `--timeout`, as in v0.11.0; nothing when `--timeout` is 0 or negative |
| `0` | nothing: the command waits for the answer until the connection fails or it is interrupted; with `--source-addr` or `--proxy`, `--timeout` (0: 5 s) plus 100 ms (since v0.14.0) |
| above 0 | that value, whatever `--timeout` is |
| negative | nothing is sent: a usage error (exit 2) before connecting |

- A request without an answer in time ends the command with exit 5 (timeout) and an error that ends in `context deadline exceeded`, as a timeout while connecting does, whichever of the two flags set the bound. A read reports status `timeout` (exit 0, or 1 with `--strict-read`), and `record` counts the sample as failed.
- The connection ends with that request. A `write` whose answer comes too late may have been carried out by the PLC.
- `--timeout 0`, or a negative value, keeps 5 s for connecting. `--timeout 0` alone also sets no bound per request, as before v0.11.0; `--timeout 2000 --request-timeout 0` bounds connecting by 2 s and sets no bound per request. With `--source-addr` or `--proxy`, go-s7comm (v0.26.0) bounds a request without a bound of its own by the bound of connecting plus 100 ms: there, `--timeout 0` alone ends a request after 5.1 s, and `--timeout 2000 --request-timeout 0` after 2.1 s, with exit 5 and an error that ends in `did not return within 100ms of its bound: the connection is abandoned`.
- `scan read-ranges` bounds each probe read by `--timeout` in any case (0: 5 s), as before v0.12.0: a smaller `--request-timeout` ends a probe read earlier, a larger one or `0` does not lengthen it.

`profile` applies `--timeout` to each probe and to connecting, and `--request-timeout` to each request of identify and the block list, with the same rules. It bounds the whole run by twice `--timeout` (0: 10 s), and that bound applies to the requests too: a `--request-timeout` above it does not lengthen the run. `discover`, `probe rackslot` and `compare read` have a `--timeout` of their own, per host, attempt or candidate, and no `--request-timeout` ([docs/commands.md](docs/commands.md)).

## Common examples

### 1. Discover devices

```bash
s7commctl discover --cidr 192.168.1.0/24 --format json
```

Advanced rack/slot probing:

```bash
s7commctl discover --cidr 192.168.1.0/24 --rack-min 0 --rack-max 3 --slot-min 0 --slot-max 5
```

`--profile` sets the range: `quick` (rack 0, slot 1-2), `standard` (rack 0-1, slot 0-3, the default) or `full` (rack 0-3, slot 0-5). A bound set with `--rack-min`, `--rack-max`, `--slot-min`, `--slot-max` or their environment variables overrides the profile for that bound only. An empty range, or a rack or slot S7 cannot address, is a usage error.

For script-friendly output (one IP per line), use `--quiet` or `--format quiet`; both are supported intentionally.

When the range holds publicly routable addresses, `discover` prints a warning on stderr (also with `--quiet`) and scans anyway; `--no-exposure-warning` (or `S7COMMCTL_NO_EXPOSURE_WARNING`) suppresses it in authorized environments. The rule is the one of the other commands' target warning: RFC 1918 private, loopback, link-local and IPv6 unique-local addresses are not public.

### 2. Determine valid rack/slot values

Probe a target for accepted rack/slot combinations (setup accepted = valid):

```bash
s7commctl probe rackslot --ip 192.168.1.10 --format table
```

Strictly confirm combinations using a benign follow-up query (only `valid-query` counts as valid):

```bash
s7commctl probe rackslot --ip 192.168.1.10 --strict
```

Use a specific confirmation strategy:

```bash
s7commctl probe rackslot --ip 192.168.1.10 --confirm szl
s7commctl probe rackslot --ip 192.168.1.10 --confirm cpu-state
s7commctl probe rackslot --ip 192.168.1.10 --confirm any
```

Retry inconclusive candidates:

```bash
s7commctl probe rackslot --ip 192.168.1.10 --strict --retries 3 --retry-delay-ms 200
```

Stop on first confirmed valid (strict mode):

```bash
s7commctl probe rackslot --ip 192.168.1.10 --strict --first-confirmed
```

Custom rack/slot range and JSON output:

```bash
s7commctl probe rackslot --ip 192.168.1.10 --rack-min 0 --rack-max 3 --slot-min 0 --slot-max 7 --format json
```

Use `--summary-only` to print only counts, one recommended connection tuple, and interpretation (no table and no full list of combinations). With many candidates, default table output collapses to summary + examples + one-line total (use `--show-all` for the full list). Interpretation uses “Suggested default tuple” when rack/slot is not discriminated. In strict mode, status is shown as **setup-ok** (setup accepted, no query) or **query-confirmed** (setup + follow-up OK). Use `--repeat N` and `--interval-ms` to run the probe N times and see variance (e.g. “Setup accepted: 255–256 across 3 runs” and “Results varied across runs; endpoint may be rate-sensitive or unstable”). Use `--no-exposure-warning` (or env `S7COMMCTL_NO_EXPOSURE_WARNING`) to suppress the public routable IP warning. Probe JSON uses the same target/request/result envelope as other commands, with snake_case keys in result (`setup_accepted`, `confirmed_by_query`, `candidates`, `valid`, etc.).

- **valid-connect**: setup communication succeeded; follow-up query not attempted or failed.
- **valid-query**: setup succeeded and a benign follow-up query (SZL, CPU state, etc.) also succeeded.

Exit code: 0 if at least one valid rack/slot found; 1 if none; &gt;1 for usage or runtime errors.

### 3. Scan readable ranges

Discover which address ranges in an area return readable data (read-only):

```bash
s7commctl scan read-ranges --ip 192.168.1.10 --area I --start 0 --end 256 --probe-size 8
s7commctl scan read-ranges --ip 192.168.1.10 --area DB --db 1 --start 0 --end 1024 --probe-size 32 --format json
```

Output: consolidated readable/empty/failed/inconclusive spans and optional per-probe table.

### 4. Compare read across rack/slot candidates

Run the same read on multiple rack/slot pairs and see if results are identical (rack/slot-insensitive):

```bash
s7commctl compare read --ip 192.168.1.10 --area DB --db 1 --offset 0 --size 32 --candidates 0/0,0/1,0/2
```

Whether a download brought the new layout markers, for programs with generated code that writes (see [Go code from a TIA Portal project](#18-go-code-from-a-tia-portal-project)):

```bash
s7commctl compare marker ./export --manifest plant.json --ip 192.168.1.10
```

In `compare read`, `--timeout` bounds each candidate's connect and, separately, its read, so a PLC that goes silent after setup times out instead of blocking.

Table output includes a **SameAsBaseline** column (baseline/yes/no). Use `--repeat` and `--interval-ms` for multiple runs when data may change (e.g. Q area).

### 5. Profile (capabilities summary)

Find a valid rack and slot, then read identity, CPU state, protection level, blocks and diagnostic buffer in one run. It only reads. A part that the PLC refuses is listed with the reason, and the others are read:

```bash
s7commctl profile --ip 192.168.1.10
s7commctl profile --ip 192.168.1.10 --format json
```

### 6. Identify a PLC

```bash
s7commctl identify --ip 192.168.1.10 --rack 0 --slot 1 --format json
```

Instead of `--rack`/`--slot`, device commands can auto-detect rack/slot with `--auto-rack-slot` (add `--brute-rack-slot` to try rack 0-3 and slot 0-5), or use explicit TSAPs with `--local-tsap` and `--remote-tsap` (decimal or `0x` hex; both must be set together). Precedence: explicit TSAP, then auto rack/slot, then manual rack/slot.

```bash
s7commctl identify --ip 192.168.1.10 --auto-rack-slot
s7commctl identify --ip 192.168.1.10 --local-tsap 0x0100 --remote-tsap 0x0102
```

### 7. Read memory

Read 16 bytes from DB1 offset 0:

```bash
s7commctl read --ip 192.168.1.10 --area DB --db 1 --offset 0 --size 16 --format hex
```

Output includes result status (success, short-read, empty-read, rejected, etc.), requested/returned length, and warnings. Use `--strict-read` to fail the command when the result is not success.

Read markers and decode as INT values (with `--format json`, the result includes a `decoded` array of typed values):

```bash
s7commctl read --ip 192.168.1.10 --area M --offset 100 --size 8 --type int
```

`--type` of `read`, `write` and `record` takes these types (since v0.15.0; before, `raw`, `bool`, `int`, `dint`, `real` and `string`, and for `read` also `byte`, `word` and `dword`). What `read` shows for a value, `write` takes:

| Type | Bytes | A value looks like |
|---|---|---|
| `byte`, `word`, `dword`, `lword` | 1, 2, 4, 8 | `258` or `0x0102` |
| `sint`, `int`, `dint`, `lint`; `usint`, `uint`, `udint`, `ulint` | 1, 2, 4, 8 | `-2` |
| `real`, `lreal` | 4, 8 | `1.5`, also `NaN` and `+Inf` |
| `char`, `wchar` | 1, 2 | `A`; as `char` one ASCII character |
| `s5time`, `time`, `ltime` | 2, 4, 8 | `1h2m3.5s`, `250ms` |
| `date` | 2 | `2026-12-30` |
| `tod`, `ltod` (time of day) | 4, 8 | `12:34:56.789` |
| `dt` (DATE_AND_TIME), `dtl`, `ldt` | 8, 12, 8 | `2026-12-30T12:34:56.789`, without a time zone, as in the PLC |
| `string`, `wstring` | declared length + 2, 2 × declared length + 4 | `text` |
| `bool` | one bit each | `true` |

`--size` counts bytes, and `read` shows every whole value in them. Bytes that are no value of the type, such as a `date` in month 13, are shown as invalid (`null` in JSON). `write` refuses a value that the type cannot hold exactly; `real` and `lreal` take the nearest number.

### 8. Write memory safely

Write requires explicit dangerous mode. Without force, a confirmation prompt on stderr names what is written and where: the length, type and value, the address (`DB1.DBB0`), area, DB, offset (and bit), the IP and port, and the rack and slot or TSAPs. Values can come from `S7COMMCTL_*` variables, so read it before you type `yes`.

```bash
s7commctl write --ip 192.168.1.10 --area DB --db 1 --offset 0 --type int --value 123 --dangerous
```

- `--type bool --bit N` (N 0-7) writes one bit, the bit address offset·8+N: `--area Q --offset 0 --bit 3` sets `Q0.3` and leaves the other seven bits of `QB0` unchanged. The success line names the bit (`DB1.DBX4.3`, `Q0.3`).
- `--type bool` without `--bit` is a usage error (exit 2) before the prompt and before connecting. To write a whole byte, use `--type byte`, or `--type raw` with one octet (`--value 01`).
- `--type string` first reads byte 0 of the STRING at `--offset`, the maximum length the PLC program declares, then writes the current length (byte 1) and the characters from `--offset`+1 and leaves byte 0 unchanged. A value longer than that maximum is refused with exit 2 and nothing is written; a value longer than 254 octets (an S7 STRING's limit) is refused with exit 2 before the prompt and before connecting. When byte 0 cannot be read, the write stops with that error and its exit code (4 when the connection is lost, 6 when the PLC refuses the read) and nothing is written.
- `--type wstring` does the same with a WSTRING, whose two lengths are words and count characters (at most 16382).
- Byte writes are labelled as bytes in the success line: `DB1.DBB0`, `MB100`, `QB4`.

Non-interactive (automation):

```bash
s7commctl write --ip 192.168.1.10 --area DB --db 1 --offset 0 --type int --value 123 --dangerous --force
```

### 9. List blocks

```bash
s7commctl list blocks --ip 192.168.1.10 --format table
s7commctl list db --ip 192.168.1.10 --format json
```

The top-level `blocks` command is an alias for `list blocks` (same behavior).

With `--format json`, list blocks and diagnostic print a structured error envelope (`target`, `request`, `error` with `code` and `message`) to stdout on failure. Diagnostic adds `known` when it could read the CPU state or the protection level and not the buffer.

### 10. Block metadata and upload

```bash
s7commctl block info --ip 192.168.1.10 --type DB --number 1 --format json
s7commctl block upload --ip 192.168.1.10 --type DB --number 1 --format json
```

### 11. Diagnostics

```bash
s7commctl diagnostic --ip 192.168.1.10 --format table
```

Includes:

- CPU state
- protection level
- diagnostic buffer

A PLC can refuse one of them and answer the others. What is known is printed, and what is not has its reason. Without the diagnostic buffer the command fails, and prints the other two before the error.

### 12. Fingerprint

```bash
s7commctl fingerprint --ip 192.168.1.10 --format json
```

`Write likely` (`write_likely_allowed` in JSON) is concluded from the protection level of the CPU, and is no when the CPU refuses a read as not allowed. It does not consider PUT/GET permission, optimized access or write-protected data blocks, and no write is tried ([docs/commands.md](docs/commands.md#s7commctl-fingerprint)).

### 13. Record periodic reads

Record DB snapshots every second to JSONL:

```bash
s7commctl record --ip 192.168.1.10 --area DB --db 1 --offset 0 --size 8 --every-ms 1000 --count 60 --output samples.jsonl
```

Hex-line output mode:

```bash
s7commctl record --ip 192.168.1.10 --area M --offset 100 --size 4 --format hex --output samples.hex
```

A sample fails when its status is not `success`; its line is written like any other. The summary reads `Recorded N samples (M failed) to <file>`, and the command exits 1 when a sample failed. Nothing reconnects: after `--max-failures` consecutive samples that failed with `transport-error` or `timeout` (default 5; `0` never stops), `record` stops, prints the summary, says on stderr that the connection was lost and exits 4 (transport) or 5 (timeout), the code of the last sample. An interrupt (Ctrl-C) ends it with 0 and no summary.

### 14. Passive sniff decode

Listen for raw TPKT streams on the `--listen` address and decode frames (single-client mode: the first client that connects, one connection). The default `127.0.0.1:15102` accepts local clients only; `--listen :15102` listens on every interface, without authentication, for a feed from another host. See [SECURITY.md](SECURITY.md#listeners).

```bash
s7commctl sniff --format jsonl
```

### 15. Offline pcap decode

Best-effort decode of S7-over-TCP frames from a pcap capture (no full TCP stream reassembly: no sequence numbers, retransmissions or reordering). Packets are decoded as they are read, one at a time, so memory follows the largest packet rather than the file. Each packet's TCP payload ends where its IPv4 total length says (Ethernet padding and trailers are not stream data); IP fragments are skipped. Frames decoded before a damaged packet are printed before the error:

```bash
s7commctl pcap-decode --file capture.pcap --port 102 --format text
```

### 16. Replay server scaffold

Run a deterministic replay endpoint with scripted response frames (hex TPKT, one per line). Single-client mode: the first client that connects, one TCP connection; one response per scripted line until the connection closes. The default `127.0.0.1:1102` accepts local clients only; `--listen :1102` listens on every interface, without authentication, for a client on another host. An interrupt during `--delay-ms` ends the command at once with exit 130.

```bash
s7commctl replay --script replay.hex --format jsonl
```

### 17. Read a TIA Portal project, offline

Which value lies at which offset is in the engineering project. `project` reads the files that TIA Portal exports ("Generate source from blocks", or the XML of TIA Portal Openness) and needs no PLC and no Siemens software:

```bash
s7commctl project inspect ./export
s7commctl project inspect ./export --block Motor
s7commctl project validate ./export --manifest motor.json
s7commctl project diff ./export-old ./export-new
```

- `inspect --block` lists each value with its offset, type and start value: what `read --db`, `--offset` and `--type` need.
- Offsets exist only for blocks with **standard** access. With optimized access, the default of the S7-1200 and S7-1500, classic S7 cannot read a block, and it is shown without offsets.
- What is inside a type of the controller, such as `IEC_TIMER`, is not documented by Siemens and is not shown. The values around it have their offsets. go-s7comm has [the list of types](https://github.com/otfabric/go-s7comm/blob/main/docs/DATA-TYPES.md).
- The offsets are computed from the declaration. A manifest with the offsets that TIA Portal shows verifies them, and gives block numbers that source files lack. For an S7-300 or S7-400 it also says the CPU family, without which there are no offsets: `{"format": "s7-manifest/1", "source": "…", "family": "S7-300", "blocks": {}}`.
- `diff` ends with exit 1 when anything differs, moved offsets included.
- None of this says that a PLC runs this project.

### 18. Go code from a TIA Portal project

`generate go` writes a Go file from the same exports: a structure for each data block and type, and a typed name for each value with a known place. A name or type that the project does not have then does not compile. It works offline.

```bash
s7commctl generate go ./export --manifest plant.json --output plc/plc.go
```

The code is for programs that use [go-s7comm](https://github.com/otfabric/go-s7comm) v0.29.0 or later:

```go
speed, err := plc.MotorSpeed.Read(ctx, c) // c is a *client.Client, speed a float32
```

- Check the export with `project validate` first. Only blocks with standard access and a number can be read; any other one is a line on stderr and a comment in the code, with the reason, and the exit code is still 0. Instance data blocks, functions and other parts of the export that are no global data block are only counted on stderr; `project validate` lists them. A manifest gives the numbers that source files lack.
- The same files and flags give the same code, and a file with that content is not written again. A file that `generate go` wrote is replaced; any other one needs `--overwrite`, and a directory, a link or a device never is. So it can stand in a `//go:generate` line.
- `--name Motor` takes only that block or tag and the types it needs. `--rename Motor.bOn=Running` gives a Go name where two names of the PLC become the same.
- The generated code is experimental: it may look different after a minor release.

**Code that writes** is experimental too, was tried with simulators only, and is not for production. It is no safety function and replaces no interlock in the PLC. `generate go` writes to no PLC; it decides what a program could write:

1. The data block is in an export in XML, belongs to no safety program, has standard access, and ends with the member `LayoutMarker : Array[0..4] of DWord`. A manifest has its number and its offsets.
2. `s7commctl generate marker ./export --manifest plant.json --block Drive` shows the five start values of that member. Enter them in TIA Portal and export the block again. Do so after each change of the block or of who may write to it. **Then somebody has to check that they are in the controller,** because a download can keep the old ones:
   - Before the download, stop every older program that can write. A new marker in the project does not stop it, only one in the controller does.
   - After the download, compare the marker in the controller with the one of the project: `s7commctl compare marker ./export --manifest plant.json --ip 192.168.0.1`. It only reads. The first line says which controller it asked. In a script, name each data block that programs write with `--block`. Start programs that can write only when it ends with exit code 0. [EXAMPLES.md](EXAMPLES.md#after-a-download-is-the-new-marker-in-the-controller) says what to do when it does not. It does not replace the check of step 4.
3. `s7commctl generate go ./export --manifest plant.json --writable Drive.Setpoint --output plc/plc.go` names each value to write, one by one. A value that the project forbids is an error, and there is no code. No flag gets around that.
4. The program permits each write in a function of its own, and the code compares the length and the marker of the block with those in the PLC before it. What that shows and what it cannot is in go-s7comm's [API.md](https://github.com/otfabric/go-s7comm/blob/main/API.md#writes-from-generated-code).

### 19. A simulated controller, to test a client without a PLC

`serve` makes a simulated controller from the same exports. It has their data blocks with standard access, start values and tag areas, and clients of classic S7comm can connect to it. Three are tested in CI: go-s7comm, which `s7commctl read` and generated code use; and python-snap7 and Snap7, which others wrote. Those two read changing values that belong together, write one, get a write refused, and go on after an ended connection. python-snap7 has nothing of the library Snap7 in it, but its API follows it, so the two are not fully independent of each other.

**It is a simulator and no PLC.** It runs no PLC program, has no timing of a CPU, and is not PLCSIM. A client that works with it fits the export. That is no evidence that it works with a real controller.

An example with a tank, in a file `Tank.db`:

```
DATA_BLOCK "Tank"
{ S7_Optimized_Access := 'FALSE' }
VAR
  Level : Real := 20.0;
END_VAR
VAR RETAIN
  Batches : Int := 0;
END_VAR
END_DATA_BLOCK
```

A source file has no number for the data block and no CPU family, so a manifest `tank.json` gives them:

```json
{"format": "s7-manifest/1", "source": "TIA Portal", "family": "S7-1500", "blocks": {"Tank": {"number": 1}}}
```

`scenario.json` says what the values do over time, and what goes wrong. Here the level rises from 20 to 80 in a minute, and begins again; writes to `Batches` are refused from 20 to 30 seconds after the start:

```json
{
  "version": 1,
  "signals": [
    {"symbol": "Tank.Level", "form": "ramp", "from": 20, "to": 80, "over": "60s", "repeat": true}
  ],
  "faults": [
    {"name": "not now", "kind": "refuse", "code": "0x03", "symbols": ["Tank.Batches"], "operations": ["write"], "from": "20s", "until": "30s"}
  ]
}
```

```bash
s7commctl serve --project Tank.db --manifest tank.json --scenario scenario.json
```

In another terminal:

```bash
s7commctl read --ip 127.0.0.1 --port 1102 --area DB --db 1 --offset 0 --size 4 --type real
```

- **What is not there** is a line on stderr with the reason: a data block with optimized access or without a number, and a tag without a usable address. The first line of the output says how many of the data blocks are there. When nothing is left, `serve` does not start.
- **A start value that is not understood stops it,** with a list of all of them (exit 3). `--zero-unknown` goes on with zeros and prints which.
- **Values** change when a client writes them and as the scenario says. Without one, nothing changes by itself. Its time zero is after the port is open and before the first line of the output is written, so a client that connects when it has read that line has missed only what the scenario did before its first request ([what a test can rely on](docs/commands.md#the-time-zero-of-a-scenario)). The forms of a signal and the kinds of faults are in go-s7comm's guide [Test without a PLC](https://github.com/otfabric/go-s7comm/blob/main/docs/guides/test-without-a-plc.md).
- **The output** has connections, what was refused, and what the scenario did. A write that was done is not in it.
- **Who may connect.** It listens on `127.0.0.1:1102`. On another address it starts only with `--allow-client` for each client, or with `--insecure-allow-any-client`. Classic S7comm has no authentication, and an IP address is only what the network says: this keeps out mistakes and no attacker.
- **Writes need no `--dangerous` here.** That flag protects a controller, and `serve` connects to none: a write of a client changes the memory of this command. A data block that is write-protected as a whole, such as `READ_ONLY`, refuses it; what the project says of single members holds only for generated code. A write that works here is no evidence that a real controller accepts it, or that it is safe.
- **Generated code that writes** compares the length of the data block first. Only S7-300 CPUs are recorded telling it, so only the simulated S7-300 does. With the other families such a write is refused, and nothing is sent.
- **In a CI job** take the address from the first line of the `serve` that the job started: EXAMPLES.md has [a script](EXAMPLES.md#serve-a-simulated-controller-from-tia-portal-exports). `s7commctl serve --check` only waits until something accepts a TCP connection, for example as a health check, and does not know who that is.
- **In a container,** there is [an image](docs/container.md) with a health check, and the address that it sees of a client is often one of Docker.
- **The end.** Ctrl-C or SIGTERM ends `serve` with exit 0, and on Windows Ctrl-C or Ctrl-Break. There `taskkill` needs `/F` for a process without a window, and that ends it at once ([docs/commands.md](docs/commands.md#the-end-of-serve-on-windows)). When something hangs, such as a stdout that nobody reads, it ends within 9 seconds all the same, and then with exit 10.
- It has no passwords, no protection levels, no TLS and no S7commPlus.

`serve` is experimental: its output and the format of a scenario can change in a minor release.

## Reaching the PLC: proxy and source address

Every command that connects to a PLC (`identify`, `read`, `write`, `list`, `block`, `blocks`, `diagnostic`, `fingerprint`, `scan`, `record`, `probe rackslot`, `compare read`, `compare marker`, `profile` and `discover`) accepts two flags for how the TCP connection is opened:

- `--proxy socks5://host:port` connects through a SOCKS5 proxy (RFC 1928, no authentication), for example an SSH jump host into the plant network (`ssh -D 1080 jumphost`). `socks5h://` sends host names to the proxy to resolve. Proxy credentials are not supported: a value with them is refused, and is not printed.
- `--source-addr <ip>` connects from that local address, on a host with several networks (an OT and an office interface, say).

With both, the connection to the proxy is made from the source address.

```bash
ssh -N -D 1080 engineer@jumphost &
s7commctl identify --ip 10.20.0.15 --proxy socks5://127.0.0.1:1080
s7commctl discover --cidr 10.20.0.0/24 --proxy socks5://127.0.0.1:1080
s7commctl read --ip 192.168.0.10 --source-addr 192.168.0.2 --area DB --db 1 --size 4
```

An invalid value is a usage error (exit 2). A proxy that refuses the connection is a connection failure; the error names the proxy and its reply, for example `socks5: connection not allowed by ruleset`.

## Configuration via environment variables

Most command flags support `S7COMMCTL_*` environment variables, for example:

- S7COMMCTL_IP
- S7COMMCTL_PORT
- S7COMMCTL_RACK
- S7COMMCTL_SLOT
- S7COMMCTL_TIMEOUT
- S7COMMCTL_REQUEST_TIMEOUT (`--request-timeout`)
- S7COMMCTL_AUTO_RACK_SLOT (`--auto-rack-slot`)
- S7COMMCTL_BRUTE_RACK_SLOT (`--brute-rack-slot`)
- S7COMMCTL_LOCAL_TSAP (`--local-tsap`)
- S7COMMCTL_REMOTE_TSAP (`--remote-tsap`)
- S7COMMCTL_PROXY (`--proxy`)
- S7COMMCTL_SOURCE_ADDR (`--source-addr`)
- S7COMMCTL_SERVE_LISTEN (`--listen` of `serve`)

Example:

```bash
export S7COMMCTL_IP=192.168.1.10
export S7COMMCTL_RACK=0
export S7COMMCTL_SLOT=1
s7commctl identify
```

## Safety model

- Read operations are default-safe
- Write operations require `--dangerous`. `serve` has no such flag: it connects to no PLC, and what its clients write is the memory of that command
- Interactive confirmation is required unless `--force` is set; the prompt names the target, the address and the value
- `--type bool` writes one bit and requires `--bit`; `--type string` reads the STRING's declared maximum first and refuses a longer value, and so does `--type wstring`
- Text the PLC supplies (CPU type, order number, module name, firmware) is printed with non-printable characters escaped as `\xNN` in text, table and `--quiet` output, so the output shows them rather than passing them on; JSON escapes them as JSON does
- `fingerprint` and `diagnostic` report a protection level they could not read as unknown (`null` in JSON, with `protection_error`), never as "No Protection". "No Protection" is the level of the CPU, and does not say that a write is allowed
- `sniff`, `replay` and `serve` listen on 127.0.0.1 unless `--listen` names another address; `serve` then also needs to know who may connect
- Limits and the listeners: [SECURITY.md](SECURITY.md)

Always validate addressing and scope in a non-production or controlled maintenance window before performing writes.

## Testing

Run all tests:

```bash
go test ./...
```

Current tests focus on:

- command wiring/smoke coverage
- config/env flag loading
- input parsing and validation
- output formatting
- write safety confirmation helpers
- pcap/replay/frame parsing helpers

Note: low-level protocol codec coverage is primarily maintained in the `otfabric/go-s7comm` library module.

## CI

Every pull request runs `.github/workflows/pr.yml`, which calls:

- `ci.yml`, unless the change is documentation only: the organisation's shared `go-ci.yml` (lint, static analysis, tests with the race detector on Go 1.26 and 1.27, a total coverage gate, fuzzing, govulncheck) a per-package coverage floor (`make coverage-pkg-check`) and the end-to-end tests (`make e2e`); the unit and end-to-end tests on Windows, with `s7commctl.exe`; and the container image on amd64 and arm64: what it promises (`make image-test`), python-snap7 and Snap7 as clients of `serve` in it (`make interop`), and a scan for vulnerabilities. It publishes nothing
- `docs.yml`: docsync (the documents against the code) and the engineering policy check

and gates them in one required check. `docs.yml` also runs on every push to `main`. `make check` runs the same checks locally. The image and its clients need Docker and are not in `make check`. Releases are built by `release.yml` (the shared `go-binary-release.yml`), which then builds the container image from the binaries of the release, tests and scans it on both platforms, attests it, and gives it its tag last.

## Output schema conventions (JSON)

Commands that operate on a single target use a consistent envelope when `--format json` is set:

- **target**: `ip`, `port` (connection endpoint only).
- **request**: includes `connection_mode` (`rack_slot` | `auto_rack_slot` | `explicit_tsap`) plus mode-specific fields (`rack`/`slot` or `local_tsap`/`remote_tsap`) and command-specific params (e.g. `area`, `offset`, `type`, `number`). For **read**, request has `connection` (when present) and `address` (area, db, offset, size). For **compare read**, request holds the read params and candidates.
- **result**: operation outcome (device info, fingerprint, blocks, read data, etc.). Effective/detected rack/slot appear in result when relevant (e.g. fingerprint).

**Diagnostic** and **list blocks** print the same envelope with an **error** object (`code`, `message`) instead of result when they fail; other commands print errors on stderr and nothing on stdout ([docs/json-output.md](docs/json-output.md)). **Discover** intentionally returns a **raw array** of discovered devices (one object per device); it is a multi-result query, not a single-target envelope. List blocks returns an array of blocks; single-target commands use the envelope above. **Write** request may include `value_truncated: true` when the value is long; the `value` field is then a 128-character preview. With `--bit` the request has `bit`; `result.written` counts the octets written, or 1 for a bit write.

## Notes and limitations

- Some PLC families expose different SZL field layouts; identify/fingerprint values can vary by model/firmware.
- Block upload behavior is dependent on PLC capabilities and protection levels.
- **Tested platforms.** CI runs the tests on Linux (amd64) and Windows (amd64, arm64), and the container image on Linux (amd64, arm64). The binaries for macOS and for Linux on armv7 are built and not tested there. v0.17.0 and older were built for Windows too, and were not tested on it.
- Replay is a scaffold framework for deterministic test workflows and is not a full PLC simulator.
- `serve` simulates the memory of a controller and no controller: no PLC program and no timing. Block lengths, block lists and the CPU state are there only for a CPU family that go-s7comm has a recording of. All else is the same for each family and is no evidence for a real one. It was compared with no physical controller.

## License

This project is licensed under the MIT License. See [LICENSE](./LICENSE).

For contributing and security reporting, see [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).
