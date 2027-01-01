# Process exit codes

s7commctl's exit codes are a script-facing contract (`cmd/s7commctl/exit.go`). They follow the organisation table (otfabric/engineering `standards/api-design.md#cli-exit-codes`). Usage text is printed only on validation errors.

| Code | Kind | Meaning |
|------|------|---------|
| 0 | ok | Success |
| 1 | findings | The operation completed and reports a non-success: `probe` found no valid rack/slot, a short read with `--strict-read`, a `record` run with a failed sample, `project validate` with a finding, `project diff` with a difference, `compare marker` with a mismatch, or with a data block that the controller says is not there or whose length it does not tell |
| 2 | usage | Invalid flags (for example a negative `--request-timeout`), missing required arguments, malformed input, an address go-s7comm refuses before sending (negative offset, DB above 65535, a range past the S7ANY address limit), a write without `--dangerous` or aborted at the prompt, `write --type bool` without `--bit`, a `write --type string` value longer than 254 octets or than the STRING's declared maximum, `generate go` with a `--name` or `--rename` name that the project does not have, with two names that become one in Go, or with an `--output` that is a directory, a link, a device, or a file that it did not write and no `--overwrite`; `serve` without `--project`, with a flag that does nothing there, or on an address that is not a loopback address without `--allow-client` or `--insecure-allow-any-client`; `generate marker` and `compare marker` with a `--block` that the project does not have |
| 3 | invalid_input | A request larger than the negotiated PDU; for `project`, `generate`, `compare marker` and `serve`, a file that is missing, is no export of TIA Portal or is too large, and a manifest that is not well formed or, for `inspect`, `generate`, `compare marker` and `serve`, does not fit the project; a `--writable` value that the project does not have or does not permit; for `serve`, a start value that is not understood without `--zero-unknown`, a scenario that is not well formed or does not fit the project, and a project with nothing that a client could read; for `compare marker`, a data block of `--block` without a valid marker in the project, and without `--block` one with a member `LayoutMarker` that is none |
| 4 | transport | Connecting failed, the connection is lost (also `record` stopped by `--max-failures` after transport errors), a listener cannot start or go on; `serve --check` when nothing accepts connections within `--timeout` |
| 5 | timeout | A deadline passed: connecting took longer than `--timeout`, or one request longer than `--request-timeout` (`--timeout` when it is not set) (also `record` stopped by `--max-failures` when the last failed sample timed out) |
| 6 | protocol | The PLC refused the request (for example a write to a write-protected DB, item code `0x03`), or a malformed response or protocol failure |
| 9 | permission | The operating system refused an operation, for example binding port 102 or reading a file of a project or writing the `--output` of `generate go` |
| 10 | internal | An output file could not be opened or written; for `project`, `generate` and `compare marker`, stdout takes nothing; for `serve`, stdout takes nothing any more or its reader went away, the scenario cannot go on, or the simulated controller did not end in time |
| 130 | interrupted | SIGINT or SIGTERM, on Windows Ctrl-C or Ctrl-Break, before a result. `record` stopped this way ends with 0, and so does `serve`, also before it listens: that is its normal end. **After `write` it does not say that nothing was written:** see below. Every command but `serve` also ends with 130 after [a second signal](#a-second-signal) |

`compare marker` is 0 only when every data block that it compared is equal. The output names the others, and a script gives each data block that programs write with `--block`. It is 1 as soon as one is a mismatch, also when another one could not be read. So 4, 5 and 6, the code of the first read that failed, are for a run without a mismatch. When the output cannot be written it is 10, also with a mismatch.

`diagnostic` has the code of the diagnostic buffer. When only the CPU state or the protection level cannot be read, it is 0 and the output has the reason; when the buffer cannot, it is 4, 5 or 6, also when the output has the other two.

**A `write` that fails has not always written nothing.** Its error says what is known of the value, with each exit code:

- `outcome unknown`: a request was sent, and its answer was not read (4, 5 or 130) or cannot be used (6), such as one that is cut or belongs to another request. For a value that needs more than one request, the error also says `a part of it can be written`: the requests before this one are written.
- `a part of it can be written` without `outcome unknown`: the value needs more than one request, and one of them was refused or not sent.
- `nothing was written`: the error came before the request, such as an interrupt or a connection that could not be made.
- Without one of these, nothing was written either: the PLC refused a value of one request (6), or the command was not accepted (2).

**After `outcome unknown`, do not repeat the write automatically.** Read the value back before you decide what to do. That shows what the value is now, not whether this write was carried out: the program in the PLC or another client can have changed it since, and it can have been the same before. What to do next is a decision of a person, or of a program that knows the process.

After `a part of it can be written` without `outcome unknown`, read the value back before you write again.

The exit code alone does not tell these cases apart. A script that tries a `write` again after 4, 5 or 6 has to look at the error first, and may do so only after `nothing was written`. Repeating a write that the PLC refused is pointless until the cause is gone.

`S7COMMCTL_FORMAT` sets the default of `--format`; `S7COMMCTL_OUTPUT_FORMAT` is accepted too and `S7COMMCTL_FORMAT` wins.

## A second signal

One signal, such as Ctrl-C, ends a request to a PLC, but not everything that a command can wait for: a stdout that nobody reads, or a named pipe as the `--file` of `pcap-decode` on which nobody writes. **A second one ends the process with 130, whatever it waits for.**

- It counts from one second after the first. Some programs send each signal twice at once, such as `timeout` of GNU, and that must not cut off the end of a `record`.
- The output can end in the middle of a line, and so can the file of `record`.
- After `write` the error says `the value was written`, or that the outcome is unknown. Without one of these, no write was sent.
- `serve` does not need it: it ends within 9 seconds after one signal, also when something hangs, and keeps its exit code.
- A signal after the command has done its work changes nothing.

## The system ends the process

A process that the system ends has a code of the system: 137 after SIGKILL as a shell reports it, and on Windows 1 after `taskkill /F`. What ends `serve` on Windows: [commands.md](commands.md#the-end-of-serve-on-windows).

## Change in v0.19.0

| Case | Before | Now |
|---|---|---|
| `write`, and the answer has more than one result for the one value, all of them success. No PLC is known to answer so | 0 | 6, `outcome unknown` |

## Change in v0.18.0

| Case | Before | Now |
|---|---|---|
| `read --quiet --strict-read` when the result is not a success | 0 | 1, as without `--quiet` |
| `read` interrupted | 0, or 1 with `--strict-read`, and the status `transport-error` | 130, no result |
| `profile`, `fingerprint` or `diagnostic` interrupted between its requests, and `scan read-ranges` during its last read | 0, with a result in which the rest was missing | 130, no result |
| `write` interrupted at its question | nothing, until somebody pressed Enter | 130 at once, nothing written |
| The PLC ends the connection in place of an answer: `write`, `identify`, `fingerprint`, `diagnostic`, `list db`, `list blocks`, `blocks`, `block info` and `block upload` | 6, in some of them only at the last request | 4. `write` still says `outcome unknown` |
| A second signal while a command waits for something that is no PLC, such as a stdout that nobody reads | nothing, as with the first | 130 |

## Change in v0.15.0

| Case | Before | Now |
|---|---|---|
| `read` or `record` with a `--type` that does not exist | taken for `raw`; the code of the result | 2, before connecting |

## Change in v0.11.0

`--timeout` bounds each request after connecting as well (README, [Timeouts](../README.md#timeouts)):

| Case | Before | Now |
|---|---|---|
| A request whose answer takes longer than `--timeout` (`identify`, `write`, `blocks`, `list blocks`, `list db`, `block info`, `block upload`, `diagnostic` reading the diagnostic buffer, `fingerprint` during identify) | waited for the answer; the code of the result | 5, `<operation> failed: …` ending in `context deadline exceeded` |
| The same for a later request of `fingerprint` or `diagnostic`, or identify or the block list of `profile` | waited; 0 | 0, that request and the ones after it reported as failed |
| The same for `read` | waited; the code of the result | status `timeout`: 0, or 1 with `--strict-read` |
| The same for a `record` sample | waited | a failed sample (`timeout`); the connection ends, so the next samples fail with `transport-error` and `--max-failures` stops the run with 4, or with 5 when it stops on the timed-out sample |
| `--timeout 0` or a negative value | no bound per request | no bound per request |

`scan read-ranges` bounded each probe read by `--timeout` before; its codes do not change.

## Change in v0.10.0

| Case | Before | Now |
|---|---|---|
| `record` with at least one sample whose status is not `success` | 0 | 1, summary `Recorded N samples (M failed) to <file>` |
| `record` after `--max-failures` consecutive samples (default 5) failed with `transport-error` or `timeout` | went on, 0 at `--count` | stops: 4 (`transport-error`) or 5 (`timeout`), the code of the last sample; `--max-failures 0` never stops |
| `write --type bool` without `--bit` | 0, the whole byte written | 2, nothing sent |
| `write --type string` with a value longer than 254 octets | 0, the value cut to 254 | 2, before connecting |
| `write --type string` with a value longer than the STRING's declared maximum (byte 0) | 0, the bytes after the STRING overwritten | 2, nothing written |
| `write --type string` when byte 0 cannot be read | — (byte 0 was not read; the write was sent) | the read's code: 4 when the connection is lost, 5 on a timeout, 6 when the PLC refuses it |

An interrupt still ends `record` with 0.

## Change in v0.9.0

An interrupt (SIGINT or SIGTERM) now ends these commands at once with 130:

| Case | Before | Now |
|---|---|---|
| `compare read` interrupted during a run, or with `--repeat N` during `--interval-ms` | 0, with the interrupted run printed as the result (after the interval) | 130, no result |
| `probe rackslot --repeat N` interrupted during `--interval-ms` | 130 after the interval | 130 at once |
| `replay --delay-ms` interrupted during the delay | 4 after the delay | 130 at once |
| `sniff`, `replay` interrupted just after the client connected, before the first read | 4 or 130 | 130 |

## Change in v0.4.0

An address or option that go-s7comm refuses before anything is sent (a `*client.ValidationError`, for example `--offset -1`, `--db 65537`, `scan --retries -1`) exits 2 instead of 6. Nothing reached the PLC, so 6 ("the PLC refused") was wrong.

## Mapping from versions before v0.3.0

| Case | Old | New |
|---|---|---|
| Probe found nothing, strict short read | 1 | 1 |
| Write aborted at the prompt | 1 | 2 |
| Unknown flag or command (cobra) | 1 | 2 |
| Connection failure | 3 | 4 |
| Timeout | 3 | 5 |
| Operation failed on the PLC, protocol error | 3 | 6 |
| Interrupted | killed by the signal | 130 |
