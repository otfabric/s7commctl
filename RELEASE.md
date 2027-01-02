# s7commctl Releases

## v0.19.1

**Date:** not released
**Previous release:** v0.19.0

Built on go-s7comm v0.34.0 (was v0.33.0). No command, flag, output or exit code changes. Nothing in this release was tested with a physical controller.

### If you use code from `generate go --writable` (v0.16.0 or later), read this

That code writes with `typed.Writer` of go-s7comm, and **v0.29.0 to v0.33.0 of it could send a write with an authorization from before.** When two writes of one value were started at once, the older value could replace the newer one. And a write that waited behind one without an outcome could be sent after `Resolve`, although your function had not been asked since.

- **Go to go-s7comm v0.34.0 in the program that has the generated code:** `go get github.com/otfabric/go-s7comm@v0.34.0`. The code itself stays as it is, and need not be generated again.
- Such a write is not sent now. Its outcome is `OutcomeNotSent`, and the error matches `typed.ErrAuthorizationExpired`. Call `Write` again, which asks your function again. The [release notes of go-s7comm](https://github.com/otfabric/go-s7comm/blob/main/RELEASE.md#v0340) say who notices it.

**s7commctl itself is not affected:** it writes with the command `write` only, one value at a time, and has no `typed.Writer`.

---

## v0.19.0

**Date:** 2027-01-02
**Previous release:** v0.18.0

`write` says more clearly what to do when it is not known whether the PLC carried it out. Built on go-s7comm v0.33.0 (was v0.32.0). No command, flag or JSON output changes, and one exit code for an answer that no PLC is known to give: see below. Nothing in this release was tested with a physical controller.

### Changed

- **After `outcome unknown`, the error of `write` says not to repeat it automatically,** and what reading the value back is good for: it shows what the value is now, not whether this write was carried out. The program in the PLC or another client can have changed it since, and it can have been the same before. Until now the error only said to read the value back. The same is said after a second Ctrl-C during a write, and in the help of `write`.
- **For a value that needs more than one request it also says that a part of it can be written.** The requests before the one without a usable answer are written, so the PLC can have a mix of the old and the new value. Before, this was said only when the PLC refused a request or one was not sent.
- **An answer to `write` with more than one result for the one value is `outcome unknown`, with exit code 6.** Before, it was a success with 0 when all results were. No PLC is known to answer so.
- **An answer that cannot be used has the same text as one that did not come:** `outcome unknown: the write request was sent, and no answer says what became of it`. Before, there were two texts, which ended in `its answer was not read` and `its answer cannot be used`. A script that looks at the text should look for `outcome unknown` only.

### Fixed

- **[docs/exitcodes.md](docs/exitcodes.md) said that a script may write again after it has read the value back.** It must not do so by itself after `outcome unknown`. The exit code alone does not tell whether something was written, so a script has to look at the error before it tries a `write` again.

### If you use go-s7comm in a program of your own

go-s7comm v0.18.0 to v0.32.0 has a fault in `WriteMulti` and `ReadMulti`: the first can report a value as written that was not sent. **s7commctl does not call either, and no version of it is affected.** Nor is code from `generate go`. Programs that call them should go to go-s7comm v0.33.0, see its [release notes](https://github.com/otfabric/go-s7comm/blob/main/RELEASE.md#v0330). In generated code, v0.33.0 changes one case: after an answer with the undefined result `0x00`, the outcome is unknown, and that value is blocked until `Resolve`.

### Tests

- An answer to `write` with the undefined result code `0x00`, and one with two results, for each kind of value and in the first and the second part of a long one.

---

## v0.18.0

**Date:** 2027-01-01
**Previous release:** v0.17.0

A container image with the simulated controller, for the tests of an S7 client in any language, tests on Windows, an exact start for the scenarios of `serve`, and a command that looks for the new layout marker in the controller after a download. Built on go-s7comm v0.32.0 (was v0.31.0).

**`serve` is a simulator and no PLC,** in the image too. Nothing in this release was compared with a physical controller.

### If you use code from `generate go --writable` (v0.16.0 or later), read this first

**A download can leave the old marker in the controller, and then an older program still writes,** although the data block or the permissions in the project have changed. The documents of v0.16.0 and v0.17.0 said to enter a new marker after each change, and not that somebody has to check that it arrived. This concerns code that is in use already, and updating s7commctl does not change it.

After each change of a data block that such a program writes to:

1. Stop all older programs that can write, before the download.
2. After it, run `s7commctl compare marker ./export --manifest plant.json --ip ... --block Drive`, with a `--block` for each data block that programs write. It is new in this release and only reads. Its first line says which controller it asked.
3. Start programs that can write only when it ends with exit code 0.

The steps, and what to do when it does not, are in [EXAMPLES.md](EXAMPLES.md#after-a-download-is-the-new-marker-in-the-controller). If you have loaded such a change before, do this check now. Code that only reads is not concerned.

### Added

- **The container image `ghcr.io/otfabric/s7commctl:0.18.0`** for Linux on amd64 and arm64: the binary of the release, without root and without a shell. It needs no writable file system and no capability. [docs/container.md](docs/container.md) says how to use it, and how to let clients in: nobody gets in by default, and a client through a published port often has an address of Docker.
  - It has a health check that needs no flag, `docker stop` ends it with 0, and the licences are in it.
  - It is tested and scanned on machines of both kinds before it gets its tag, and has build provenance. A tag is never given to another image, and there is no `latest`.
- **`compare marker`** reads the layout markers and the lengths of data blocks in a controller, and compares them with those of a project. For each data block it says `equal`, `mismatch`, or `insufficient evidence` when something could not be read or was not told. Exit 0 only when all that were compared are equal, and 1 as soon as one is a mismatch, also when another one could not be read. Without a mismatch it is 4, 5 or 6 when a read failed, and 1 when the controller did not tell enough. No exit code is new. It only reads, so it has no `--dangerous`.
  - **Without `--block` it compares the data blocks that have a member `LayoutMarker`, and names all others.** One whose marker was removed from the project is among the others, and does not change the exit code. With `--block` it is an error (exit 3), so a script names each data block that programs write. A `LayoutMarker` that is not a valid marker at the end is an error in both cases.
  - The first line, and `target` in JSON, say which controller was asked and how, also when the port or the TSAPs came from the environment.
  - Only S7-300 CPUs are recorded telling the length of a data block. Without it the result is `insufficient evidence` also when the marker is equal, and the output says that this is no sign of an old project. Generated code refuses to write there as well.
  - It is about the moment of the read. It does not replace the check that generated code makes before each write, and it does not show that older programs are stopped.
  - It was tried with simulated controllers only.
- **`serve` starts the clock of a scenario when the port is open,** and then writes the line `Listening`. A client that connects when it has read that line has missed only what the scenario did before its first request. Before, the time zero was near to that line and not exactly known. A test counts from the `timestamp` of `Listening` ([what it can rely on](docs/commands.md#the-time-zero-of-a-scenario)).
  - **There is one more event, `ClockStarted`,** the first one of the scenario. It is there without a `--scenario` too. A script that takes the second line for the first connection has to look at `event`.
- **`THIRD_PARTY_NOTICES.md`** has the licences of everything in a binary.
- **`diagnostic --format json`** has `cpu_state_error`, and `known` beside an `error`: see Fixed.

### Changed

- **`fingerprint` says what "Write likely" is concluded from.** The table has the line `Write likely`, and under it what was not looked at: PUT/GET permission, optimized access and write-protected data blocks. A yes is no promise: no write is tried.

### Fixed

- **`write_likely_allowed` of `fingerprint` is false when the PLC refuses a read as not allowed,** as one without PUT/GET permission can. Before, it was true for each PLC with the level "No Protection". A script that uses the value gets false there now. `supports_read` can also be false because an address is not there or no answer came, and that changes nothing.
- **`serve`, for users of v0.17.0:**
  - **An empty `--listen` is an error.** Before, it was every address of the machine and a free port. With `--allow-client` or `--insecure-allow-any-client`, a variable that was not set opened the simulator to the network.
  - **A signal ends the start at once,** also while `serve` looks up a name, reads a large project or makes the simulated controller. Before, it ended after that.
  - **A start that fails ends by itself when stderr takes nothing,** after at most 5 seconds. Before, it waited until a signal came.
  - **The lines that wait for stdout are bounded to 8 MiB.** Before, only their number was: a scenario with very long names and a stdout that nobody reads could need about 1 GiB of memory. What does not fit is counted as missing.
  - **`serve --check` with a port that cannot be,** such as 65536 or 00, is a usage error (exit 2). Before, it waited until `--timeout` and ended with 4, as if nobody listened yet. A signal also ends it when stdout takes nothing.
  - **A scenario of more than 1 MiB** is refused without reading up to 64 MiB of it first.
- **`read --quiet --strict-read` ends with 1 when the result is not a success,** as it does without `--quiet`, and stderr says why. **This changes an exit code:** before, it was 0 when the PLC refused the read, sent fewer bytes or none, or did not answer in time. A script that relied on it took such a read for a good one. No other command with `--quiet` had this.
- **`--proxy` with a name and a password is refused without printing them.** Before, the error had the whole value, with the password, also when it came from `S7COMMCTL_PROXY`. **If you have used one like that with v0.17.0 or older, and the error stands in a log of a CI job or elsewhere, change that password.** s7commctl does not support credentials for a proxy, so a command with them never worked. No error of `--proxy` has the value now.
- **Exit codes that were not as the documents say are corrected. This changes exit codes.**
  - **Ctrl-C ends `read`, `profile`, `fingerprint`, `diagnostic`, `scan read-ranges` and `write` with 130,** and no part of a result is printed. SIGTERM does the same. Before, `read` printed the status `transport-error` and ended with 0, or with 1 with `--strict-read`. `profile` printed a summary in which the rest was missing, with 0. `fingerprint` and `diagnostic` could do that too, and so could `scan read-ranges` during its last read. `write` went on waiting at its question until somebody pressed Enter.
  - **A connection that the PLC ends in place of an answer is 4** in `write`, `identify`, `fingerprint`, `diagnostic`, `list db`, `list blocks`, `blocks`, `block info` and `block upload`. Before, it was 6, in some of them only at the last request, as if the PLC had refused the request. **After a `write` it does not say that nothing was written:** the error still has `outcome unknown`, so a script that tries again after 4 has to read the value back first.
- **A `write` that fails says what is known of the value:** nothing was written, a part of it can be written, or the outcome is unknown since a request was sent, and its answer did not come or cannot be used. Before, an answer that was cut or belonged to another request gave only `protocol failure`, while the PLC had the value, and a long value that was refused or interrupted after its first request had the text of one that was not written at all.
- **A second Ctrl-C or SIGTERM ends a command that hangs, with 130.** Before, a command with much output and a stdout that nobody reads, such as `pcap-decode`, or `pcap-decode` with a named pipe as its file on which nobody writes, ignored every signal, and only SIGKILL ended it. `serve` ends within 9 seconds after one signal, as before ([details](docs/exitcodes.md#a-second-signal)).
- **`pcap-decode` ends with 6 when the file ends just after the header of a packet.** Before, it ended with 0, as if the capture were whole. A file that ends in the middle of the data was an error already, and one that ends inside such a header is still taken as whole.
- **Ctrl-C just after a command has done its work** does not end it as if it had not. Before, the process could end by the signal without a word, also after a `write` that the PLC had confirmed.
- **A line end in the name of a file is written as `\x0a` in an error message,** in all commands. Before, such a name could put lines of its own on stderr.
- **The documents and the help of `generate marker`** say that a download can keep the old marker, and how to check it: see above.
- **`diagnostic` says why the CPU state is not known,** in `cpu_state_error` in JSON and in the text. Before, it was `UNKNOWN` without a reason. `cpu_state` stays a string and the exit code stays 0.
- **`diagnostic` shows the CPU state and the protection level also when the PLC refuses the diagnostic buffer:** in text before the error, and in JSON in `known`. Before, there was only the error. The exit code is that of the error, as before.
- **A wrong limit in the notes of v0.17.0:** a fault of a scenario for an area that the project does not have does happen. A client that asks for that area gets the fault in place of the code `0x0A`, and it counts for `after` and `times`. Only the text was wrong, and `serve` is the same.

### Known limitations

- **Windows:** `taskkill` without `/F` does not end a `serve` without a window of its own, and with `/F` it ends at once, with exit 1 and maybe without its last lines. Ctrl-C and Ctrl-Break end it with 0 ([all cases](docs/commands.md#the-end-of-serve-on-windows)).

### Tests

- **Windows, amd64 and arm64, now in CI:** the unit tests, and the end-to-end tests with `s7commctl.exe`: Ctrl-C, Ctrl-Break, `taskkill` with and without `/F`, a stdout that is closed or blocked, a stderr that is blocked, the exit codes, and that no process is left. **v0.17.0 was built for Windows and was not tested there,** which its notes do not say. Nothing had to be changed in s7commctl for Windows.
- **python-snap7 3.9.1 and Snap7 (1.4.3) as clients of `serve` in the image, now in CI,** on amd64 and arm64: they read values that change together, write one and read it back, get a write refused that the scenario refuses, and are served again after an ended connection. For v0.17.0 python-snap7 was tried by hand. Both were written by others than go-s7comm, and are not fully independent of each other: the API of python-snap7 follows that of Snap7. This shows that clients of others work with the simulator, and nothing about a real controller.
- A stdout that takes nothing any more, on each system.
- `compare marker` and generated code are asked about the same simulated controller for each answer that there is, and have to agree.

---

## v0.17.0

**Date:** 2027-01-01
**Previous release:** v0.16.0

A simulated controller from a TIA Portal project: `serve`, to test a client without a PLC. Built on go-s7comm v0.31.0 (was v0.30.0; go-s7comm RELEASE.md, v0.31.0).

**`serve` is a simulator and no PLC.** It runs no PLC program, has no timing of a CPU, and is not PLCSIM. It was compared with no physical controller. A client that works with it fits the export, and that is no evidence that it works with a real controller.

### Added

- **`serve`** (experimental) makes a simulated controller from the files that TIA Portal exports: the data blocks with standard access and a number, their start values, and the areas of the PLC tags. Clients of classic S7comm can read and write it. What it does not have of the project is a line on stderr, with the reason, and the first line of the output says how many of the data blocks are there.
  - `--scenario` changes values over time, and lets things go wrong: refused, late and lost answers, ended connections, a simulated restart.
  - A start value that is not understood stops it, with a list of all of them. `--zero-unknown` goes on with zeros.
  - It listens on the loopback address. On another one it starts only with `--allow-client` for each client, or with `--insecure-allow-any-client`. Classic S7comm has no authentication, and an IP address is only what the network says.
  - It has no `--dangerous`, because it connects to no PLC: what its clients write is the memory of the command. `write` needs that flag as before, also when it writes to a simulator.
  - `--check` waits until something accepts a TCP connection, for example as a health check. It does not know who that is: EXAMPLES.md has a script for a CI job that takes the address from its own `serve`.
  - SIGINT and SIGTERM end it with exit 0. It ends within 9 seconds also when something hangs: with exit 10 when stdout does not take the last lines or the simulated controller does not end. No exit code is new.
- EXAMPLES.md has a table of contents.

### Changed

These come with go-s7comm v0.31.0 and concern `project` and `generate`, which are experimental.

- **Know-how protection counts with every value but `false`.** An export in XML with an attribute `IsKnowHowProtected` that has another value, such as `1`, or none gives its data block no offsets now, and no code. Before, only `true` counted. `generate go --writable` refused such a data block before too.
- **A data block that is an array of a structure** counts for the limit of 32 levels of types and structures. A project with one level too many ends with exit 3 in `project` and `generate`, where it was accepted before.
- **The value of `Policy` in generated code** is another one for an export in which `IsWriteProtectedInAS` or `IsOnlyStoredInLoadMemory` is empty, or a start value names a constant and has no value. Generate the code again.
- **The reason why a data block has no offsets** names the type that the member is in, where it named the data block. So a comment in generated code can differ, and `project validate` and `inspect` show it.

### Fixed

- **An error is printed once, as `Error: ...`,** and without control characters, for every command. Before, it was there twice, and the first time as it was: the name of a file could change the terminal. Exit codes are the same. After an unknown command there is no line `Run 's7commctl --help' for usage.` any more.
- **Offsets of large arrays in the binary for 32 bits** (linux-armv7), v0.15.0 to v0.16.0. An array of more than one dimension could get a size that is far too small, and the values after it wrong offsets, in `project` and in generated code. Such a data block has no offsets now, as in the other binaries. If you used `generate go` with that binary, generate the code again.
- **A start value in XML that names a constant and has no value** is an issue now, so `project validate` can have a finding more. It was taken for no start value.
- **`generate go` is faster** for a project with many data blocks or deep types, and takes less memory. go-s7comm measured 4,000 small data blocks: 4.8 s before, 0.16 s now.

### Known limitations

- **A write of generated code works only with a simulated S7-300.** It compares the length of the data block first, and no S7-400, S7-1200 or S7-1500 is recorded telling it, so the simulated ones refuse, and nothing is sent. Other writes work.
- A write that was done is not in the output of `serve`.
- The time zero of a scenario is near to the line `Listening`, and not exactly then.
- A fault for an area that the project does not have is accepted, and never happens.

### Tests

- From an export to a simulated controller, with the binary: a program with generated code reads two values that change together, gets one refused write and does another one, and SIGTERM ends it with exit 0. With the manifest of an S7-300 the write of generated code is done.
- A stdout that nobody reads any more, a stderr that takes nothing, a signal before it listens, and the script for CI in EXAMPLES.md, with the binary.
- python-snap7 read changing values from it and wrote one, by hand and not in CI.

---

## v0.16.0

**Date:** 2026-12-31
**Previous release:** v0.15.0

Go code from a TIA Portal project: `generate go` and `generate marker`. Built on go-s7comm v0.30.0 (was v0.28.0; go-s7comm RELEASE.md, v0.29.0 and v0.30.0).

**Code that writes is experimental. It was tried with simulators and with no controller, and it is not for production.** It is no safety function and replaces no interlock. Nothing of it is there without `--writable`.

### Added

- **`generate go`** (experimental) writes a Go file for go-s7comm from the files that TIA Portal exports, offline: a structure for each data block and type, and a typed name for each data block, member and tag with a known place. `--name` takes a part, `--rename` settles two names that become one in Go, and `--package` names the package. A data block, type or tag that cannot be read is a line on stderr and a comment in the code; the parts of the export that are none of these are counted. The same files and flags give the same code. A file that it wrote is replaced, and any other only with `--overwrite`.
- **`generate go --writable`** (experimental) names single values that the code can also write. The project has to permit it in an export in XML, a manifest has to verify the offsets, and the data block has to end with a marker. No flag gets around that, and the program has to permit each write.
- **`generate marker`** shows the start values of that marker, which a person enters in TIA Portal.
- **`project` and `generate` know every data type of STEP 7 V20,** or say why one is not supported. A data block with an `IEC_TIMER` or another type of the controller has offsets now: what is inside that type is not documented and is left out, and the values around it can be read.
- **Named value types** (`.nvt`, S7-1500): taken from a directory, shown by `project inspect` (`named_types` in the JSON), and read by generated code as the type that they are made of. They follow the syntax that Siemens documents; no file of TIA Portal was at hand.
- Shell completion of `project` and `generate` completes the files that TIA Portal exports, and `.json` for `--manifest`.

### Changed

- **`project inspect`, `validate` and `diff` can have more issues for an export in XML.** go-s7comm reports everything in a data block or type that it does not know, by Siemens' own XML schemas. So `validate` can end with exit 1 for an export that had no finding before.

### Tests

- From an export to a running program: the end-to-end test makes the marker and the code with the binary, compares them with the kept ones, and runs a program with that code. It reads a test server, writes a permitted value, and is refused without permission and after a change of the marker. The end-to-end tests now run in CI.

---

## v0.15.0

**Date:** 2026-12-30
**Previous release:** v0.14.2

Values of 28 S7 data types in `read`, `write` and `record`, commands that read TIA Portal exports offline, and a fuller `profile`. Built on go-s7comm v0.28.0 (was v0.27.0; go-s7comm RELEASE.md, v0.28.0).

### Breaking

- **`read` and `record` refuse a `--type` that does not exist** with exit 2, before connecting. They took it for `raw` without saying so: `--type dnit` printed bytes. Who notices: a script with a mistyped `--type`. `write` refused it before too. Upper and lower case are the same, now in `record` as well.

### Added

- **`--type` takes 28 data types** and `raw`: `byte`, `word`, `dword`, `lword`, the signed and unsigned integers of 8 to 64 bits, `real`, `lreal`, `char`, `wchar`, `s5time`, `time`, `ltime`, `date`, `tod`, `ltod`, `dt`, `dtl`, `ldt`, `string`, `wstring` and `bool`. `write` takes what `read` shows, and refuses a value that the type cannot hold exactly; `real` and `lreal` take the nearest number. The README has a table of them. The formats are those of go-s7comm's package `model/codec`; no other implementation has checked those that go-s7comm's INTEROPERABILITY.md does not list.
- **`write --type wstring`** reads the maximum length that the PLC program declares, keeps it and refuses a longer value, as `--type string` does.
- **`project inspect`, `validate` and `diff`** read data blocks, types, tags and constants from the files that TIA Portal exports (`.db`, `.udt`, `.scl`, Openness XML), offline: the values of a block with their offsets, what was not understood, a comparison with the offsets that TIA Portal shows, and the differences between two exports, moved offsets included. They are built on go-s7comm's package `project`, which is experimental: their output can change in a minor release.
- **`profile`** also reads the CPU state, the protection level, the number of blocks of each type and the diagnostic buffer, and names each part that it could not read with the reason. In JSON: `cpu_state`, `protection_level`, `block_counts`, `diagnostic`, `errors`. All fields it had are there as before.

### Changed

- **`profile` asks for the number of blocks first**, and then only for the lists of the types that have any. Before, a PLC that refuses the list of a type without blocks was reported without block list support. A PLC that refuses the block counts now is. `identify` is there only when all of it was read, as before.
- `record --type byte`, `word` and `dword` have a value in `decoded`, which was null.

### Fixed

- **`read --type real --format json` printed nothing** when one of the values was NaN or infinite: JSON has no such numbers. They are now the strings `"NaN"`, `"+Inf"` and `"-Inf"`. `record --type real` wrote an empty line for such a sample.

### Known limitations

- **No test with a real controller.** The new types were written to and read back from Snap7 and python-snap7, which store bytes: that shows the transport, not the formats of the types.
- **`profile` depends on the block counts.** A PLC that answers block lists but refuses the counts is reported without block list support.
- **`project` is experimental**, as the library package under it. Offsets are computed unless a manifest confirms them, blocks with optimized access have none, and sources of an S7-300 or S7-400 need a manifest that names the CPU family.
- 64-bit integers are JSON numbers, which some parsers round. `raw_hex` is exact.

### Tests

- Every type from bytes to output and back, a fuzz target for that (`FuzzValues`), the `project` commands on exports written for the tests, and `profile` with refused parts.
- docsync v0.6.1 (was v0.4.0), which knows draft release notes.

---

## v0.14.2

**Date:** 2026-12-15
**Previous release:** v0.14.1

Third-party dependency update: spf13/pflag v1.0.10 → v1.1.0, the CLI's flag parser. Commands, flags, output on success and exit codes are unchanged; the help text and one kind of error message read differently.

### Changed

- **Help text.** pflag v1.1.0 shows a boolean flag with its explicit value syntax, `--quiet[=true|false]` (was `--quiet`), so the flag column of every command's help is wider. The flags parse as before: `--quiet`, `--quiet=true` and `--quiet=false`.
- **Invalid flag values.** A value that does not parse for a typed flag is reported in pflag's own words: `invalid argument "abc" for "--timeout" flag: must be an integer` (was `... strconv.ParseInt: parsing "abc": invalid syntax`). The exit code is unchanged.
- spf13/pflag v1.1.0 also fixes, among others, integer flag bounds on 32-bit platforms and count flags whose parse fails; none changes how s7commctl parses its flags (`make check`).
- go.yaml.in/yaml/v3, cpuguy83/go-md2man/v2 and gopkg.in/check.v1, listed as outdated by `go list -m -u all`, are requirements of cobra's own module that s7commctl does not build (`go mod why -m`: not needed by the main module); they are not in the binary and stay as cobra requires them.

---

## v0.14.1

**Date:** 2026-12-14
**Previous release:** v0.14.0

Built on go-s7comm v0.27.0 (was v0.26.0; go-s7comm RELEASE.md, v0.26.1 and v0.27.0). No command, flag, output or exit code changes.

### Changed

- go-s7comm v0.27.0 reports refusals at the bound of the handshakes from two goroutines of its `server` package, one for the `OnConnection` facts and one for the `Logger`'s lines, under policy 1.11 (OBS-R03). v0.26.1 moves to go-cotp v1.4.4, whose failed `Connect` closes the stream before clearing the handshake's deadline. s7commctl does not use the `server` package. Its `Connect` goes through a Dialer whose connections close promptly. Every request it sends is sent as with v0.26.0, with the same bytes.
- go-cotp v1.4.2 → v1.4.4 (indirect).
- Policy pin 1.11 (`.otfabric/policy.yaml`, AGENTS.md, the `policy-version` of docs.yml v1.11.2). Policies 1.10 and 1.11 ask nothing new of the `cli` profile.

---

## v0.14.0

**Date:** 2026-12-05
**Previous release:** v0.13.4

Built on go-s7comm v0.26.0 (was v0.25.0; go-s7comm RELEASE.md, v0.26.0). go-s7comm v0.26.0 fixes GHSA-683g-rqf7-2h4g in its `server` package, which s7commctl does not use. With `--source-addr` or `--proxy`, a request without a bound of its own now ends after the bound of connecting plus 100 ms. No exit code changes.

### Breaking

- **With `--source-addr` or `--proxy`, a request has a bound even when `--request-timeout` is `0`.** These flags give go-s7comm s7commctl's Dialer, and go-s7comm v0.26.0 runs the reads and writes of a Dialer's connection on goroutines of its own, waiting for each until the deadline set on it or, when none is set, the bound of connecting plus 100 ms. A request with `--request-timeout 0`, or with `--timeout 0` and no `--request-timeout`, now ends after `--timeout` (0: 5 s) plus 100 ms with exit 5 (timeout) and an error that ends in `did not return within 100ms of its bound: the connection is abandoned`, where before it waited for the answer until the connection failed or the command was interrupted. Without these flags nothing changes. Who notices: a script that sets `--request-timeout 0` with `--source-addr` or `--proxy` for a request that takes longer than `--timeout` (a long block upload); set `--request-timeout` above the longest request instead.

### Changed

- go-s7comm v0.26.0: a `write` given up after its request was sent (a timeout or a lost connection while waiting for the answer) keeps its exit code, and its error ends in `: outcome unknown: the write request was sent, its answer was not read`: the PLC may have carried it out. The errors s7commctl classifies into exit codes are matched with `errors.Is` and `errors.As` after the call returned, as before. The rest of v0.26.0 (the `Close` of a Dialer's connection that a `Connect` replaced, counted connections) concerns calls s7commctl does not make: it makes one `Connect` per client. Every request it sends is sent as with v0.25.0, with the same bytes. Applications that build s7commctl from source now get go-s7comm v0.26.0 or later.
- The help text of `--timeout` and `--request-timeout` names the bound with `--source-addr` or `--proxy` (docs/commands.md). README.md (Timeouts) and SECURITY.md (Limits) describe it.

### Correction to v0.13.4

v0.13.4 said that go-s7comm v0.24.1 dealt with GHSA-5fh9-xc3q-2gg6, and its release text called that advisory fixed in v0.24.1. The fix in v0.24.1 was incomplete: GHSA-683g-rqf7-2h4g (affected: go-s7comm v0.10.0 to v0.25.0) is fixed in go-s7comm v0.26.0, which this release requires. Both concern go-s7comm's `server` package, which s7commctl does not use.

### Tests

- `cmd/s7commctl/cmd_device_test.go`: `TestRequestTimeout_ZeroWithADialer` (`--timeout 300 --request-timeout 0` with `--source-addr`, and with `--proxy`, against a PLC that answers after 5 s: exit 5, the error matches `os.ErrDeadlineExceeded` and names the bound, the answer is not waited for). It fails on go-s7comm v0.25.0, which waits for the answer.

---

## v0.13.4

**Date:** 2026-12-05
**Previous release:** v0.13.3

Built on go-s7comm v0.25.0 (was v0.24.0; go-s7comm RELEASE.md, v0.24.1 and v0.25.0). No command, flag, output or exit code changes.

### Changed

- go-s7comm v0.25.0 counts the `Close` of a Dialer's connection that outlasts the bound of `WithTimeout` (`Client.AbandonedCloses`), and a client whose such `Close` has not returned installs no new session: `Connect` returns `ErrCloseInProgress`. s7commctl makes one `Connect` per client, before any other call, through a Dialer (TCP, or SOCKS5 when one is configured) whose connections close promptly, so it never meets that error. The rest of v0.25.0 (a bounded `Server.Close`, the server's listening line, panic values rendered by type) and v0.24.1 (GHSA-5fh9-xc3q-2gg6) change go-s7comm's `server` package, which s7commctl does not use. Every request it sends is sent as with v0.24.0, with the same bytes. Applications that build s7commctl from source now get go-s7comm v0.25.0 or later.

---

## v0.13.3

**Date:** 2026-12-04
**Previous release:** v0.13.2

Built on go-s7comm v0.24.0 (was v0.22.0; go-s7comm RELEASE.md, v0.23.0 and v0.24.0). No command, flag, output or exit code changes.

### Changed

- go-s7comm v0.24.0 dials, completes the COTP handshake and sets up the session of `Connect` without holding the call turn of the client, and takes the turn only to install the new session; operations issued during a replacing `Connect` use the previously established session. go-s7comm v0.23.0 changes `Server.Close` in its `server` package, which s7commctl does not use, makes the scan helpers (`Discover`, `ProbeRackSlots`, `CompareRead`) report failing application code as an error of its candidate, and closes a Dialer's connection outside the client's lock. s7commctl makes one `Connect` per command, before any other call, through its own SOCKS5 Dialer when one is configured, and never calls the client from two goroutines: every request it sends is sent as with v0.22.0, with the same bytes, and a failed or interrupted connect gives the same exit code (an ended context is still a timeout or an interruption). Applications that build s7commctl from source now get go-s7comm v0.24.0 or later.

---

## v0.13.2

**Date:** 2026-12-04
**Previous release:** v0.13.1

Built on go-s7comm v0.22.0 (was v0.19.0; go-s7comm RELEASE.md, v0.20.0 to v0.22.0). No command, flag, output or exit code changes.

### Changed

- go-s7comm v0.20.0 to v0.22.0 close GHSA-c3pm-gfjv-r3hx, GHSA-cm4v-7qhh-fghh and GHSA-c46f-c6pq-fv55 in its `server` package, which s7commctl does not use. On the client side, `Close` now ends a call waiting for its turn at once and the client's `Logger` runs after the call has given the turn back; s7commctl makes one call at a time on a connection, so every request it sends is sent as with v0.19.0, with the same bytes and the same errors. Applications that build s7commctl from source now get go-s7comm v0.22.0 or later.

---

## v0.13.1

**Date:** 2026-11-30
**Previous release:** v0.13.0

Built on go-s7comm v0.19.0 (was v0.18.0; go-s7comm RELEASE.md, v0.19.0). No command, flag, output or exit code changes.

### Changed

- go-s7comm v0.19.0 adds an admission decision, typed connection and request facts and hook refusals to its `server` package, and tables of allowed job functions and user data groups to its client (`client.WithAllowedJobs`, `client.WithAllowedUserdata`). s7commctl does not use package `server` and sets no allowed tables, so every request it sends is sent as with v0.18.0: the client sends the same bytes and gives the same errors.
- The release workflow uses otfabric/.github `go-binary-release.yml` v3.9.0, which refuses draft release notes.

---

## v0.13.0

**Date:** 2026-11-20
**Previous release:** v0.12.0

Built on go-s7comm v0.18.0 (was v0.17.1; go-s7comm RELEASE.md, v0.18.0). Timers and counters can now be read: on areas T and C, `--offset` and `--size` count elements, not bytes. No exit code changes.

### Breaking

- **Timers and counters are addressed by element.** On `--area T` and `--area C`, `read`, `write`, `record`, `compare read` and `scan read-ranges` send transport size TIMER (`0x1D`) or COUNTER (`0x1C`) with `--offset` (and `--start` / `--end`) as the timer or counter number and `--size` (and `--probe-size`) as the number of elements, two bytes each: `read --area T --offset 5 --size 2` reads T5 and T6 and prints four bytes. Before, they sent BYTE with a byte offset, which CPUs refuse on these areas, so such reads failed. Who notices: a script that read T or C with a byte offset or a byte count; it now gets the elements of that number, and twice as many bytes as `--size`.

### Changed

- `write --area T` or `--area C` takes a value of whole elements (an even number of bytes) and refuses `--bit`, `--type bool` and `--type string` with a usage error (exit 2) before connecting. CPUs refuse writes to timers and counters with an item return code.
- The help text of `--offset`, `--size`, `--start`, `--end` and `--probe-size` names the element addressing of T and C (docs/commands.md). README.md and PROTOCOL.md (4.7) describe it.

### Tests

- `cmd/s7commctl/timers_test.go`: reads of T and C by element against the fake PLC (number, count, the bytes printed), a write to C by element with transport size COUNTER, and the usage errors. The fake PLC decodes timer and counter items by element and answers them as an OCTET STRING.

---

## v0.12.0

**Date:** 2026-11-16
**Previous release:** v0.11.0

`--request-timeout` sets the bound for each request apart from the bound for connecting. A run without it behaves as in v0.11.0.

### Added

- `--request-timeout` (milliseconds, `S7COMMCTL_REQUEST_TIMEOUT`) on `identify`, `read`, `write`, `blocks`, `list blocks`, `list db`, `block info`, `block upload`, `diagnostic`, `fingerprint`, `scan read-ranges`, `record` and `profile`: the bound for each request after connecting (sending one request and receiving its answer), through go-s7comm's `WithRequestTimeout`. `--timeout` keeps bounding connecting.
  - Not set (the default): each request is bounded by `--timeout`, as in v0.11.0, and by nothing when `--timeout` is 0 or negative.
  - `0`: no bound per request, while `--timeout` still bounds connecting. `--timeout 2000 --request-timeout 0` gives a connecting bound other than 5 s without a bound per request, which v0.11.0 had no setting for.
  - Above 0: that bound for each request, whatever `--timeout` is, so a PLC that is slow to answer can get a longer bound than connecting.
  - Negative: a usage error before connecting, exit 2 with `request-timeout must be >= 0 (0: no bound per request), got N`. A value above 9223372036854 (the largest number of milliseconds a duration holds) is refused the same way.
  - A request that ends at `--request-timeout` gives the exit code and the error of one that ends at `--timeout`: exit 5 with `<operation> failed: …` ending in `context deadline exceeded`; a read reports status `timeout`, and `record` counts a failed sample.
  - `profile` keeps its bound of twice `--timeout` (0: 10 s) on the whole run, and that bound applies to its requests too: a larger `--request-timeout` does not lengthen the run.
  - `scan read-ranges` keeps bounding each probe read by `--timeout` (0: 5 s) as well; the earlier of the two ends a probe read.
  - `discover`, `probe rackslot` and `compare read` have no `--request-timeout`: they keep their own `--timeout`, per host, attempt or candidate.

### Changed

- The help text of `--timeout` names `--request-timeout` (docs/commands.md). README.md (Timeouts, environment variables), docs/exitcodes.md (codes 2 and 5) and SECURITY.md (Limits) describe the new flag. No exit code changes.

---

## v0.11.0

**Date:** 2026-11-16
**Previous release:** v0.10.2

No command or flag is added. `--timeout` bounds each request as well as connecting.

### Breaking

- `--timeout` (default 5000 ms, `S7COMMCTL_TIMEOUT`) bounds each request after connecting, not only connecting: sending one request and receiving its answer, through go-s7comm's `WithRequestTimeout`. It applies to `identify`, `read`, `write`, `blocks`, `list blocks`, `list db`, `block info`, `block upload`, `diagnostic`, `fingerprint`, `scan read-ranges`, `record` and to identify and the block list of `profile`. A command of several requests bounds each of them; the pauses of `--rate-limit-ms` are not requests.

  Who notices: a run against a PLC, or a path to it, that takes longer than `--timeout` to answer one request. Before, the command waited for the answer and reported its result; now it ends at the timeout, and the timeout ends the connection:
  - `identify`, `write`, `blocks`, `list blocks`, `list db`, `block info`, `block upload`, `diagnostic` while it reads the diagnostic buffer, and `fingerprint` during identify: exit 5 with `<operation> failed: …` ending in `context deadline exceeded`, the code and the error of a timeout while connecting. A `write` was sent before its answer was due, so the PLC may have carried it out.
  - `read`: status `timeout` (`"status": "timeout"` in JSON), exit 0, or 1 with `--strict-read`, as for any failed read.
  - `record`: the sample fails with `timeout`. Nothing reconnects, so the next samples fail with `transport-error`, and `record` stops after `--max-failures` consecutive failures (default 5) with exit 4, or with 5 when it stops on the timed-out sample (`--max-failures 1`).
  - A later request of `fingerprint` or `diagnostic` (protection level, CPU state, the read and block list probes of `fingerprint`), and identify or the block list of `profile`: reported as failed, with exit 0, as when the PLC refuses it (protection `unknown` with `protection_error`, `cpu_state` `UNKNOWN`, `Identify support: no`); the requests after it fail as well.
  - `scan read-ranges` bounded each probe read by `--timeout` before; it does not change. `discover`, `probe rackslot` and `compare read` keep their own `--timeout`, unchanged.

  To keep the old handling: `--timeout 0` (or `S7COMMCTL_TIMEOUT=0`) sets no bound per request, as before, and keeps 5 s for connecting, the bound that `--timeout 0` gave before; a negative value does the same, as before. Or a `--timeout` larger than the slowest answer, which also bounds connecting by that value. There is no setting for a connecting bound other than 5 s without a bound per request.

### Changed

- Built on go-s7comm v0.17.1 (was v0.17.0) (go-s7comm RELEASE.md, v0.17.1). s7commctl closes the client only after its calls have returned, so its output does not change.
- The help text of `--timeout` says what it bounds (docs/commands.md). README.md has a Timeouts section; docs/exitcodes.md lists the change; SECURITY.md lists the wait for an answer under Limits.

---

## v0.10.2

**Date:** 2026-11-16
**Previous release:** v0.10.1

No command or flag is added or changed.

### Changed

- Built on go-s7comm v0.17.0 (was v0.16.5) (go-s7comm RELEASE.md, v0.17.0). Its `### Breaking` entries concern a `Close` called while another call is in flight, and a call that waits for its turn behind another; s7commctl closes its client only after its calls have returned and makes one call at a time, so nothing changes in its output or exit status. The new `WithRequestTimeout` is not used yet.

---

## v0.10.1

**Date:** 2026-11-16
**Previous release:** v0.10.0

No command or flag is added or changed.

### Changed

- Built on go-s7comm v0.16.5 (was v0.16.4), go-cotp v1.4.2 (was v1.4.1) and go-tpkt v1.2.2 (was v1.2.1) (go-s7comm RELEASE.md, v0.16.5; go-cotp RELEASE.md, v1.4.2; go-tpkt RELEASE.md, v1.2.2). For the tool this means fewer allocations per COTP data segment and TPKT packet (a segment of at most 8192 octets and a packet of at most 8196 octets reuse the buffer of the previous one, and a TSDU of one segment is returned without a copy); nothing changes on the wire or in the output.
- CI: the documentation check runs docsync v0.4.0 (was v0.3.x).

---

## v0.10.0

**Date:** 2026-11-15
**Previous release:** v0.9.0

### Summary

Four behaviour changes that a script can see: `write --type bool` requires `--bit`; `write --type string` reads the STRING's declared maximum first and refuses a value that does not fit; `sniff` and `replay` listen on 127.0.0.1 by default; `record` counts failed samples, exits 1 when one failed and stops when the connection is lost. Each is listed under Breaking with what a script sees now and how to keep the old handling. JSON and JSONL output are unchanged.

### Breaking

- `write --type bool` without `--bit` is a usage error: exit 2 with `--type bool requires --bit 0-7, the bit of the byte at --offset to write; --type raw writes a whole byte`, before the prompt and before connecting, so nothing is sent. Before, it wrote the whole byte at `--offset` (`0x01` or `0x00`) with exit 0, and v0.9.0 printed a warning on stderr; that warning is gone. To keep the old handling: no flag restores it. `--type raw --value 01` (or `00`) writes the same whole byte; there is no `--type byte`, `--type raw` is the type that writes bytes.
- `write --type string` reads byte 0 of the STRING at `--offset`, the maximum length the PLC program declares, before it writes (one Read Var of one octet, after the prompt):
  - A value longer than that maximum: exit 2 with `the value has N octets and the STRING at DB1.DBB4 holds at most M (its byte 0); nothing was written`; no Write Var is sent. Before, the write went ahead and overwrote the bytes after the STRING.
  - A value longer than 254 octets: exit 2 with `the value has N octets; an S7 STRING holds at most 254`, before the prompt and before connecting. Before, it was cut to 254 octets with exit 0.
  - When byte 0 cannot be read, the write stops with `write failed: read the maximum length of the STRING at …` and the read's exit code (4 when the connection is lost, 5 on a timeout, 6 when the PLC refuses it); no Write Var is sent.
  - A value that fits is written as in v0.9.0: current length and characters from `--offset`+1, byte 0 unchanged, the same success line and JSON.

  To keep the old handling: no flag restores it. `--type raw --offset <offset+1> --value <length octet and characters in hex>` writes those octets without reading byte 0 and without a length check.
- `sniff` listens on `127.0.0.1:15102` and `replay` on `127.0.0.1:1102` by default (were `:15102` and `:1102`, every interface). The first stdout line names the new address (`sniff listening on 127.0.0.1:15102`), and a client on another host is refused. To keep the old handling: `--listen :15102` and `--listen :1102`, or `S7COMMCTL_SNIFF_LISTEN=:15102` and `S7COMMCTL_REPLAY_LISTEN=:1102`.
- `record` counts failed samples, those whose status is not `success`:
  - The summary reads `Recorded N samples (M failed) to <file>`, also when M is 0 (was `Recorded N samples to <file>`).
  - The command exits 1 when a sample failed, with `M of N samples failed; the last: <status> (<reason>)` on stderr (was 0).
  - Nothing reconnects. After `--max-failures` consecutive samples that failed with `transport-error` or `timeout` (default 5), `record` stops, prints the summary, says on stderr `record stopped: the connection to <ip> was lost (K consecutive samples failed; the last: …)` and exits 4 (`transport-error`) or 5 (`timeout`), the code of the last sample. Before, it went on writing failure lines until `--count` or an interrupt, and exited 0. A sample with another failed status (`rejected`, `short-read`, `empty-read`, `protocol-error`) counts as failed but not as a lost connection, and ends a run of consecutive ones.
  - An interrupt still ends `record` with 0 and no summary; the JSONL and hex lines are unchanged.

  To keep the old handling: `--max-failures 0` keeps `record` running after a lost connection. No flag restores exit 0 with failed samples or the old summary line; a script that accepted failed samples can treat exit 1 as a completed run (each line's `status` says which samples failed).

### Added

- `record --max-failures N` (`S7COMMCTL_MAX_FAILURES`): the number of consecutive samples failing with a transport error or timeout after which `record` stops; default 5, `0` never stops, a negative value is a usage error (exit 2) before connecting.

### Changed

- `write --help`: `--bit` is described as required with `--type bool`. `sniff --help` and `replay --help` name the loopback default and `--listen :PORT` for every interface.

### Documentation

- README: BOOL and STRING writes, `record` failures and `--max-failures`, the `sniff` and `replay` defaults, the safety model. SECURITY.md: writes, "Listeners" with the new defaults, "Limits" for STRING values and `record`. docs/exitcodes.md: the cases of this release. docs/commands.md: `record --max-failures`, `write --bit`, the `sniff` and `replay` defaults. docs/json-output.md: the STRING refusal. EXAMPLES.md: `record`, `sniff`, `replay`.

### Tests

- `write --type bool` without `--bit`, with `--force`, at the prompt and with an invalid value: exit 2, no prompt, no connection; `--type raw --value 01` writes the whole byte.
- `write --type string` against a simulated DB: boundary table of the declared maximum (0, 1, maximum − 1, maximum, maximum + 1, 253, 254, 255) with byte 0 unchanged and nothing written for a refused value; values of 255, 256 and 300 octets refused before the prompt and before connecting; byte 0 refused by the PLC, returned empty, and the connection closed on the read.
- `sniff` and `replay`: the default `--listen` is a loopback address, and `--help` says so.
- `record` against a fake PLC that closes the connection after one sample: the default stops after five failed samples with exit 4, `--max-failures` 1 and 3 stop earlier, 0 runs to `--count` with exit 1; refused samples are counted without stopping; `--max-failures -1` is a usage error before connecting. The status-to-exit-code mapping (4, 5, 6) has a table test.

---

## v0.9.0

**Date:** 2026-11-15
**Previous release:** v0.8.4

### Summary

`write` gains `--bit` to write one BOOL, and `write --type string` leaves a STRING's maximum length unchanged. `fingerprint` and `diagnostic` report a protection level they could not read as unknown; text output of device-supplied strings escapes non-printable characters; `pcap-decode` decodes a capture packet by packet and ends each packet's TCP data where its IPv4 datagram ends; an interrupt ends a `--repeat` pause or a replay delay at once. Nothing is removed; JSON gains keys and, where noted, a null value.

### Added

- `write --bit 0-7`: with `--type bool`, writes only that bit of the byte at `--offset` (go-s7comm `WriteBit`, bit address offset·8+bit). The success line names the bit address, for example `DB1.DBX4.3` or `Q0.3`. `--bit` with another type or outside 0-7 is a usage error (exit 2) and nothing is sent. JSON: `request.bit`, and `result.written` is 1.
- `write --type bool` without `--bit` prints a warning on stderr that it writes the whole byte (all eight bits) and names `--bit`. The write itself is unchanged.
- `discover` prints a warning on stderr when `--cidr` holds publicly routable addresses, also with `--quiet`, and scans as before; `--no-exposure-warning` (`S7COMMCTL_NO_EXPOSURE_WARNING`) suppresses it.
- JSON: `result.protection_error` in `fingerprint` and `diagnostic`, null when the protection level was read.

### Changed

- The `write` confirmation prompt names what is written and where: length, type and value, the address, area, DB, offset (and bit), IP and port, and the rack and slot (or the TSAPs, or automatic detection). Before, it said only that the operation writes to PLC memory. `--dangerous`, `--force` and the answer `yes` are unchanged.
- The `write` success line labels a byte address as a byte: `DB1.DBB4`, `MB100`, `IB3`, `QB4` (was `DB1.DBX4`, `M100`, `I3`, `Q4`).
- An interrupt (SIGINT or SIGTERM) during the pause between `compare read` or `probe rackslot` runs (`--repeat`, `--interval-ms`) or during `replay --delay-ms` ends the command at once with exit 130. A `compare read` run cut short by an interrupt is no result: exit 130, where it exited 0 and printed that run. docs/exitcodes.md lists the cases.
- `record` connects before it opens its `--output` file, so an existing file is not emptied when the connection cannot be made.
- `pcap-decode` decodes each packet as it reads it: memory follows the largest packet rather than the size of the capture, and the frames before a damaged packet are printed before the error. Taking a frame from a stream no longer copies the rest of the stream.
- `sniff --help` and `replay --help` say that the default address listens on every interface without authentication.

### Fixed

- `write --type string` writes the STRING's current length (byte 1) and its characters from `--offset`+1, and leaves byte 0, the maximum length the PLC program declares, unchanged; before, byte 0 was overwritten with the value's length. The success line names the STRING, and `result.written` is the value's length plus one.
- `fingerprint` and `diagnostic`: a protection level that could not be read is reported as unknown (`null` in `protection` and `protection_level`, the reason in `protection_error`; `unknown` in table and text output, and `fingerprint` also on stderr), and `fingerprint` reports `write_likely_allowed: false`. Before, it was reported as "No Protection".
- `pcap-decode` takes a packet's TCP payload only up to the IPv4 total length, so Ethernet padding and trailers are not read as stream data; IP fragments and packets whose total length does not fit the captured data are skipped. A total length of 0 (segmentation offload) uses the captured length.
- `identify`, `fingerprint` and `profile` print non-printable characters and invalid UTF-8 in device-supplied strings as `\xNN` in text, table and `--quiet` output, and table cells are cut between characters. JSON output is unchanged.
- `sniff` and `replay` exit 130 when interrupted right after the client connects, before the first read (it could be 4).

### Documentation

- README: `write --bit`, BOOL and STRING writes, the prompt, the `discover` warning, the `sniff` and `replay` listeners, how `pcap-decode` reads a capture, the safety model. Corrected: the go-s7comm version note, the CI description, which commands print the JSON `error` envelope, and a reference to a requirements document that is not in the repository.
- SECURITY.md: new "Listeners" and "Limits" sections; the exposure warnings, the write prompt, device-supplied text and the protection level.
- docs/commands.md: `write --bit`, `discover --no-exposure-warning`, the `sniff` and `replay` descriptions. docs/json-output.md: `write` `bit` and `written`, `protection` and `protection_level` may be null, `protection_error`. docs/exitcodes.md: the interrupt cases of this release.

### Tests

- `write`: `--bit` on DB, Q, M and I sends one BIT item at offset·8+bit and no byte write; invalid `--bit` sends nothing; bool without `--bit` warns; a STRING write against a simulated DB keeps byte 0 for short, empty and long values; the prompt names target, value and connection for each connection mode.
- `fingerprint`, `diagnostic`: the protection SZL refused, without a record, with a short record and with a level the library does not know (0, 4), in JSON, table and text; levels 1 to 3 as before.
- Device-supplied strings with control characters, C1 bytes and invalid UTF-8 through `identify`, `fingerprint` and `profile` in every text format; `output.Printable` and table cells.
- `pcap-decode`: payload bounded by the IPv4 total length (table of lengths), fragments, a padded packet inside a split frame, frames before a damaged packet, allocation budgets for a capture of 128 maximal packets and for 32768 frames in one segment, the pending stream data after every packet size; `FuzzParseEthernetIPv4TCP` checks the payload against the datagram.
- Interrupts during the `compare read` and `probe rackslot` interval, during a `compare read` run and during the `replay` delay, with `testing/synctest` for the wait itself; the `sniff` and `replay` cancel tests wait for the accepted connection instead of sleeping, and cover an interrupt before the first read.
- `discover` with a public and a private range, with and without `--no-exposure-warning`; `validate.CIDRHasPublicIP` against `IsPublicIP` address by address; `record` leaves an existing output file unchanged when it cannot connect.

---

## v0.8.4

**Date:** 2026-11-15
**Previous release:** v0.8.3

No command or flag is added or changed.

### Changed

- Built on go-s7comm v0.16.4 (was v0.16.3) (go-s7comm RELEASE.md, v0.16.4). For the tool this means:
  - A command whose request times out ends its session; a command that makes several requests reports that it is not connected for the ones after it, where each of them failed with a reference mismatch before.
  - An answer longer than the PDU size the tool proposed, a block list of more than 65,536 entries and an upload of more than 8 MiB end the command with a protocol error.
  - A write to a device that negotiated an odd PDU size is sent in chunks of even length.

---

## v0.8.3

**Date:** 2026-11-14
**Previous release:** v0.8.2

No change to the command.

### Changed

- Built on go-s7comm v0.16.3 (was v0.16.2), go-cotp v1.4.1 (was v1.4.0) and go-tpkt v1.2.1 (was v1.2.0). go-tpkt v1.2.1 refuses a write count from the underlying writer that is negative or larger than what was asked; go-cotp v1.4.1 reads each TPDU of an open connection up to the negotiated TPDU size (go-cotp and go-tpkt RELEASE.md).

---

## v0.8.2

**Date:** 2026-11-14
**Previous release:** v0.8.1

No change to the command.

### Changed

- Built on go-s7comm v0.16.2 (was v0.16.1), go-cotp v1.4.0 (was v1.3.0) and go-tpkt v1.2.0 (was v1.1.0). go-cotp v1.3.1 holds a TSDU being reassembled in one buffer bounded by `MaxTSDULength`; v1.4.0 refuses a DC, ER, AK, EA or RJ with octets after its header and encoder values that do not fit their field (go-cotp RELEASE.md, v1.3.1 and v1.4.0).

---

## v0.8.1

**Date:** 2026-11-14
**Previous release:** v0.8.0

No change to commands or output.

### Changed

- Built on go-s7comm v0.16.1 (was v0.16.0). The client splits an answer into its parameter and data sections with `int` arithmetic; behaviour is the same.

---

## v0.8.0

**Date:** 2026-11-14
**Previous release:** v0.7.2

### Changed

- Built on go-s7comm v0.16.0 (was v0.15.2):
  - `scan read-ranges` bounds each probe by `--timeout` (default 5000 ms); before, a probe waited as long as the command ran.
  - A read whose chunk comes back short now stops there: `short-read` output holds only the bytes from the start address up to that chunk.
  - The client refuses transport messages longer than 65535 bytes.

---

## v0.7.2

**Date:** 2026-11-14
**Previous release:** v0.7.1

No change to commands or output.

### Changed

- Built on go-s7comm v0.15.2 (was v0.15.1), which is built on go-cotp v1.3.0. The client no longer fails the connection when the responding transport selector of the connection confirm differs from the called one (X.224 §13.3.4).
- CI: otfabric/engineering policy 1.6, the shared workflows v3.8.0, and one pull request workflow with a single required check.

---

## v0.7.1

**Date:** 2026-11-11
**Previous release:** v0.7.0

### Changed

- Built on go-s7comm v0.15.1. Its recorded traffic now includes a real S7-1200 (CPU 1214C, firmware V4.2): it refuses a write to a write-protected DB with item code `0x03`, "object access is not allowed" ([python-snap7#976](https://github.com/gijzelaerr/python-snap7/issues/976#issuecomment-6800464989)). `write` reports such a refusal as access refused and exits 6. No change in behaviour.

### Documentation

- docs/exitcodes.md: exit 6 names a write to a write-protected DB as an example.

### Tests

- `write` to a DB the PLC refuses with item code `0x03` exits 6, and its error says access was refused.

---

## v0.7.0

**Date:** 2026-11-09
**Previous release:** v0.6.1

### Summary

Two flags on every command that connects to a PLC set how the connection is opened: `--proxy` reaches a plant network through a SOCKS5 proxy such as an SSH jump host, and `--source-addr` picks the local interface. Built on go-s7comm v0.15.0, whose scan helpers take a dialer too, so the flags also cover `discover`, `probe rackslot`, `compare read` and `profile`.

### Added

- `--proxy socks5://host:port` (`S7COMMCTL_PROXY`): connect through a SOCKS5 proxy (RFC 1928, CONNECT, no authentication); `socks5h://` sends host names to the proxy. Proxy credentials, other schemes, a missing port or a path are usage errors (exit 2). A refusal by the proxy is a connection failure naming the proxy and its reply.
- `--source-addr <ip>` (`S7COMMCTL_SOURCE_ADDR`): connect from that local IP address; with `--proxy`, the connection to the proxy.
- Both on `identify`, `read`, `write`, `list`, `block`, `blocks`, `diagnostic`, `fingerprint`, `scan`, `record`, `probe rackslot`, `compare read`, `profile` and `discover`.

### Breaking changes

- `compare read`: `--timeout` now bounds each candidate's read as well as its connect (go-s7comm v0.15.0). A PLC that accepted setup and then went silent used to block the command indefinitely; it now times out. A PLC that answers more slowly than `--timeout` now times out too: raise `--timeout` for it.

### Changed

- go-s7comm v0.15.0 (was v0.12.0): `client.WithDialer` and the dialer of the scan helpers.

### Tests

- `internal/app/netdial`: flag validation, source address binding, SOCKS5 CONNECT for IPv4, IPv6 and host names (`socks5` and `socks5h`), every reply and handshake failure, a silent proxy against the deadline, cancel. A context that ends as the handshake finishes fails the dial on one path instead of a timing-dependent branch.
- `internal/socks5test`: the test proxy's listen failure; it is at 100 % coverage, as is `internal/app/netdial`.
- `cmd/s7commctl`: each connecting command through a test proxy to the fake PLC, `discover` over a whole range with the real `client.Discover` (the proxy forwards every CONNECT to the fake PLC), a refusing proxy, `--source-addr`, and invalid values as usage errors on every command.

---

## v0.6.1

**Date:** 2026-11-08
**Previous release:** v0.6.0

### Summary

Built on go-cotp v1.3.0, and release binaries are built with the latest Go 1.26 patch release.

### Changed

- Built on go-cotp v1.3.0 (was v1.2.0; an indirect dependency through go-s7comm). The COTP client no longer fails the handshake when the connection confirm's responding transport selector (0xC2) differs from the configured remote selector; X.224 §13.3.4 allows it to differ, and it is kept as the negotiated remote selector. go-cotp also adds the server option `ServerConfig.EchoSelectors`, off by default. `version` lists `go-cotp 1.3.0`.
- `go.mod` declares `go 1.26.0` (was `go 1.26`), as the other OT Fabric repositories do; the minimum Go version is unchanged. Release binaries are built with the latest Go 1.26 patch release (otfabric/.github release workflow v3.6.0); with this `go` line the earlier workflow would have built with exactly go1.26.0.

---

## v0.6.0

**Date:** 2026-11-07
**Previous release:** v0.5.0

### Summary

`version` prints one line, as every OT Fabric CLI does, or JSON with `--json`. Shell completion supports PowerShell, completes the formats each command accepts and `.pcap` files, and no longer offers file names for addresses and numbers.

### Added

- `version --json` (and `version` with `S7COMMCTL_FORMAT=json`): one object `{"name","version","tag","commit","built","libraries","go","platform"}`, every key present; `libraries` lists the OT Fabric libraries of the build (go-cotp, go-s7comm, go-tpkt) with their versions.
- `completion powershell`. `completion` refused it: its own command allowed only bash, zsh and fish.
- `--format` completes the formats its command lists (`discover`: json, table, text; `scan read-ranges`: json, table, spans; `record`: jsonl, hex; …), the union only where the usage lists none. `pcap-decode --file` completes `.pcap` files, `replay --script` and `record --output` any file; every other value flag (IP, port, TSAP, numbers) and argument completes nothing instead of file names.

### Changed

- `version` prints `s7commctl 0.6.0 (tag v0.6.0, commit <sha>, built <date>, go-cotp 1.2.0, go-s7comm 0.12.0, go-tpkt 1.1.0, go1.26.10, linux/amd64)` instead of `s7commctl version 0.6.0 (tag: v0.6.0, commit: <short sha>, built: <date>)`: no `version` word and colons, the full commit, the libraries, Go version and platform. A build without a tag leaves out the tag; a development build (a pseudo-version too) is `dev`, with the commit Go embeds (`-dirty` when modified). Scripts that read the old line should use `version --json`.
- `completion bash` writes the bash-completion v2 script (`GenBashCompletionV2`), which completes flag values with descriptions.
- `make build` injects the full commit SHA, and a version and tag only when HEAD is exactly on a tag (otherwise the binary reports `dev`).

---

## v0.5.0

**Date:** 2026-11-07
**Previous release:** v0.4.1

### Summary

Built on go-s7comm v0.12.0 (from v0.10.2). go-s7comm v0.11.0 fixed requests that real CPUs could not answer: until now `identify`, `fingerprint`, `diagnostic`, `profile`, `list blocks`, `blocks`, `block info` and `block upload` sent malformed or wrong user data and upload requests to a real S7-300/S7-400, and decoded SZL answers at wrong offsets. go-s7comm now sends, byte for byte, the requests of Snap7 and TIA Portal V13, and decodes the recorded answers of a CPU 315-2 PN/DP and an IM151-8 PN/DP CPU correctly ([go-s7comm testdata/captures](https://github.com/otfabric/go-s7comm/blob/main/testdata/captures/README.md)). No flag or exit code changes.

### Fixed (through go-s7comm)

- `identify`, `fingerprint`, `profile`: the SZL request lacked its method byte; fields are now read from SZL 0x0011/0x001C by record index. `module_name` is the module's name (e.g. `PLC_1`), `cpu_type` its module type (e.g. `CPU 315-2 PN/DP`), `fw_version` `Vx.y.z`.
- `diagnostic`: CPU state from the SZL 0x0424 mode, protection level from SZL 0x0232 index 4 (Siemens level 1 none, 2 write protected, 3 read/write protected), diagnostic entries from the 20-byte records: `event_class` is the event ID's high nibble, `priority` the priority class, `timestamp` the BCD time stamp.
- `list blocks`, `blocks`, `block info`: block functions instead of SZL 0x0111/0x0113; long lists are collected over several packets; block info carries the block number the CPU reports.
- `block upload`: the CPU's file name and 4-byte upload ID; segment lengths in bytes.

### Added

- `identify`: `module_type`, `system_name`, `plant_id`, `copyright` and `memory_card_serial` in JSON (string or null) and in the table. The one-line `text` format is unchanged.

### Changed

- Output values of `identify`, `diagnostic` and the block commands against a real CPU change, as they are now decoded correctly (see Fixed). Scripts that matched the earlier, wrongly decoded values need updating.

### Tests

- The test PLC answers in the format real CPUs use (user data responses, SZL records, block functions, upload IDs), taken from go-s7comm's recorded captures.

---

## v0.4.1

**Date:** 2026-11-07
**Previous release:** v0.4.0

### Summary

Built on go-s7comm v0.10.2 (from v0.9.0). No command, flag, output or exit code changes.

### Changed

- go-s7comm v0.9.0 → v0.10.2. The client now follows the Siemens length units for Read Var answers with data transport size DINTEGER, REAL or OCTET STRING (bytes, not bits) and treats an answer with a transport size that is not a data transport size as a protocol error. s7commctl's reads use BYTE and BIT only, so its results do not change. go-s7comm also gained an in-memory test server (package `server`), which s7commctl does not use.
- README: the go-s7comm version it names was out of date (v0.7.5).

---

## v0.4.0

**Date:** 2026-11-03
**Previous release:** v0.3.2

### Summary

Built on go-s7comm v0.9.0, which refuses addresses the S7ANY format cannot carry. **Before, `write --db 65537` wrote to DB 1** and an offset past byte 2097151 wrapped the same way; both are now refused before anything is sent. Go 1.26 is the minimum.

### Changed

- **Exit code:** an address or option go-s7comm refuses before sending (negative offset, DB above 65535, a range past the S7ANY limit, `scan --retries -1`, an inverted `probe` rack range) exits 2 (usage) instead of 6 (protocol). See docs/exitcodes.md.
- **`record`:** the output file is created with mode 0600 instead of 0644; recordings hold process values.
- **Go:** `go 1.26` (see `go.mod`); CI tests Go 1.26 and 1.27. `go fix` applied.

### Dependencies

- `go-s7comm` → v0.9.0, `go-cotp` → v1.2.0, `go-tpkt` → v1.1.0.

### Tests

- Read and write of a DB above 65535, an offset past the S7ANY range and a range ending past it exit 2 and send no write.
- Fuzz targets for TPKT frames read from a peer (`sniff`, `replay`) and for replay scripts.
- SAST (gosec, opengrep) at low severity and low confidence: 2 findings, 0 open (file mode and path of `record`, `replay`; `pcap-decode` paths cleaned the same way).

---

## v0.3.2

**Date:** 2026-10-31
**Previous release:** v0.3.1

### Changed

- Policy 1.2: build output in `bin/` and `release/`, a per-package coverage floor, and more tests and CI. No change in behaviour.
- Built on go-s7comm v0.8.1, go-cotp v1.1.1, go-tpkt v1.0.2.

---

## v0.3.1

**Date:** 2026-10-30
**Previous release:** v0.3.0

### Dependencies

- `go-s7comm` → v0.8.0: a short module ID reply no longer panics, and timeouts now cover S7 setup, so a silent device cannot block `connect`, `discover` or the rack and slot probe.

---

## v0.3.0

**Date:** 2026-10-30
**Previous release:** v0.2.9

### Summary

Exit codes converge on the organisation table (ADR-0006). **Scripts that test for exit 3 must change.**

| Case | Old | New |
|---|---|---|
| Probe found nothing, strict short read | 1 | 1 |
| Write aborted at the prompt | 1 | 2 |
| Unknown flag or command | 1 | 2 |
| Connection failure | 3 | 4 |
| Timeout | 3 | 5 |
| Operation failed on the PLC, protocol error | 3 | 6 |
| Request larger than the PDU | 3 | 3 |
| Permission refused by the operating system | 3 | 9 |
| Output file cannot be opened | 3 | 10 |
| Interrupted | killed by the signal | 130 |

### Changed

- SIGINT and SIGTERM cancel every command through a root context. `record` stops cleanly.

### Added

- `S7COMMCTL_OUTPUT_FORMAT` is accepted besides `S7COMMCTL_FORMAT`, the canonical name, which wins.

### Fixed

- `discover`: `--rack-min`, `--rack-max`, `--slot-min`, `--slot-max` and their environment variables had no effect, because the profile always overwrote them. A bound set explicitly now overrides `--profile`. The defaults shown in `--help` are now those of the `standard` profile, the range actually scanned. An empty or unaddressable range exits 2.
- `discover --quiet` prints nothing when nothing is found, instead of `No S7 devices found`.
- `fingerprint`: the CPU generation is read from the model number, so `CPU 315-2` gives 300 instead of 0, and order numbers such as `6ES7 315-...` count.
- `diagnostic` honours `--format JSON` in capitals on success.
- `sniff` and `replay` stop on SIGINT and SIGTERM with exit 130, while waiting for a client and while reading.
- `pcap-decode`: little-endian captures no longer fail with `unsupported pcap linktype 16777216`, because the byte-order cases were swapped.
- `pcap-decode`: packet lengths above 262144 are refused, instead of sizing an allocation of up to 4 GiB.
- `pcap-decode`: each TCP direction has its own reassembly buffer, so an interleaved response no longer corrupts a split frame.
- `pcap-decode`: a TPKT frame is checked for its version before its length, so noise cannot stall a direction.

---

## v0.2.9

**Date:** 2026-10-19  
**Previous release:** v0.2.8

### Summary

Dependency refresh: the S7 client library moves to **`go-s7comm` v0.7.5**. The README now matches `go.mod` and documents the connection-mode flags.

### Highlights

- **Dependency bump:** **`github.com/otfabric/go-s7comm`** `v0.7.3` → **`v0.7.5`**, which pulls **`go-cotp` v1.0.4** and **`go-tpkt` v1.0.1** (indirect). go-s7comm reports no S7 protocol or result-model changes in either release.
- **README:** requirements say Go 1.25+ as in `go.mod`, the stale local `replace` note is gone, and `--auto-rack-slot`, `--brute-rack-slot`, `--local-tsap` and `--remote-tsap` are documented with their precedence and environment variables.

### Toolchain

- **Go:** `go 1.25` (see `go.mod`).

### Upgrade notes

- None. Commands, flags, output and exit codes are unchanged.

---

## v0.2.8

**Date:** 2026-07-21  
**Previous release:** v0.2.7

### Summary

Open-source license hygiene and README badge standardization for public MIT release.

### Highlights

- **License:** Root **`LICENSE`** is the standard MIT text with **`Copyright (c) 2026 OT Fabric`** (replaces `LICENSE.txt`). First-party Go sources carry **`// SPDX-License-Identifier: MIT`**. README license section points at `./LICENSE`.
- **Badges:** README badge block normalized (Go version from `go.mod`, pkg.go.dev, MIT, CI, Codecov, latest release).

### Toolchain

- **Go:** `go 1.25` (see `go.mod`).

### Upgrade notes

- None for CLI users. Forks/docs that linked **`LICENSE.txt`** should use **`LICENSE`**.

---

## v0.2.7

**Date:** 2026-07-21  
**Previous release:** v0.2.6

### Summary

This release upgrades the S7 client library to **`go-s7comm` v0.7.3** and stops depending directly on **`go-cotp`** / **`go-tpkt`**. Offline frame tooling (`sniff`, `replay`, `pcap-decode`) now peels TPKT locally and inspects COTP TPDUs via `wire.InspectTPDU`.

### Highlights

- **Dependency bump:** Track **`github.com/otfabric/go-s7comm` v0.7.3**. `go-cotp` and `go-tpkt` remain available only as **indirect** dependencies through go-s7comm.
- **Frame inspection:** Replace `wire.InspectFrame` with local TPKT peel + `wire.InspectTPDU`. Text frame output reports **`tpdu=`** (TPDU length) instead of **`tpkt=`**.
- **Standalone builds:** Makefile sets **`GOWORK=off`** so `make check` / builds work when a parent-directory `go.work` does not include this module.

### Toolchain

- **Go:** `go 1.25` (see `go.mod`).

### Upgrade notes

- After pulling v0.2.7, run **`go mod tidy`**.
- Scripts that parse text frame lines should expect **`tpdu=`** instead of **`tpkt=`**.

---

## v0.2.6

**Date:** 2026-03-24  
**Previous release:** v0.2.5

### Summary

This release switches the S7 client library to the renamed module **`github.com/otfabric/go-s7comm`**, ships **Windows** binaries alongside Linux and macOS, and embeds **version metadata at link time** (no `version.txt`). Prebuilt archives follow the same naming pattern as before, with `.zip` files for Windows.

### Highlights

- **Dependency rename:** All imports and `go.mod` now use **`github.com/otfabric/go-s7comm`** instead of **`github.com/otfabric/s7comm`**. The API is unchanged for consumers of the CLI binary; anyone building or forking the repo should run `go mod tidy` and update any local `replace` directives to point at the new module path. This release tracks **`go-s7comm` v0.6.3**.
- **Windows artifacts:** GitHub releases include Windows ZIPs (for example `s7commctl-0.2.6-windows-amd64.zip` and `s7commctl-0.2.6-windows-arm64.zip`), each containing the corresponding `s7commctl-0.2.6-windows-*.exe`, in addition to the existing Linux and Darwin `.tar.gz` bundles.
- **Version command / builds:** Binaries are built with **`-s -w`** and **`-X main.version=… -X main.tag=… -X main.commit=… -X main.buildDate=…`**, matching the shared release workflow. `s7commctl version` reports **version**, **commit**, and **build date**, and includes the **git tag** when the build is exactly on a tag. **`version.txt` is removed**; local **`Makefile`** derives **`VERSION`** / **`TAG`** from git for `make build`, `make run`, and `make release-all`.

### Toolchain

- **Go:** `go 1.25` (see `go.mod`).

### Upgrade notes

- After pulling v0.2.6, run **`go mod tidy`** so indirect dependencies resolve against **`go-s7comm`**.
- If you had a `replace` for `github.com/otfabric/s7comm`, retarget it to **`github.com/otfabric/go-s7comm`** (or drop it if you only consume released versions).

---
