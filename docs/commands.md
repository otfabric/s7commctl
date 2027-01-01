# Command reference

Every command of s7commctl and its flags, as `s7commctl <command> --help` prints them. Most flags can also be set with the environment variable named in brackets; see the README's [configuration section](../README.md#configuration-via-environment-variables). Exit codes: [exitcodes.md](exitcodes.md); JSON output: [json-output.md](json-output.md).

## `s7commctl block`

Block operations

Subcommands: `block info`, `block upload`.

## `s7commctl block info`

Get block metadata

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--number` | int | Block number |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Block type: OB, DB, FC, FB |

## `s7commctl block upload`

Upload block contents

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--number` | int | Block number |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Block type: OB, DB, FC, FB |

## `s7commctl blocks`

Alias/shortcut for listing blocks. Use "list blocks" for the same behavior under the list namespace.

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--number` | int | Block number |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Block type: OB, DB, FC, FB |

## `s7commctl compare`

Compare reads across rack/slot candidates, or layout markers with a project

Subcommands: `compare marker`, `compare read`.

## `s7commctl compare marker`

Compare the layout markers in a controller with those of a project

`s7commctl compare marker PATH...`

For the time after a download. [A download can keep the old marker](#s7commctl-generate-marker), and then an older program that can write still writes. This command reads the marker of each data block in the controller and compares it with the one of the project, the values that `generate marker` shows. It compares the length of the block too, as code of `generate go` does before each write. Take the export in XML and the manifest that the code was made from.

| It says | That is | Exit code |
|---|---|---|
| `equal` | The length and the marker are those of the project | 0 when all that were compared are |
| `mismatch` | The controller has told something else: another marker, a marker of another version, no marker, or another length. The project from before can still be there. Start no program that writes | 1, also when another data block could not be read |
| `insufficient evidence` | Something could not be read or was not told, so it is neither of the two | Without a mismatch: 4, 5 or 6 when a read failed, and 1 when the controller only answered that the block is not there, or did not tell its length |

- **It only reads,** so there is no `--dangerous`.
- **When the marker is equal and only the length is not known,** the text says so, and JSON has `"marker": "equal"` and `"length": "unknown"`. This is no sign of an old project. Generated code refuses to write there as well. Only S7-300 CPUs are recorded telling the length, and what an S7-1200 or S7-1500 tells is not known.
- **One mismatch decides the exit code.** A read that failed does not hide it, in whatever order the data blocks are. So 4, 5 and 6 say that there is no mismatch in what could be read. They are the code of the first failure, and a script can try again after 4 or 5. The output has each data block.
- **An answer with too few bytes is a read that failed,** also when the controller says success: `insufficient evidence`, with exit code 6. What came is not compared.
- **With another project it says mismatch also when nothing is wrong:** a source file (`.db`) does not have all restrictions, and gives another marker than the XML.
- **The first line says which controller was asked:** the address, the port, the rack and the slot or the TSAPs, and the proxy, as they were used. Environment variables count too, and with `--auto-rack-slot` it is what was found. JSON has it in `target`.
- **Without `--block` it takes every data block that has a member `LayoutMarker`,** in whatever letters. When that is no valid marker at the end, or the project has no marker for the block because its offsets are not verified, it is an error before it connects, with exit code 3.
- **The other data blocks of the project are named,** in the line `Not compared` and in `not_compared` in JSON, and do not change the exit code: most data blocks never had a marker. But one whose marker was removed from the project is among them, and code from before can still write to it. So a script names each data block that programs write with `--block`. One without a marker is then an error, with exit code 3.
- **All markers are read before the first length is asked for,** so a controller that ends the connection at that question hides no old marker.
- **What it does not show:** it is about the moment of the read. It does not replace the check that generated code makes before each write, and does not show that older programs are stopped, or that the controller at this address is the one you mean. It says nothing about safety.
- `--quiet` prints nothing on stdout, and so not which controller was asked or what was not compared. The exit code and the line on stderr stay.
- When the output cannot be written, the exit code is 10, whatever the result is.

What to do with the result: [After a download](../EXAMPLES.md#after-a-download-is-the-new-marker-in-the-controller).

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--block` | stringArray | Only this data block; repeatable (default: every one that has a LayoutMarker) |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--manifest` | string | Path to an s7-manifest/1 file with the numbers and the offsets of the blocks, as TIA Portal shows them |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |

## `s7commctl compare read`

Connect to each candidate (rack/slot), perform the same read, report results and whether all returned identical data (rack/slot-insensitive).

| Flag | Type | Meaning |
|---|---|---|
| `--area` | string | Memory area (DB, I, Q, M, T, C, DATA_RECORD, S7200AO, IEC_*_200) [env: S7COMMCTL_AREA] |
| `--candidates` | string | Rack/slot pairs: 0/0,0/1,0/2 [env: S7COMMCTL_COMPARE_CANDIDATES] |
| `--db` | int | Data block number [env: S7COMMCTL_DB] |
| `--format` | string | Output format: json, table [env: S7COMMCTL_FORMAT] (default "table") |
| `--interval-ms` | int | Delay between repeat runs in ms [env: S7COMMCTL_COMPARE_INTERVAL_MS] |
| `--ip` | string | Target IP [env: S7COMMCTL_IP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--offset` | int | Byte offset (on T and C: element number) [env: S7COMMCTL_OFFSET] |
| `--port` | int | Port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--repeat` | int | Repeat compare N times (for dynamic data) [env: S7COMMCTL_COMPARE_REPEAT] |
| `--size` | int | Number of bytes (on T and C: elements of two bytes) [env: S7COMMCTL_SIZE] |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout per candidate in ms [env: S7COMMCTL_TIMEOUT] (default 5000) |

## `s7commctl completion`

Generate a shell completion script for bash, zsh, fish or PowerShell: `s7commctl completion bash`, `zsh`, `fish` or `powershell`; README.md, "Shell completion", says where to put it.

No flags.

## `s7commctl diagnostic`

Read diagnostic buffer from S7 device

It reads the CPU state and the protection level too. A PLC can refuse one of the three and answer the others. What is known is printed, and what is not is `unknown` with the reason. Only without the diagnostic buffer the command fails, with the exit code of that; then the state and the level are printed before the error, when one of them is known. With `--quiet` it prints the state alone, and why it is not known on stderr; with `--format json` a failure is the same JSON as without `--quiet`.

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |

## `s7commctl discover`

Discover S7 devices on a network

| Flag | Type | Meaning |
|---|---|---|
| `--cidr` | string | CIDR range to scan [env: S7COMMCTL_CIDR] |
| `--format` | string | Output format: json, table, text [env: S7COMMCTL_FORMAT] (default "table") |
| `--no-exposure-warning` | bool | Suppress the warning for a range with publicly routable addresses (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--parallel` | int | Number of parallel probes [env: S7COMMCTL_PARALLEL] (default 10) |
| `--profile` | string | Probe profile: quick (rack 0, slot 1-2), standard (rack 0-1, slot 0-3), full (rack 0-3, slot 0-5) [env: S7COMMCTL_DISCOVER_PROFILE] (default "standard") |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Only print discovered IP addresses (one per line) [env: S7COMMCTL_QUIET] |
| `--rack-max` | int | Maximum rack to probe, overrides --profile [env: S7COMMCTL_RACK_MAX] (default 1) |
| `--rack-min` | int | Minimum rack to probe, overrides --profile [env: S7COMMCTL_RACK_MIN] |
| `--rate-ms` | int | Delay between rack/slot probes in ms [env: S7COMMCTL_RATE_MS] |
| `--slot-max` | int | Maximum slot to probe, overrides --profile [env: S7COMMCTL_SLOT_MAX] (default 3) |
| `--slot-min` | int | Minimum slot to probe, overrides --profile [env: S7COMMCTL_SLOT_MIN] |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout per host in ms [env: S7COMMCTL_TIMEOUT] (default 2000) |

