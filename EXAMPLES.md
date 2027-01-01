# s7commctl examples (read-only)

All examples below were run against **192.168.0.1**. No `write` or `block upload` commands are included. Output is captured from live runs; your device may differ.

## Contents

- [Version](#version)
- [Discover](#discover)
- [Probe rack/slot](#probe-rackslot)
- [Identify](#identify)
- [Read memory](#read-memory)
- [List blocks and list areas](#list-blocks-and-list-areas)
- [Block info](#block-info)
- [Diagnostic](#diagnostic)
- [Fingerprint](#fingerprint)
- [Profile](#profile)
- [Scan read-ranges](#scan-read-ranges)
- [Compare read](#compare-read)
- [Project (TIA Portal exports, offline)](#project-tia-portal-exports-offline)
- [Generate (Go code from TIA Portal exports, offline)](#generate-go-code-from-tia-portal-exports-offline)
  - [Compare marker: is the new marker in the controller?](#after-a-download-is-the-new-marker-in-the-controller)
- [Record (periodic reads to file)](#record-periodic-reads-to-file)
- [Sniff, pcap-decode, replay](#sniff-pcap-decode-replay)
- [Serve (a simulated controller from TIA Portal exports)](#serve-a-simulated-controller-from-tia-portal-exports)
- [JSON and scripting](#json-and-scripting)
- [Excluded commands](#excluded-commands)

---

## Version

```bash
s7commctl version
```

**Example output:**

```
s7commctl dev (commit 318699a2628650e9a074a289eab3f1cf78c6a7ae-dirty, built unknown, go-cotp 1.2.0, go-s7comm 0.12.0, go-tpkt 1.1.0, go1.27.3, darwin/arm64)
```

---

## Discover

Use `--cidr` for discovery (single host = `/32`).

```bash
s7commctl discover --cidr 192.168.0.1/32
s7commctl discover --cidr 192.168.0.1/32 --format json
s7commctl discover --cidr 192.168.0.1/32 --quiet
```

**Example output (table):**

```
IP              Rack Slot PDU  TSAP
--------------- ---- ---- ---- ------
192.168.0.1       0    0  480 0x0300
```

**Example output (JSON):**

```json
[
  {
    "ip": "192.168.0.1",
    "is_s7": true,
    "pdu_size": 480,
    "port": 102,
    "rack": 0,
    "slot": 0,
    "tsap": "0x0300"
  }
]
```

**Example output (quiet):**

```
192.168.0.1
```

---

## Probe rack/slot

Find valid rack/slot combinations. Use `--no-exposure-warning` to suppress the public-IP warning in examples.

```bash
s7commctl probe rackslot --ip 192.168.0.1
s7commctl probe rackslot --ip 192.168.0.1 --summary-only --no-exposure-warning
s7commctl probe rackslot --ip 192.168.0.1 --rack-min 0 --rack-max 0 --slot-min 0 --slot-max 1
s7commctl probe rackslot --ip 192.168.0.1 --rack-min 0 --rack-max 0 --slot-min 0 --slot-max 2 --format json
```

**Example output (table, limited range):**

```
Target: 192.168.0.1
Mode: default (setup accepted = valid)

Rack  Slot  Stage   Status         PDU  ConfirmedBy  Confidence  Error
----  ----  ------  -------------  ---  -----------  ----------  --------------
0     0     setup   setup-only     480  -            low         
0     1     setup   setup-only     480  -            low         

Summary:
- Setup accepted: 2
- Confirmed by follow-up query: 0
- TCP-only: 0

Setup-accepted combinations:
- rack=0 slot=0 (confirmed by setup, PDU=480)
- rack=0 slot=1 (confirmed by setup, PDU=480)

Interpretation:
- Suggested default tuple: rack=0 slot=0
- Reason: setup accepted broadly; no discrimination observed.
```

**Example output (summary-only):**

```
Target: 192.168.0.1

Summary:
- Setup accepted: 256
- Confirmed by follow-up query: 0
- TCP-only: 0

Recommended connection tuple:
- rack=0 slot=0
Setup-accepted combinations: 256 total (use --show-all or --format json for full list).

Interpretation:
- Broad setup acceptance observed.
- No follow-up query confirmation.
- Endpoint may be rack/slot-insensitive or expose limited S7 services.
```

**Example output (JSON):**

```json
{
  "request": {
    "confirm": "none",
    "rack_max": 0,
    "rack_min": 0,
    "slot_max": 2,
    "slot_min": 0,
    "strict": false
  },
  "result": {
    "candidates": [
      {
        "confidence": "low",
        "confirmed_by": "",
        "error": "",
        "pdu_size": 480,
        "rack": 0,
        "slot": 0,
        "stage": "setup",
        "status": "setup-only"
      },
      {
        "confidence": "low",
        "confirmed_by": "",
        "error": "",
        "pdu_size": 480,
        "rack": 0,
        "slot": 1,
        "stage": "setup",
        "status": "setup-only"
      },
      {
        "confidence": "low",
        "confirmed_by": "",
        "error": "",
        "pdu_size": 480,
        "rack": 0,
        "slot": 2,
        "stage": "setup",
        "status": "setup-only"
      }
    ],
    "confirmed_by_query": 0,
    "flaky": 0,
    "setup_accepted": 3,
    "tcp_only": 0,
    "valid": [ ... ]
  },
  "target": {
    "ip": "192.168.0.1",
    "port": 102
  }
}
```

---

## Identify

Device identification (SZL-based: CPU, order, module, firmware). Output depends on device support.

```bash
s7commctl identify --ip 192.168.0.1 --rack 0 --slot 0
s7commctl identify --ip 192.168.0.1 --rack 0 --slot 1 --format json
```

*On this target, identify may fail with connection EOF; other PLCs often return CPU type, order number, and module name.*

---

## Read memory

Examples use `--rack 0 --slot 0` (valid for 192.168.0.1). Add `--no-exposure-warning` to suppress the public-IP warning.

**Inputs (I), outputs (Q), markers (M):**

```bash
s7commctl read --ip 192.168.0.1 --rack 0 --slot 0 --area I --offset 0 --size 8 --format hex
s7commctl read --ip 192.168.0.1 --rack 0 --slot 0 --area I --offset 0 --size 8 --format json
s7commctl read --ip 192.168.0.1 --rack 0 --slot 0 --area M --offset 0 --size 4 --format hex
s7commctl read --ip 192.168.0.1 --rack 0 --slot 0 --area Q --offset 0 --size 4 --format hex
```

**Example output (I, hex):**

```
status=success requested=8 returned=8 area=I offset=0

Area: I
Offset: 0
Requested: 8 bytes

Result: success
Returned: 8 bytes

00000000  28 00 00 00 00 00 00 00                           |(.......|
```

**Example output (I, JSON):**

```json
{
  "request": {
    "address": {
      "area": "I",
      "offset": 0,
      "size": 8
    },
    "connection": {
      "connection_mode": "rack_slot",
      "rack": 0,
      "slot": 0
    }
  },
  "result": {
    "raw_hex": "2800000000000000",
    "requested_length": 8,
    "returned_length": 8,
    "status": "success",
    "status_detail": "success",
    "warnings": []
  },
  "target": {
    "ip": "192.168.0.1",
    "port": 102
  }
}
```

**Example output (M, hex):**

```
status=success requested=4 returned=4 area=M offset=0

Area: M
Offset: 0
Requested: 4 bytes

Result: success
Returned: 4 bytes

00000000  00 00 00 00                                       |....|
```

**Example output (Q, hex):**

```
status=success requested=4 returned=4 area=Q offset=0

Area: Q
Offset: 0
Requested: 4 bytes

Result: success
Returned: 4 bytes

00000000  48 00 00 00                                       |H...|
```

**Data blocks (DB):**

```bash
s7commctl read --ip 192.168.0.1 --rack 0 --slot 0 --area DB --db 1 --offset 0 --size 8 --format hex
```

**Example output:**

```
status=success requested=8 returned=8 area=DB offset=0

Area: DB DB1
Offset: 0
Requested: 8 bytes

Result: success
Returned: 8 bytes

00000000  00 00 00 00 00 00 00 00                           |........|
```

---

## List blocks and list areas

```bash
s7commctl list blocks --ip 192.168.0.1 --rack 0 --slot 0
s7commctl list db --ip 192.168.0.1 --rack 0 --slot 0
s7commctl blocks --ip 192.168.0.1 --rack 0 --slot 0
s7commctl list areas
```

**Example output (list areas):**

```
DB
I
Q
M
T
C
```

*`list blocks` / `list db` output depends on the PLC; some devices may close the connection (EOF) during block enumeration.*

---

## Block info

Metadata for a block (no upload). Requires a valid block type and number.

```bash
s7commctl block info --ip 192.168.0.1 --type DB --number 1 --rack 0 --slot 0
s7commctl block info --ip 192.168.0.1 --type DB --number 1 --format json
```

---

## Diagnostic

CPU state, protection level, diagnostic buffer.

```bash
s7commctl diagnostic --ip 192.168.0.1 --rack 0 --slot 0
s7commctl diagnostic --ip 192.168.0.1 --rack 0 --slot 0 --format json
```

*Output depends on device; some targets may return EOF during diagnostic read.* A PLC that refuses one of the three still gives the others: the output has them, and the reason for the one that is missing.

---

## Fingerprint

Negotiated capabilities and connection fingerprint.

```bash
s7commctl fingerprint --ip 192.168.0.1 --rack 0 --slot 0
s7commctl fingerprint --ip 192.168.0.1 --format json
```

*Uses identify internally; output depends on device support.* `Write likely` is concluded from the protection level, and is no when the CPU refuses a read. No write is tried.

---

## Profile

Capabilities summary (setup, identity, state, protection, blocks, diagnostics). Fast way to see what the target supports.

```bash
s7commctl profile --ip 192.168.0.1
s7commctl profile --ip 192.168.0.1 --format json
```

**Example output:**

```
Target: 192.168.0.1
Port: 102

Setup support:         yes
Rack/slot confirmed:   no
Recommended rack/slot: 0/0

Identify support:      no
Block list support:    no
  (command failed or not attempted)
```

---

## Scan read-ranges

Find readable address ranges in an area (read-only probes).

```bash
s7commctl scan read-ranges --ip 192.168.0.1 --rack 0 --slot 0 --area I --start 0 --end 32 --probe-size 8
s7commctl scan read-ranges --ip 192.168.0.1 --rack 0 --slot 0 --area M --start 0 --end 128 --probe-size 8
s7commctl scan read-ranges --ip 192.168.0.1 --rack 0 --slot 0 --area DB --db 1 --start 0 --end 256 --probe-size 32
s7commctl scan read-ranges --ip 192.168.0.1 --rack 0 --slot 0 --area I --start 0 --end 128 --probe-size 8 --summary-only
s7commctl scan read-ranges --ip 192.168.0.1 --rack 0 --slot 0 --area I --start 0 --end 128 --probe-size 8 --format json
```

**Example output:**

```
Area: I
Readable spans:
  [0..8) bytes 0-7  status=success
Empty spans:
  [8..32) bytes 8-31
```

---

## Compare read

Run the same read on multiple rack/slot pairs; see if results are identical.

```bash
s7commctl compare read --ip 192.168.0.1 --area I --offset 0 --size 4 --candidates 0/0,0/1
s7commctl compare read --ip 192.168.0.1 --area I --offset 0 --size 4 --candidates 0/0,0/1,0/2
s7commctl compare read --ip 192.168.0.1 --area I --offset 0 --size 4 --candidates 0/0,0/1,0/2 --format json
s7commctl compare read --ip 192.168.0.1 --area DB --db 1 --offset 0 --size 32 --candidates 0/0,0/1,0/2
```

**Example output (table):**

```
Target: 192.168.0.1
Read: area=I offset=0 size=4
Rack/slot-insensitive: true

Rack  Slot  Status         Returned  SameAsBaseline  Error
----  ----  -------------  --------  --------------  -----
0     0     success        4         baseline        
0     1     success        4         yes             
```

**Example output (JSON):**

```json
{
  "request": {
    "area": "I",
    "candidates": [
      { "rack": 0, "slot": 0 },
      { "rack": 0, "slot": 1 },
      { "rack": 0, "slot": 2 }
    ],
    "db_number": 0,
    "offset": 0,
    "size": 4
  },
  "result": {
    "by_candidate": [
      {
        "data_hex": "28000000",
        "rack": 0,
        "returned_length": 4,
        "same_as_baseline": "baseline",
        "slot": 0,
        "status": "success"
      },
      {
        "data_hex": "28000000",
        "rack": 0,
        "returned_length": 4,
        "same_as_baseline": "yes",
        "slot": 1,
        "status": "success"
      },
      {
        "data_hex": "28000000",
        "rack": 0,
        "returned_length": 4,
        "same_as_baseline": "yes",
        "slot": 2,
        "status": "success"
      }
    ],
    "rack_slot_insensitive": true
  },
  "target": {
    "ip": "192.168.0.1",
    "port": 102
  }
}
```

---

## Project (TIA Portal exports, offline)

These commands need no device. The output is of the export of a public example project ([Smart_Factory](https://github.com/asier-vega-gutierrez/Smart_Factory)).

```bash
s7commctl project inspect ./export
s7commctl project inspect ./export --block DB_AI
s7commctl project validate ./export
s7commctl project diff ./export-old ./export-new; echo $?
```

**Example output (inspect --block DB_AI, shortened):**

```
DB_AI DB8, standard access, computed, 48 bytes

OFFSET  TYPE  PATH                 START  COMMENT
0.0     Real  ina_InductiveResult
4.0     Real  ina_1
8.0     Real  ina_BaseAxis
12.0    Real  ina_Arm1Axis
16.0    Real  ina_Arm2Axis
20.0    Real  ina_Arm3Axis
...
```

The values of the block, for scripts:

```bash
s7commctl project inspect ./export --block DB_AI --format json | jq -r '.result.values[] | [.offset, .type, .path] | @tsv'
```

A data block with a timer in it, and a value of a named value type (`.nvt`, S7-1500). What is inside the timer is not shown, and the value after it has its offset:

```bash
s7commctl project inspect ./export --block Press
```

```
Press DB?, standard access, computed, 24 bytes

OFFSET  TYPE       PATH   START           COMMENT
0.0     Int        Count                  parts
2.0     IEC_TIMER  Hold
18.0    nvtMode    Mode   "nvtMode"#AUTO
20.0    Real       Force                  kN
```

Which offsets moved between two exports:

```bash
s7commctl project diff ./export-old ./export-new --format json | jq -r '.result.changes[] | select(.path | contains("/layout/offsets/")) | "\(.path) \(.old) -> \(.new)"'
```

---

## Generate (Go code from TIA Portal exports, offline)

These commands need no device and write to none. The files are those of the [end-to-end test](e2e/testdata/drive/README.md), which also has [a program](e2e/testdata/drive/client/main.go) that uses the code.

```bash
s7commctl generate go e2e/testdata/drive/Drive.xml --manifest e2e/testdata/drive/manifest.json --output plc.go
```

**Example output:**

```
not in the code: Recipe: no offsets (optimized): optimized access: the controller arranges the members
wrote plc.go: package plc, 5 names, 1 left out
```

The names that a program can use:

```bash
s7commctl generate go e2e/testdata/drive/Drive.xml --manifest e2e/testdata/drive/manifest.json --output plc.go --format json | jq -r '.result.values[] | [.name, .go, .state] | @tsv'
```

Whether the committed code still fits the export, in a CI job:

```bash
s7commctl generate go ./export --manifest plant.json --output plc/plc.go && git diff --exit-code plc/plc.go
```

The start values that a data block needs before code can write to it (experimental; [README](README.md#18-go-code-from-a-tia-portal-project)):

```bash
s7commctl generate marker e2e/testdata/drive/Drive.xml --manifest e2e/testdata/drive/manifest.json --block Drive
```

**Example output:**

```
Start values of LayoutMarker in Drive:
  LayoutMarker[0]  16#53374D02
  LayoutMarker[1]  16#AF81307E
  LayoutMarker[2]  16#7B22584A
  LayoutMarker[3]  16#3F281605
  LayoutMarker[4]  16#B07FC490
```

### After a download: is the new marker in the controller?

A new marker in the project stops an older program only when it is in the controller too, and a download can keep the old one. Siemens describes that the actual values of a data block stay when it is loaded in RUN with the same structure, and the retentive ones also in STOP. The older program then finds the marker that it was made with, and writes.

1. **Before the download,** stop every program that was made from the project before and can write.
2. **After it,** compare the markers in the controller with those of the project. This only reads:

   ```bash
   s7commctl compare marker ./export --manifest plant.json --ip 192.168.0.1 --rack 0 --slot 1
   ```

   **Look at the first line:** it says which controller was asked, and how. Variables such as `S7COMMCTL_PORT` and `S7COMMCTL_LOCAL_TSAP`, maybe left from a try with `serve`, count for this command too, and TSAPs win over `--rack` and `--slot`.

   It takes every data block that has a member `LayoutMarker`, or those of `--block`. **The line `Not compared` names the others.** Is one of them written by a program? Then its marker is missing in the project, and the exit code does not say so. Take the XML and the manifest that the code was made from.

3. **Start programs that can write only when it says `equal`,** which is exit code 0. A data block that kept the old marker looks like this, with exit code 1:

   ```
   Controller: 192.168.0.1, port 102, rack 0, slot 1
   Drive (DB20): mismatch. The project from before can still be in the controller: start no program that writes
     marker: the marker of another layout, or of one with other restrictions
     in the project:    16#53374D02 16#08F97BAE 16#4C2A41F4 16#611E5270 16#E8F778A5
     in the controller: 16#53374D02 16#AF81307E 16#7B22584A 16#3F281605 16#B07FC490
   0 of 1 compared data block(s) equal, 1 mismatch, at the moment of the read. This does not replace the check before each write, and does not show that older programs are stopped
   Not compared, 1 other data block(s) of the project: Recipe
   ```

4. **On a mismatch,** the data block did not get its start values. Somebody who knows the process decides how and when it gets them, because that can reset other values and stop the CPU. Then compare again.
5. **On `insufficient evidence`** something could not be read or was not told, and the next lines say what. When the marker is equal and only the length is not known, this is no sign of an old project. Generated code refuses to write there as well, because it asks for the length before each write. Only S7-300 CPUs are recorded telling it.

In a script, **name each data block that programs write with `--block`:** when one has no marker in the project any more, that is an error there, with exit code 3. Without `--block` it is only named in the output. Stop on every exit code but 0. One mismatch gives 1, also when another data block could not be read, so a script that tries again after 4 or 5 does not pass over it. This one shows what was found, and ends with the same code:

```bash
code=0
s7commctl compare marker ./export --manifest plant.json --ip 192.168.0.1 --rack 0 --slot 1 --block Drive --format json > marker.json || code=$?
jq -r '(.target | tostring), (.result.blocks[] | [.block, .verdict, .marker, .length] | @tsv)' marker.json || true
if [ "$code" -ne 0 ]; then
  echo "start no program that writes" >&2
  exit "$code"
fi
# Only from here on: start the programs that write.
```

To try it without a PLC, use the simulated controller of `serve`. It tells the length only when the manifest has the family S7-300.

This is about the moment of the read, so do it after each download. It does not replace the check that generated code makes before each write, and it does not show that older programs are stopped. Why, and what Siemens says: [ADR 0004 of go-s7comm](https://github.com/otfabric/go-s7comm/blob/main/docs/adr/0004-writes-from-generated-code.md).

---

## Record (periodic reads to file)

Read-only; samples are written to a local file. Stop with Ctrl+C or use `--count`. The summary counts failed samples (`Recorded 5 samples (0 failed) to samples.jsonl`); a failed sample makes the exit code 1, and `--max-failures` consecutive transport errors or timeouts (default 5) stop the run with 4 or 5: the connection is lost.

```bash
s7commctl record --ip 192.168.0.1 --rack 0 --slot 0 --area DB --db 1 --offset 0 --size 8 --every-ms 1000 --count 5 --output samples.jsonl
s7commctl record --ip 192.168.0.1 --rack 0 --slot 0 --area M --offset 100 --size 4 --format hex --every-ms 500 --count 10 --output samples.hex
```

---

## Sniff, pcap-decode, replay

**Sniff** — passive decode on a TCP stream (no PLC write):

```bash
s7commctl sniff --format jsonl                  # 127.0.0.1:15102, local clients only
s7commctl sniff --listen :15102 --format jsonl  # every interface, without authentication
```

**pcap-decode** — offline decode (no network):

```bash
s7commctl pcap-decode --file capture.pcap --port 102 --format text
```

**Replay** — scripted responses (no PLC):

```bash
s7commctl replay --script replay.hex --format jsonl   # 127.0.0.1:1102, local clients only
```

---

## Serve (a simulated controller from TIA Portal exports)

This needs no device. **It is a simulator and no PLC:** it runs no PLC program and is not PLCSIM. The files are those of the [end-to-end test](e2e/testdata/drive/README.md), which also has [a program](e2e/testdata/drive/watch/main.go) that reads the changing values with generated code.

```bash
s7commctl serve --project e2e/testdata/drive/Drive.xml --manifest e2e/testdata/drive/manifest.json --scenario e2e/testdata/drive/scenario.json
```

**Example output:**

```
not in the simulated controller: Recipe: no offsets (optimized): optimized access: the controller arranges the members
listening on 127.0.0.1:1102: a simulated controller with 1 of the 2 data block(s) of the project. NOT ALL of the project is there, see stderr. It is no PLC and not PLCSIM, and runs no PLC program
2027-01-01T12:19:45.963938Z ClockStarted at 0s: the clock runs from zero on
2027-01-01T12:19:45.963946Z FaultBegan at 0s "not now": refuse
2027-01-01T12:19:46.028569Z ConnectionOpened #2 127.0.0.1:57326
2027-01-01T12:19:46.028921Z FaultHappened #2 at 65.315166ms "not now": refuse
2027-01-01T12:19:46.029046Z ConnectionClosed #2 127.0.0.1:57326: cotp: peer disconnected: EOF
```

The scenario counts `Drive.Hours` and `Drive.Setpoint` up, and refuses the first write to `Drive.Enable` of each connection. Read a value that changes, in another terminal:

```bash
s7commctl read --ip 127.0.0.1 --port 1102 --area DB --db 20 --offset 6 --size 4 --type dint
```

In a CI job on Linux or macOS, let the system choose a free port, and take the address from the first line of the process that was just started. A fixed port with `--check` can find another program there: `serve` fails then, and `--check`, which does not know who listens, is content. This script for bash fails when `serve` ended or said nothing within 10 seconds, and ends its own `serve` afterwards, which exits with 0. It can run with `bash -e`, as a step of GitHub Actions does:

```bash
: > serve.jsonl # without the address of an earlier run
s7commctl serve --project ./export --manifest plant.json --scenario scenario.json --listen 127.0.0.1:0 --format jsonl >> serve.jsonl &
pid=$!
trap 'kill "$pid" 2> /dev/null || true' EXIT # however the script ends
result=0
address=
for _ in $(seq 100); do
  address=$(head -n 1 serve.jsonl | jq -r 'select(.event == "Listening") | .address' 2> /dev/null) || address=
  if [ -n "$address" ] || ! kill -0 "$pid" 2> /dev/null; then break; fi
  sleep 0.1
done
if [ -z "$address" ]; then
  echo "the simulated controller did not start" >&2
  kill "$pid" 2> /dev/null
  wait "$pid"
  exit 1
fi

S7_ADDRESS=$address go test ./... || result=$? # your tests, which connect to $S7_ADDRESS

kill "$pid"
wait "$pid" || result=1
exit "$result"
```

In a container, where the port is free anyway, the image and its health check do most of that: [docs/container.md](docs/container.md#in-ci). What ends it on Windows: [docs/commands.md](docs/commands.md#the-end-of-serve-on-windows).

What the scenario did, from that output. A fault that never happened tests nothing:

```bash
jq -r 'select(.event == "FaultHappened") | [.elapsed, .fault, .reason] | @tsv' serve.jsonl
```

The scenario begins after the port is open and before the first line is written. A test that waits for a time of the scenario counts from the `timestamp` of that line: [what it can rely on](docs/commands.md#the-time-zero-of-a-scenario).

For clients on other machines, name them. This keeps out mistakes and no attacker:

```bash
s7commctl serve --project ./export --manifest plant.json --listen 192.0.2.10:1102 --allow-client 192.0.2.30
```

---

## JSON and scripting

Pipe JSON to `jq` for pretty-print or filtering:

```bash
s7commctl probe rackslot --ip 192.168.0.1 --format json | jq .
s7commctl identify --ip 192.168.0.1 --rack 0 --slot 0 --format json | jq .
s7commctl read --ip 192.168.0.1 --rack 0 --slot 0 --area I --offset 0 --size 8 --format json | jq .
s7commctl list blocks --ip 192.168.0.1 --rack 0 --slot 0 --format json | jq .
s7commctl profile --ip 192.168.0.1 --format json | jq .
s7commctl compare read --ip 192.168.0.1 --area I --offset 0 --size 4 --candidates 0/0,0/1,0/2 --format json | jq .
```

Check exit code after `--strict-read`:

```bash
s7commctl read --ip 192.168.0.1 --rack 0 --slot 0 --area I --offset 0 --size 8 --strict-read; echo $?
```

---

## Excluded commands

- **write** — modifies PLC memory; not included in this read-only examples file.
- **block upload** — downloads block content from the PLC; not included here.

See [README.md](README.md) for full usage and safety notes.
