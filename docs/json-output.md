# JSON output

The contract of `--format json` and `--format jsonl`. Field names and shapes are a public contract for scripts: a change is called out in RELEASE.md. Keys are snake_case, except in the frame events below. The values of `status` come from go-s7comm. Exit codes: [exitcodes.md](exitcodes.md).

`S7COMMCTL_FORMAT` sets the default of `--format`. `--quiet` overrides the format on the commands that have it: it prints a bare value or nothing. The `error` of `diagnostic` and `list blocks` is printed all the same.

## Envelope

Commands that talk to one PLC print one indented object on stdout:

| Key | Content |
|---|---|
| `target` | `ip` and `port`; `scan read-ranges` adds `rack` and `slot`, and `compare marker` [the way that was used](#compare-marker) |
| `request` | What was asked for: the connection fields below plus the command's own |
| `result` | The outcome, per command below. `scan read-ranges` has `summary` and `spans` instead |
| `error` | Only from `diagnostic` and `list blocks` when they fail: `{"code": "runtime", "message": "..."}`, in place of `result`. The process still exits with the code of the failure |
| `known` | Only beside `error`, from `diagnostic` when it could not read the diagnostic buffer: what it read besides that, [below](#diagnostic) |

Other failures print a message on stderr and nothing on stdout. Exception: once connected, `read` prints its result for a failed read too and reports the outcome in `result.status`; with `--strict-read` it also exits non-zero, with `--quiet` too. After an interrupt it prints nothing.

### Connection fields

`request` has `connection_mode` and:

| `connection_mode` | Other keys |
|---|---|
| `rack_slot` | `rack`, `slot` |
| `auto_rack_slot` | `rack`, `slot` (the configured values) |
| `explicit_tsap` | `local_tsap`, `remote_tsap` |

`read` nests them under `request.connection`. `probe`, `compare read`, `profile` and `scan read-ranges` do not print them.

## Commands

### `read`

`request.address`: `area`, `offset`, `size`, and `db` for the DB area.

`result`:

| Key | Type | Meaning |
|---|---|---|
| `status` | string | `success`, `short-read`, `empty-read`, `rejected`, `timeout`, `transport-error`, `protocol-error`, `inconclusive` |
| `status_detail` | string | `status`, then ` — ` and `message` when there is one. For people |
| `requested_length`, `returned_length` | number | Octets |
| `raw_hex` | string | The data, `""` when there is none |
| `warnings` | array of strings | Never null |
| `message` | string | Omitted when empty |
| `decoded` | array | One value per element with `--type` other than `raw`. `bool` gives at most 64 values, `string` and `wstring` one. Numbers for the integer and float types, strings for the characters, times and dates (README, [Read memory](../README.md#7-read-memory)). `null` for bytes that are no value of the type, `"NaN"`, `"+Inf"` or `"-Inf"` for a float without a number. `lword`, `lint` and `ulint` can be larger than 2^53: read them with a parser that keeps 64-bit integers, or take `raw_hex` |

### `write`

`request`: connection fields, `area`, `db`, `offset` (as given), `bit` (only with `--bit`), `value` (the first 128 characters, followed by `...` and then `value_truncated: true`).

`result`: `ok` (true), `written`: the octets written, or 1 for a bit write (`--type bool --bit N`). For `--type string` they are the STRING's current-length byte and its characters, written from `offset`+1, so `written` is the value's length plus one; byte 0, the STRING's maximum length, is read before the write and not written. For `--type wstring` it is the same with words: `offset`+2, and two octets for each character and for the length. A value longer than that maximum or than 254 octets is refused (exit 2) and nothing is printed on stdout.

### `identify`

`result`: `order_number`, `serial_number`, `module_name`, `cpu_type`, `fw_version`, `module_type`, `system_name`, `plant_id`, `copyright`, `memory_card_serial`. Each is a string, or null when the PLC did not report it. They come from SZL 0x0011 (order number; firmware `Vx.y.z` from index 7) and SZL 0x001C by index: 1 `system_name`, 2 `module_name`, 3 `plant_id`, 4 `copyright`, 5 `serial_number`, 7 `module_type` (and `cpu_type` when it names a CPU), 8 `memory_card_serial`.

### `fingerprint`

`result`: `cpu_type`, `order_number`, `firmware_ver`, `module_name` (string or null); `cpu_generation`, `accepted_tsap` (string); `protection` (string, or null when the protection level could not be read); `protection_error` (string: why it could not be read; null when it was read); `pdu_size`, `max_amq_calling`, `max_amq_called`, `detected_rack`, `detected_slot` (number); `supports_read`, `write_likely_allowed`, `supports_szl`, `upload_probe_ok`, `supports_pi` (boolean). `accepted_tsap` is the remote TSAP in decimal. `supports_szl` is true whenever the command got this far, and `supports_pi` is not probed and stays false. `supports_read` is whether one read, of MB0, was answered. `write_likely_allowed` is true only when the protection level was read and is "No Protection"; an unknown level gives false. It is false too when the CPU answered that read with the error that it is not allowed (item code `0x03`, or an error for the whole request such as `0x8104`, as without PUT/GET permission). `supports_read` can also be false because the CPU has no such address, or because no answer came: that says nothing about a write, and `write_likely_allowed` can be true then. **It is concluded from these and nothing else,** and no write is tried: PUT/GET permission, optimized access and write-protected data blocks are not considered, so it can be true where every write is refused.

### `diagnostic`

`result`: `cpu_state` (string, `UNKNOWN` also when it could not be read), `cpu_state_error` (string: why the CPU state could not be read; null when it was read), `protection_level` (string, or null when it could not be read), `protection_error` (string: why the protection level could not be read; null when it was read), `diagnostic` with `total_count` and `entries`. An entry has `timestamp` and `description` (string or null), and `event_id`, `event_class` (the high nibble of the event ID, e.g. 4 for mode transitions), `priority` (priority class), `info1`, `info2` (numbers). `timestamp` is the entry's BCD time stamp as hex digits.

When the diagnostic buffer cannot be read, there is an `error`, no `result`, and `known` with the same `cpu_state`, `cpu_state_error`, `protection_level` and `protection_error`. A failed connection gives an `error` alone, and so does an interrupt.

### `list blocks`, `blocks`

The exception to the envelope: on success an **array** of blocks, with `type`, `language` (strings); `number`, `flags`, `load_memory`, `local_data`, `mc7_size`, `sbb_length`, `check_sum` (numbers); `author`, `family`, `name`, `version` (string or null). `[]` when there are none. A failure is the `error` envelope, with `block_type` in `request`.

### `block info`

`request`: connection fields, `type`, `number`. `result`: `type`, `number`, `load_memory`, `local_data`, `mc7_size`.

### `block upload`

`request`: connection fields, `type`, `number`. `result`: `type`, `number`, `size` (octets), `hex`.

### `discover`

The other exception to the envelope: an **array** with one object per S7 device found: `ip`, `port`, `is_s7`, `rack`, `slot`, `pdu_size`, `tsap`, and `error` and `abandoned_reason` when they are set.

### `probe rackslot`

`request`: `rack_min`, `rack_max`, `slot_min`, `slot_max`, `strict`, `confirm`.

`result`:

| Key | Meaning |
|---|---|
| `candidates` | Every attempt |
| `valid` | The ones that count as valid, same shape |
| `setup_accepted`, `confirmed_by_query`, `tcp_only`, `flaky` | Counts |
| `repeat_runs`, `results_varied` | Only with more than one run. The rest of `result` describes the first |

A candidate has `rack`, `slot`, `stage`, `status`, `pdu_size`, `confirmed_by`, `confidence`, `error`; empty strings where nothing applies. With `--strict`, `status` shows `setup-ok` for `setup-only` and `valid-connect`, and `query-confirmed` for `valid-query`.

### `profile`

`request` is `{}`. `result`:

| Key | Type |
|---|---|
| `setup_support`, `rack_slot_confirmed`, `identify_transport_ok`, `identify_fields_found`, `block_list_support` | boolean |
| `recommended_rack`, `recommended_slot` | number, only when a rack and slot were found |
| `identify` | `cpu_type`, `order`, `module_name` (string or null), only when identify returned something |
| `block_count` | number, only when `block_list_support` is true |
| `cpu_state`, `protection_level` | string, or null when it was not read (since v0.15.0, as the next three) |
| `block_counts` | object: the number of blocks by type (`OB`, `DB`, `SDB`, `FC`, `SFC`, `FB`, `SFB`), or null |
| `diagnostic` | `total_count` and `entries` as in [`diagnostic`](#diagnostic), or null |
| `errors` | object: for each part that was not read, or not completely, why: `connect`, `identity`, `state`, `protection`, `block-counts`, `blocks`, `diagnostics`. `{}` when all was read |

### `project inspect`

`request`: `paths`. `result`:

| Key | Type |
|---|---|
| `sources` | array: `name`, `format` (`tia-source`, `openness-xml`), `tool`, `sha256` (strings), `size` (number) |
| `types` | array: `name`, `comment`, `members` |
| `named_types` | array of the named value types of an S7-1500: `name`, `of` (the type of the values), `default` (as written, or `""`), `values` (`name`, `value` as written) |
| `blocks` | array: `name`, `number` (null when it is not known), `access` (`standard`, `optimized`, `unspecified`), `of` (the type a block is declared of, or null), `state` (`declared`, `computed`, `verified`), `size` and `digest` (null without a layout), `title`, `comment`, `notes` (issues), `members` |
| `tag_tables` | array: `name`, `tags` (`name`, `type`, `address`, `state`, `comment`), `constants` (`name`, `type`, `value`, `comment`) |
| `issues` | array of what was not understood or left out: `source`, `line`, `in`, `member`, `reason`, `text` |

A member has `name`, `type`, `start`, `comment` and, for a structure, `members`. Arrays are never null, and texts that are not there are `""`.

With `--block`, `request` is `block`, and `result` is that block with `values` in place of `members`, and `truncated` (boolean: there are more than `--limit`). A value has `path`, `type`, `offset` (`"byte.bit"`) and `size` in bytes (both null without a layout), `start`, `start_from` (`block`, `declaration`, `type`, `none`, `unclear`) and `comment`.

### `project validate`

`request`: `paths`. `result`: `ok` (boolean), `sources`, `blocks` (the number of blocks that are `declared`, `computed` and `verified`), `findings` and `notes` (arrays of issues, as above; the `reason` of what does not fit the manifest is `manifest`).

### `project diff`

`request`: `old`, `new`. `result`: `same` (boolean) and `changes`, an array of `change` (`added`, `removed`, `changed`), `path`, `old` and `new`. A path is made of names and field names of go-s7comm's canonical form, such as `blocks/Motor/members/Speed/type/name`, with a name that has a `/` or `"` in quotation marks. Offsets are under `blocks/<name>/layout`. `old` and `new` are the values, of any type; null on the side that has none.

### `generate go`

Only with `--output` and a file: without it, stdout has the code. `request`: `paths`. `result`:

| Key | Type |
|---|---|
| `file`, `package` | string |
| `written` | boolean; false when the file had this code already |
| `values` | array of the names in the code: `name` (in the PLC), `go`, `state` (`computed`, `verified`, `given`), `writable` (boolean: this name writes the value) |
| `omitted` | array of the data blocks, types and tags that cannot be read: `name`, `reason` |
| `not_read` | array of the other parts of the files, such as instance data blocks and functions: issues, as in `project inspect` |

### `generate marker`

`request`: `paths`, `block`. `result`: `block`, `member` (`LayoutMarker`) and `start_values`, an array of five strings such as `"16#53374D02"`.

### `compare marker`

`target` is the way that was used, also when it came from the environment: `ip`, `port`, `proxy` (null without one), and `rack` and `slot`, or `local_tsap` and `remote_tsap` such as `"0x0100"` when these were given. With `--auto-rack-slot`, `rack` and `slot` are what was found, and those of `request` are not.

`request`: connection fields, `paths`, `blocks` (the names of the data blocks that were compared).

`result`: `verdict`, `not_compared` (the names of all other data blocks of the project, an empty array when there is none; they do not count in `verdict`) and `blocks`, an array with one object for each data block that was compared:

| Key | Meaning |
|---|---|
| `block`, `number` | Its name and number in the project |
| `verdict` | `equal`, `mismatch` or `insufficient evidence`. That of `result` is `mismatch` when one data block is, also when another one could not be read, and `equal` only when all are. With `mismatch` the exit code is 1 |
| `marker` | `equal`; `other`, `other-version` or `none` (a mismatch); `not-there`, `refused` or `not-read` (no evidence). `not-there` is also a data block that is shorter, and `not-read` also an answer with too few bytes |
| `length` | `equal`, `other` (a mismatch), or `unknown`: the controller did not tell it, or its answer can mean both |
| `marker_reason`, `length_reason` | Why it is not equal (string, for people), null when it is |
| `project_marker`, `controller_marker` | The five values, such as `"16#53374D02"`. `controller_marker` is null when it was not read |
| `project_length` | In bytes |

A marker that is equal in a data block whose length is not known: `select(.marker == "equal" and .length == "unknown")`. That is no sign of an old project.

### `compare read`

`request`: `area`, `db_number`, `offset`, `size`, `candidates` (array of `rack`, `slot`).

`result`: `rack_slot_insensitive` (boolean), `by_candidate`, and with `--repeat` above 1 `repeat_runs`, `data_stable_across_runs`, `stable_by_candidate`.

An entry of `by_candidate` has `rack`, `slot`, `status`, `returned_length`, `same_as_baseline` (`-` where it does not apply); `stable_across_runs`, `data_hex` and `message` when they apply.

### `scan read-ranges`

`request`: `area`, `start`, `end`, `step`, `probe_size`, and `db_number` for the DB area.

`summary`: `readable_count`, `empty_count`, `partial_count`, `failed_count`, `inconclusive_count`.

`spans`: `readable`, `empty`, `partial`, `failed`, `inconclusive`, each an array of `{"start", "end"}` with `status` when it is set. Arrays are never null.

## `jsonl` streams

One compact object per line.

### `record`

`jsonl` is its default format. `timestamp` (RFC 3339 in UTC), `sample` (number), `status`, `raw_hex`; `requested_length`, `returned_length` and `message` when there is a result; `decoded` with `--type` other than `raw`.

### Frame events: `sniff`, `replay`, `pcap-decode`

| Key | Meaning |
|---|---|
| `timestamp` | When the line was written, RFC 3339 in UTC. For `pcap-decode` not the capture time |
| `source` | The peer's address; for `pcap-decode` `srcip:port>dstip:port` |
| `summary` | The decoded frame, or null |
| `cotp_type` | `CR`, `CC`, `DR`, `DC`, `DT`, `ER`, `ED`, `AK`, `EA`, `RJ`, or `0xNN`; omitted without a summary |
| `error` | Omitted when there is none |

`summary` is go-s7comm's `wire.FrameSummary` as it marshals, so its keys are **not** snake_case: `TPDULength`, `COTPType`, `ROSCTR`, `Function`, `ParamLength`, `DataLength`, `ErrorClass`, `ErrorCode`, all numbers.

### `serve`

Every line has `timestamp` (RFC 3339 in UTC) and `event`. Keys that say nothing are left out, except in the first line:

| Key of the first line | Meaning |
|---|---|
| `event` | `Listening`: the port is open and the clock of the scenario runs |
| `timestamp` | Not before the time zero of the scenario: a test counts from here ([what it can rely on](commands.md#the-time-zero-of-a-scenario)) |
| `address` | Where it listens, with the port that it got |
| `simulated` | Always true: this is no PLC |
| `data_blocks` | How many a client can reach |
| `project_data_blocks` | How many the project has, with those that were not read, such as instance data blocks |
| `areas` | Those outside the data blocks that it has: `I`, `Q`, `M`, `T`, `C` |
| `omitted`, `limited`, `zeroed`, `assumed` | Arrays of `name` and `reason`, never null: what of the project is not there, also parts of the files that were not read (`name` is empty when the file gives none); what is there with less; start values that are zero because they are not understood (with `--zero-unknown`); data blocks of which the files do not say whether they are retentive |

| `event` | Is | Keys |
|---|---|---|
| `ConnectionOpened`, `ConnectionClosed`, `ConnectionRefused` | A client. One that only looks whether the port is open, as `--check` does, is refused too. Those that `serve` ends when it ends are `ConnectionClosed` too | `connection`, `remote`, `reason`; `count` when the line is for several |
| `ItemRefused` | An address that is not there, or a write to a protected data block. With `0x01 hardware fault`, a write that was not done because its connection ended first, as when `serve` ends with clients that write | `connection`, `remote`, `function`, `address`, `size` in bytes, `reason` |
| `RequestRefused` | A request that is not served: `not-served`, `malformed`, `too-large` or `no-data` | `connection`, `remote`, `function`, `reason` |
| `ClockStarted` | The clock of the scenario runs, also without a `--scenario`. It is there once, before every other event of the scenario. Its `timestamp` is when it was printed | `elapsed` (`0s`), `reason` |
| `FaultBegan`, `FaultHappened`, `FaultEnded`, `SimulatedRestart`, `CPUStateChanged`, `StepsMissed`, `TaskFailed` | What the scenario did, or could not do: the events of go-s7comm's package [twin](https://pkg.go.dev/github.com/otfabric/go-s7comm/twin#EventKind), which can get more | `elapsed` (since the time zero, or since the last simulated restart, such as `2.5s`), `reason`; `fault`, `task` and `connection` when it is about one |

Each line on stderr about what is missing has the same `name` and `reason` as the entry here.

**Lines can be missing.** No client waits for stdout. At the end a line on stderr says how many are missing for each reason:

| Text | Meaning |
|---|---|
| `dropped, since stdout was too slow` | 1024 lines or 8 MiB were waiting already |
| `after an error of stdout` | The line that failed, and all after it |
| `not written in time at the end` | They still waited one second after the end |
| `dropped by the simulated controller` | Events of the scenario, of which too many came at once |
| `too late, while it ended` | Connections and requests that ended together with `serve` |

A count is exact as soon as stdout has returned from its last write. When it still hangs, the line that it hangs on counts as not written.

`serve --check` prints one object on one line: `request.listen` and `result.address`.

### `version`

`version --json` (or `S7COMMCTL_FORMAT=json`) writes one object without the envelope, keys in this order, every key present:

| Field | Type | Meaning |
|---|---|---|
| `name` | string | `s7commctl` |
| `version` | string | Without the leading `v`; `dev` for a development build |
| `tag` | string | The git tag; `""` without one |
| `commit` | string | The full commit; `-dirty` for a modified tree; `unknown` when not known |
| `built` | string | RFC 3339 build date, or `unknown` |
| `libraries` | array | The OT Fabric libraries of the build: `name` (`go-s7comm`), `version`. Never null |
| `go` | string | Go version (`go1.26.10`) |
| `platform` | string | `linux/amd64` |