## `s7commctl fingerprint`

Fingerprint an S7 device

**`Write likely`,** and `write_likely_allowed` in JSON, is concluded from the protection level that the CPU tells (SZL `0x0232`): yes for "No Protection". It is no all the same when the CPU answers one read, of MB0, with the error that this is not allowed. A read that fails for another reason, such as an area that is not there or no answer in time, changes nothing. It leaves out:

- whether PUT/GET access is permitted, which S7-1200 and S7-1500 need for classic S7comm. A CPU that answers the read can still refuse a write;
- whether the data block that you want to write is optimized, write-protected or there at all.

No write is tried. A yes is no permission and no promise.

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |

## `s7commctl generate`

Write Go code from exports of a TIA Portal project, offline

Subcommands: `generate go`, `generate marker`.

These commands read the same files as [`project`](#s7commctl-project). They connect to nothing and write to no PLC. The generator is go-s7comm's package `gen`, which is experimental: the code may change in a minor release.

## `s7commctl generate go`

Write Go types and typed names of the data blocks and tags

`s7commctl generate go PATH...`

A PATH is a file that TIA Portal exported, or a directory: then every `.db`, `.udt`, `.nvt`, `.scl` and `.xml` file in it and below. Give all files of one controller together.

The code goes to stdout without `--output`, whatever `--format` says. With it, a file that this command wrote is replaced, any other only with `--overwrite`, a directory, a link or a device never, and one that has the code already is not written; `--format json` then says what the code has. A data block, type or tag that cannot be read is a line on stderr and a comment in the code, and the exit code is still 0. Instance data blocks, functions and other parts of the files are only counted on stderr (`not_read` in the JSON has them); `project validate` lists them. After an error the file is as it was.

`--writable` is experimental, was tried with simulators only, and is no safety function. The value has to be in an export in XML that permits the write, with offsets verified by a manifest, in a data block that ends with the marker that `generate marker` shows; anything else is an error (exit 3) and no code. The README has [the steps](../README.md#18-go-code-from-a-tia-portal-project).

| Flag | Type | Meaning |
|---|---|---|
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |
| `--manifest` | string | Path to an s7-manifest/1 file: the CPU family, and the numbers and offsets of blocks as TIA Portal shows them |
| `--name` | stringArray | Only this data block or tag, and the types it needs; repeatable (default all) |
| `--output` | string | Go file to write, in a directory that exists (-: stdout) (default "-") |
| `--overwrite` | bool | Replace the --output file also when this command did not write it |
| `--package` | string | Name of the Go package (default "plc") |
| `--rename` | stringArray | Go name for a block, type, tag or member, PLC-NAME=GoName; repeatable. Needed where two names of the PLC are one in Go |
| `--writable` | stringArray | Experimental: a value that the code can also write, by its full name, such as Drive.Axis[1].Target; repeatable |

## `s7commctl generate marker`

Show the start values of the layout marker of a data block

`s7commctl generate marker PATH...`

The five start values are for the member `LayoutMarker : Array[0..4] of DWord`, with which a data block with values to write ends. They stand for its layout and for the restrictions that the project has on writes to it. A person enters them in TIA Portal, and again after each change of either. This command only shows them, and does not look into a controller: `compare marker` does.

**A download can keep the old marker in the controller,** and then an older program that can write still finds the marker that it was made with, and writes. So stop such programs before the download. After it, run [`compare marker`](#s7commctl-compare-marker), and start programs that can write only when it says `equal`: [the steps](../EXAMPLES.md#after-a-download-is-the-new-marker-in-the-controller).

Take them from the export in XML that the code is made from: a source file (`.db`) does not have all restrictions, and gives other values. That there are values does not say that the project permits a write: `generate go --writable` checks that, and refuses blocks of a safety program.

| Flag | Type | Meaning |
|---|---|---|
| `--block` | string | The data block (required) |
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |
| `--manifest` | string | Path to an s7-manifest/1 file with the number and the offsets of the block, as TIA Portal shows them |

## `s7commctl identify`

Identify an S7 device

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format [env: S7COMMCTL_FORMAT] (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |

## `s7commctl list`

List S7 entities

Subcommands: `list areas`, `list blocks`, `list db`.

## `s7commctl list areas`

List supported memory areas

No flags.

## `s7commctl list blocks`

List program blocks

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--number` | int | Block number |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Block type: OB, DB, FC, FB |

## `s7commctl list db`

List DB blocks

| Flag | Type | Meaning |
|---|---|---|
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--format` | string | Output format (default "table") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--number` | int | Block number |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Block type: OB, DB, FC, FB |

## `s7commctl pcap-decode`

Best-effort decoder for clean Ethernet/IPv4/TCP captures. Does not perform full TCP stream reassembly (no sequence, retransmit, or out-of-order handling).

| Flag | Type | Meaning |
|---|---|---|
| `--file` | string | Path to .pcap file [env: S7COMMCTL_PCAP_FILE] |
| `--format` | string | Output format: text, jsonl [env: S7COMMCTL_FORMAT] (default "text") |
| `--port` | int | TCP port filter [env: S7COMMCTL_PORT] (default 102) |

## `s7commctl probe`

Probe targets for S7 connectivity

Subcommands: `probe rackslot`.

## `s7commctl probe rackslot`

Probe a specific IP for valid Siemens S7 rack/slot pairs.

| Flag | Type | Meaning |
|---|---|---|
| `--confirm` | string | Confirmation strategy: szl, cpu-state, any (default with --strict: any) [env: S7COMMCTL_PROBE_CONFIRM] |
| `--delay-ms` | int | Delay between attempts in ms [env: S7COMMCTL_PROBE_DELAY_MS] |
| `--first` | bool | Stop after first valid rack/slot [env: S7COMMCTL_PROBE_FIRST] |
| `--first-confirmed` | bool | Stop after first valid-query (strict mode) [env: S7COMMCTL_PROBE_FIRST_CONFIRMED] |
| `--format` | string | Output format: json, table, text [env: S7COMMCTL_FORMAT] (default "table") |
| `--interval-ms` | int | Delay between repeat runs in ms [env: S7COMMCTL_PROBE_INTERVAL_MS] |
| `--ip` | string | Target IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--parallelism` | int | Concurrent probes [env: S7COMMCTL_PROBE_PARALLELISM] (default 4) |
| `--port` | int | TCP port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--rack-max` | int | Maximum rack to probe [env: S7COMMCTL_RACK_MAX] (default 7) |
| `--rack-min` | int | Minimum rack to probe [env: S7COMMCTL_RACK_MIN] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--repeat` | int | Run probe N times and report variance (for rate-sensitive endpoints) [env: S7COMMCTL_PROBE_REPEAT] |
| `--retries` | int | Retry count per candidate for inconclusive results [env: S7COMMCTL_PROBE_RETRIES] |
| `--retry-delay-ms` | int | Delay between retries in ms [env: S7COMMCTL_PROBE_RETRY_DELAY_MS] |
| `--show-all` | bool | Show all candidates in table including non-valid [env: S7COMMCTL_PROBE_SHOW_ALL] |
| `--slot-max` | int | Maximum slot to probe [env: S7COMMCTL_SLOT_MAX] (default 31) |
| `--slot-min` | int | Minimum slot to probe [env: S7COMMCTL_SLOT_MIN] |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--strict` | bool | Only count valid-query as valid (confirm with follow-up) [env: S7COMMCTL_PROBE_STRICT] |
| `--summary-only` | bool | Print only summary and interpretation (no table or examples) [env: S7COMMCTL_PROBE_SUMMARY_ONLY] |
| `--timeout` | int | Per-attempt timeout in ms [env: S7COMMCTL_TIMEOUT] (default 2000) |

## `s7commctl profile`

Probe the target for a valid rack and slot, then read on one connection its identity, CPU state, protection level, blocks and diagnostic buffer. It only reads, and reads nothing of the memory areas or of the program. A part that the PLC refuses is named with the reason.

| Flag | Type | Meaning |
|---|---|---|
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |
| `--ip` | string | Target IP address [env: S7COMMCTL_IP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--port` | int | TCP port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting, within the bound of the whole run (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for each probe, connecting, and each request when --request-timeout is not set; the whole run is bounded by twice this (0: 5 s, no bound per request) [env: S7COMMCTL_TIMEOUT] (default 5000) |

## `s7commctl project`

Read exports of a TIA Portal project, offline

Subcommands: `project inspect`, `project validate`, `project diff`.

These commands read the data blocks, types and tags of a PLC project from the files that TIA Portal exports: source files (`.db`, `.udt`, `.nvt`, `.scl`) and the XML of TIA Portal Openness. They read the given files, connect to nothing, change nothing and run nothing of the program. They do not say whether a PLC runs this project. The reader is go-s7comm's package `project`, which is experimental; its [documentation](https://pkg.go.dev/github.com/otfabric/go-s7comm/project) has the limits and the format of a manifest.

## `s7commctl project inspect`

Show the blocks, types and tags of a project

`s7commctl project inspect PATH...`

A PATH is a file that TIA Portal exported, or a directory: then every `.db`, `.udt`, `.nvt`, `.scl` and `.xml` file in it and below. Give all files of one controller together.

The state of a block says how its offsets are known: `declared` (there are none: optimized access, or the files do not say enough), `computed` (by the rules of Siemens for standard access, confirmed by nothing) or `verified` (a manifest gives them as TIA Portal shows them).

| Flag | Type | Meaning |
|---|---|---|
| `--block` | string | Show the values of this data block, with their offsets when they are known |
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |
| `--limit` | int | Most values to show with --block (0: all) (default 10000) |
| `--manifest` | string | Path to an s7-manifest/1 file: the CPU family, and the numbers and offsets of blocks as TIA Portal shows them |

## `s7commctl project validate`

Check that a project was understood, and fits a manifest

`s7commctl project validate PATH...`

A PATH is a file that TIA Portal exported, or a directory: then every `.db`, `.udt`, `.nvt`, `.scl` and `.xml` file in it and below. Give all files of one controller together.

A finding is something that was not understood, does not fit together, or is not what the manifest says; the exit code is then 1. A note is no finding: a program that is left out, a type of the controller, know-how protection, optimized access, or a source that does not say which access a block has.

| Flag | Type | Meaning |
|---|---|---|
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |
| `--manifest` | string | Path to an s7-manifest/1 file, whose numbers, sizes and offsets are compared with the project |

## `s7commctl project diff`

Compare two exports of a project

`s7commctl project diff OLD NEW`

OLD and NEW are each a file that TIA Portal exported, or a directory with all files of one controller. Compared are blocks, types, tags, constants, their comments and attributes, what was not understood, and the offsets of the blocks with standard access; not which files they come from. The order of members shows in the offsets only. The exit code is 1 when anything differs, and 0 when nothing does.

| Flag | Type | Meaning |
|---|---|---|
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |

## `s7commctl read`

Read data from an S7 device

| Flag | Type | Meaning |
|---|---|---|
| `--area` | string | Memory area: DB, I, Q, M, T, C, DATA_RECORD, S7200AO, IEC_COUNTER_200, IEC_TIMER_200 [env: S7COMMCTL_AREA] (default "DB") |
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--db` | int | Data block number [env: S7COMMCTL_DB] (default 1) |
| `--format` | string | Output format [env: S7COMMCTL_FORMAT] (default "plain") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--offset` | int | Byte offset (on T and C: element number) [env: S7COMMCTL_OFFSET] |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--size` | int | Number of bytes (on T and C: elements of two bytes) [env: S7COMMCTL_SIZE] (default 1) |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--strict-read` | bool | Fail when status is not success (e.g. short-read, empty-read) [env: S7COMMCTL_STRICT_READ] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Data type: raw, bool, byte, word, dword, lword, sint, usint, int, uint, dint, udint, lint, ulint, real, lreal, char, wchar, s5time, time, ltime, date, tod, ltod, dt, dtl, ldt, string, wstring [env: S7COMMCTL_TYPE] (default "raw") |

## `s7commctl record`

Record periodic S7 reads to a local file

| Flag | Type | Meaning |
|---|---|---|
| `--area` | string | Memory area: DB, I, Q, M, T, C, DATA_RECORD, S7200AO, IEC_*_200 [env: S7COMMCTL_AREA] (default "DB") |
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--count` | int | Number of samples (0 = run until interrupted) [env: S7COMMCTL_COUNT] |
| `--db` | int | Data block number [env: S7COMMCTL_DB] (default 1) |
| `--every-ms` | int | Sampling interval in milliseconds [env: S7COMMCTL_EVERY_MS] (default 1000) |
| `--format` | string | Output format: jsonl, hex [env: S7COMMCTL_FORMAT] (default "jsonl") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--max-failures` | int | Stop after this many consecutive samples fail with a transport error or timeout (0 = never stop) [env: S7COMMCTL_MAX_FAILURES] (default 5) |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--offset` | int | Byte offset (on T and C: element number) [env: S7COMMCTL_OFFSET] |
| `--output` | string | Output file path [env: S7COMMCTL_OUTPUT] (default "record.jsonl") |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--size` | int | Number of bytes per sample (on T and C: elements of two bytes) [env: S7COMMCTL_SIZE] (default 1) |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Data type: raw, bool, byte, word, dword, lword, sint, usint, int, uint, dint, udint, lint, ulint, real, lreal, char, wchar, s5time, time, ltime, date, tod, ltod, dt, dtl, ldt, string, wstring [env: S7COMMCTL_TYPE] (default "raw") |

## `s7commctl replay`

Accepts incoming frames and optionally responds with scripted raw TPKT hex frames, one response per request. The default 127.0.0.1:1102 accepts local clients only; --listen :PORT listens on every interface, without authentication. Single-client mode: accepts one TCP connection; processes one request/response pair per scripted line until the connection closes.

| Flag | Type | Meaning |
|---|---|---|
| `--delay-ms` | int | Delay before each scripted response [env: S7COMMCTL_REPLAY_DELAY_MS] |
| `--format` | string | Output format: text, jsonl [env: S7COMMCTL_FORMAT] (default "text") |
| `--listen` | string | Replay listen address [env: S7COMMCTL_REPLAY_LISTEN] (default "127.0.0.1:1102") |
| `--script` | string | Script file with hex-encoded response frames [env: S7COMMCTL_REPLAY_SCRIPT] |

## `s7commctl scan`

Scan targets for readable ranges or behavior

Subcommands: `scan read-ranges`.

## `s7commctl scan read-ranges`

Probe an area from start to end by step; consolidate adjacent readable probes into spans. Read-only.

| Flag | Type | Meaning |
|---|---|---|
| `--area` | string | Memory area: DB, I, Q, M, T, C, DATA_RECORD, S7200AO, IEC_*_200 [env: S7COMMCTL_AREA] (default "DB") |
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--db` | int | Data block number (for DB area) [env: S7COMMCTL_DB] (default 1) |
| `--end` | int | End offset (exclusive; on T and C: element number) [env: S7COMMCTL_SCAN_END] (default 256) |
| `--format` | string | Output format: json, table, spans [env: S7COMMCTL_FORMAT] (default "spans") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--probe-size` | int | Bytes to read per probe (on T and C: elements) [env: S7COMMCTL_PROBE_SIZE] (default 8) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--repeat` | int | Repeat each probe N times for stability [env: S7COMMCTL_SCAN_REPEAT] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--retries` | int | Retries per probe [env: S7COMMCTL_SCAN_RETRIES] |
| `--retry-delay-ms` | int | Delay between retries in ms [env: S7COMMCTL_SCAN_RETRY_DELAY_MS] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--start` | int | Start offset (inclusive; on T and C: element number) [env: S7COMMCTL_SCAN_START] |
| `--step` | int | Step between probes (0 = use probe-size) [env: S7COMMCTL_SCAN_STEP] |
| `--summary-only` | bool | Print only span summary (no per-probe table) [env: S7COMMCTL_SCAN_SUMMARY_ONLY] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |

## `s7commctl serve`

Simulate a controller from a TIA Portal project, for tests of clients

It is made from the files that TIA Portal exports: it has the data blocks with standard access and a number, their start values, and the areas I, Q, M, T and C as far as the PLC tags reach. Clients of classic S7comm can connect. The README has [an example](../README.md#19-a-simulated-controller-to-test-a-client-without-a-plc).

**It is a simulator and no PLC.** It runs no PLC program, has no timing of a CPU, and is not PLCSIM. A client that works with it fits the export. That is no evidence about a real controller.

**The CPU family** in the manifest changes three things: whether it tells the lengths of its data blocks, whether it lists and counts them, and whether it tells its CPU state. It does so only for a family that go-s7comm has a recording of: for the first two S7-300, for the last S7-300 and S7-400. All else is the same for each family, also for S7-1500, of which nothing is recorded: reads, writes, and the code `0x03` for a write to a protected data block. It says nothing about a real CPU of that family.

- `--project` is a file that TIA Portal exported, or a directory: then every `.db`, `.udt`, `.nvt`, `.scl` and `.xml` file in it and below. Give all files of one controller. What the simulated controller does not have of them is a line on stderr, with the reason, and the first line of stdout says how many of the data blocks are there.
- `--scenario` is a JSON file with signals, and with faults: refused, late and lost answers, ended connections, a simulated restart ([format](https://pkg.go.dev/github.com/otfabric/go-s7comm/twin#Scenario)). A name or value that does not fit the project is an error before it starts. Without a scenario nothing changes by itself.
- **The time zero** of a scenario is after the port is open and before the line `Listening` is written, and again each simulated restart: [what a test can rely on](#the-time-zero-of-a-scenario).
- **Generated code that writes** compares the length of the data block first, which only a simulated S7-300 tells. With the other families, and without a manifest, such a write is refused and nothing is sent. Other writes work.
- **`--listen`:** `127.0.0.1` and `[::1]` are loopback addresses. `0.0.0.0` is every IPv4 address of the machine and no IPv6 address. `[::]`, and an address without a host such as `:1102`, is every address of both kinds. An empty one is an error: it comes from a variable that is not set.
- **On an address that is not a loopback address** it starts only with `--allow-client` or `--insecure-allow-any-client`, and prints a warning. `--allow-client` holds on a loopback address too. It takes single IPv4 and IPv6 addresses and no networks. A link-local address needs the network interface of this machine with it, such as `fe80::1%eth0`. Classic S7comm has no authentication, and an IP address is only what the network says.
- **Who gets in can write.** The simulated controller refuses a write only to a data block that is write-protected as a whole. What the project says of single members, such as `ReadOnly` or `ExternalWritable`, is checked by generated code before it writes, and another client can write there. All this changes the memory of this command and no PLC, so there is no `--dangerous`.
- stdout has a first line with the address, and then connections, refused requests and what the scenario did. A write that was done is not there. Clients never wait for stdout or stderr: when stdout is too slow, lines are dropped: at most 1024 lines and 8 MiB wait. At the end a line on stderr says how many are missing, and why ([reasons](json-output.md#serve)).
- SIGINT and SIGTERM end it with exit code 0, within 9 seconds also when something hangs. When stdout does not take the last lines, or the simulated controller does not end in time, the exit code is 10; a stderr that takes nothing changes no exit code. One that comes before it listens, such as while it looks up a name or reads the project, ends it at once with 0, and it never listens. Only in the first milliseconds of the process, before it has set itself up, a signal ends it without an exit code of its own.
- **On Windows** there are no signals between programs, so `taskkill` without `/F` ends it only when it has a window of its own ([what ends it there](#the-end-of-serve-on-windows)).
- It ends by itself with 10 when stdout takes nothing any more, also when its reader goes away, or when the scenario cannot go on.
- `--check` goes with `--listen`, `--timeout` and `--format` only. The exit code is 0 as soon as something accepts a TCP connection there, 4 when nothing does, and 2 for an address or port that cannot be. **It does not know who listens:** when another program has the port, `serve` fails and `--check` is content. A job takes the address from the first line of its own `serve`: see [the script](../EXAMPLES.md#serve-a-simulated-controller-from-tia-portal-exports).
- A flag that would do nothing is an error (exit 2): an empty one, `--timeout` without `--check`, and others with it.
- A fault for an area that the project does not have, such as `"areas": ["M"]` without a tag in M, is accepted, and it happens: a client that asks for that area gets the fault, in place of the code `0x0A` for an area that is not there, and it counts for `after` and `times`.

| Flag | Type | Meaning |
|---|---|---|
| `--allow-client` | stringArray | IP address of a client to let in, and no other one; repeatable |
| `--check` | bool | Serve nothing: wait, for at most --timeout, until something accepts a TCP connection at --listen; what that is, is not checked |
| `--format` | string | Output format: text, jsonl [env: S7COMMCTL_FORMAT] (default "text") |
| `--insecure-allow-any-client` | bool | Let in every client that can reach the address |
| `--listen` | string | TCP address to listen on: 0.0.0.0 is every IPv4 address, [::] or no host every address; port 0 takes a free one, which the first line names [env: S7COMMCTL_SERVE_LISTEN] (default "127.0.0.1:1102") |
| `--manifest` | string | Path to an s7-manifest/1 file: the CPU family, and the numbers and offsets of blocks as TIA Portal shows them |
| `--project` | stringArray | File or directory that TIA Portal exported; repeatable (required) |
| `--scenario` | string | Path to a JSON file: what the values do over time, and what goes wrong |
| `--timeout` | int | How long --check waits, in milliseconds [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--zero-unknown` | bool | Take zero for each start value that is not understood, and print it |

### The time zero of a scenario

`serve` makes the simulated controller, opens the port, starts the clock of the scenario, and then writes the line `Listening`. So:

- **Nothing of the scenario happens before the port is open.** A client that is early, because it tries again and again, can connect before the time zero, and gets its first answer after it.
- **A client that connects when it has read the line `Listening`** has missed only what the scenario did between the time zero and its first request. How long that is depends on the client and the machine. `serve` does not wait for a client.
- **The reference for a test is the `timestamp` of `Listening`.** The time zero is never after it, by the clock of the machine. So 5 seconds after it the clock of the scenario is at 5 seconds or later, until a simulated restart. **That is so for the clock only:** the signals are set once in each `cycle` (100 ms when the scenario does not say), so a value can be up to one cycle behind, and more on a machine that is busy. The event `ClockStarted` says that the clock runs, and its `timestamp` is when the event was printed: do not count from that one.
- **What a client must not miss should not depend on time.** A fault with `"times": 1` and no `until` waits for the request that it is for, however late the client is. One that is there only from `0s` to `10ms` can be over before a client has connected.

### The end of serve on Windows

Tested in CI with `s7commctl.exe` on Windows Server 2025 (amd64) and Windows 11 (arm64):

| What is done | What happens | Exit code |
|---|---|---|
| Ctrl-C or Ctrl-Break in its console, or sent by a program | It ends in order, as after SIGTERM elsewhere | 0 |
| `taskkill /PID` when it has a console window of its own, which is as closing the window | It ends in order | 0 |
| `taskkill /PID` when it has none, such as a process that a script or a service started | Windows refuses, and it goes on | |
| `taskkill /F /PID`, which is as `Stop-Process` and the Task Manager | It is gone at once. Nothing is left running, and the last lines can be missing | 1 |
| stdout takes nothing any more, or its reader goes away | It ends | 10 |

- **A program that wants the exit code 0** starts it in a process group of its own (`CREATE_NEW_PROCESS_GROUP`) and sends Ctrl-Break with `GenerateConsoleCtrlEvent`. Windows sends Ctrl-C only to all processes of a console. Without that, `taskkill /F` does no harm: `serve` writes no file, and only the memory of the simulated controller is lost.
- **After closing the window** Windows waits about 5 seconds, as Microsoft documents it, and then ends a process itself. That is less than the 9 seconds that `serve` can need when something hangs. This case was not tested.
- **A start with a stderr that another process is blocked on** hangs before `serve` begins. Windows does one thing at a time with a pipe, and a program written in Go looks at its stderr first.

## `s7commctl sniff`

Listens for raw TPKT frames on the --listen address and decodes them without initiating any PLC communication. The default 127.0.0.1:15102 accepts local clients only; --listen :PORT listens on every interface, without authentication. Single-client mode: accepts one TCP connection, then decodes frames until the connection closes.

| Flag | Type | Meaning |
|---|---|---|
| `--format` | string | Output format: text, jsonl [env: S7COMMCTL_FORMAT] (default "text") |
| `--listen` | string | Listen address for passive frame feed [env: S7COMMCTL_SNIFF_LISTEN] (default "127.0.0.1:15102") |
| `--max-frames` | int | Stop after this many frames (0 = unlimited) [env: S7COMMCTL_MAX_FRAMES] |

## `s7commctl version`

Print version information: one line on stdout, or one JSON object with `--json` (or `S7COMMCTL_FORMAT=json`).

| Flag | Type | Meaning |
|---|---|---|
| `--json` | bool | Print the version as one JSON object |

```text
s7commctl 0.6.0 (tag v0.6.0, commit 1802d0f9afe8642d1e278120b76fcdfac967cb9e, built 2026-11-05T15:41:49Z, go-cotp 1.2.0, go-s7comm 0.12.0, go-tpkt 1.1.0, go1.26.10, linux/amd64)
{"name":"s7commctl","version":"0.6.0","tag":"v0.6.0","commit":"1802d0f9afe8642d1e278120b76fcdfac967cb9e","built":"2026-11-05T15:41:49Z","libraries":[{"name":"go-cotp","version":"1.2.0"},{"name":"go-s7comm","version":"0.12.0"},{"name":"go-tpkt","version":"1.1.0"}],"go":"go1.26.10","platform":"linux/amd64"}
```

The OT Fabric libraries the binary is built with follow the build date. A build without a tag leaves out `tag …, ` (and has `"tag": ""`); a development build (`go build`, `go run`, `make build` off a tag) is version `dev`, with the commit Go embeds (`-dirty` for a modified tree) and build date `unknown`.

## `s7commctl write`

Write data to an S7 device

When it fails, the error says what is known of the value. **After `outcome unknown`, do not repeat the write automatically:** the PLC may have carried it out ([exit codes](exitcodes.md)).

| Flag | Type | Meaning |
|---|---|---|
| `--area` | string | Memory area (DB, I, Q, M, T, C, DATA_RECORD, S7200AO, IEC_*_200) [env: S7COMMCTL_AREA] (default "DB") |
| `--auto-rack-slot` | bool | Auto-detect rack/slot [env: S7COMMCTL_AUTO_RACK_SLOT] |
| `--bit` | int | Bit 0-7 of the byte at --offset: the one bit --type bool writes (required with --type bool) |
| `--brute-rack-slot` | bool | Brute rack 0-3 and slot 0-5 [env: S7COMMCTL_BRUTE_RACK_SLOT] |
| `--dangerous` | bool | Confirm write operation |
| `--db` | int | Data block number [env: S7COMMCTL_DB] (default 1) |
| `--force` | bool | Skip confirmation |
| `--format` | string | Output format: text, json [env: S7COMMCTL_FORMAT] (default "text") |
| `--ip` | string | S7 device IP address [env: S7COMMCTL_IP] |
| `--local-tsap` | string | Local TSAP (decimal or 0x hex) [env: S7COMMCTL_LOCAL_TSAP] |
| `--no-exposure-warning` | bool | Suppress public routable IP warning (e.g. authorized environments) [env: S7COMMCTL_NO_EXPOSURE_WARNING] |
| `--offset` | int | Byte offset (on T and C: element number) [env: S7COMMCTL_OFFSET] |
| `--port` | int | S7 port (default 102) [env: S7COMMCTL_PORT] (default 102) |
| `--proxy` | string | Connect through a SOCKS5 proxy: socks5://host:port (socks5h:// resolves names at the proxy) [env: S7COMMCTL_PROXY] |
| `--quiet` | bool | Minimal output [env: S7COMMCTL_QUIET] |
| `--rack` | int | PLC rack number [env: S7COMMCTL_RACK] |
| `--rate-limit-ms` | int | Minimum delay between protocol operations in ms [env: S7COMMCTL_RATE_LIMIT_MS] |
| `--remote-tsap` | string | Remote TSAP (decimal or 0x hex) [env: S7COMMCTL_REMOTE_TSAP] |
| `--request-timeout` | int | Timeout in milliseconds for each request after connecting (not set: --timeout; 0: no bound per request, with --source-addr or --proxy --timeout plus 100 ms) [env: S7COMMCTL_REQUEST_TIMEOUT] |
| `--slot` | int | PLC slot number [env: S7COMMCTL_SLOT] (default 1) |
| `--source-addr` | string | Local IP address to connect from (multi-homed hosts) [env: S7COMMCTL_SOURCE_ADDR] |
| `--timeout` | int | Timeout in milliseconds for connecting, and for each request when --request-timeout is not set (0: 5 s for connecting, no bound per request; with --source-addr or --proxy, 5.1 s) [env: S7COMMCTL_TIMEOUT] (default 5000) |
| `--type` | string | Data type: raw, bool, byte, word, dword, lword, sint, usint, int, uint, dint, udint, lint, ulint, real, lreal, char, wchar, s5time, time, ltime, date, tod, ltod, dt, dtl, ldt, string, wstring (default "raw") |
| `--value` | string | Value to write |
