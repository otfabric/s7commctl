# Security

## Supported versions

| Version | Supported |
| ------- | --------- |
| Latest release | Yes |
| Older releases | No |

## Reporting a vulnerability

If you believe you have found a security vulnerability in s7commctl, please report it responsibly.

- **Do not** open a public GitHub issue for security-sensitive bugs.
- Email **security@otfabric.io**, or open a **private** security advisory on GitHub: **Security** → **Advisories** → **Report a vulnerability**.

Include a clear description, steps to reproduce, and the impact. We will acknowledge your report and work with you on a fix and disclosure timeline.

## Security-related considerations

- **Network and PLC access**: s7commctl connects to Siemens S7 devices over TCP (port 102). Use it only on networks and targets you are authorized to access. The commands that connect to one PLC warn on stderr when the target IP appears publicly routable, and `discover` warns when its `--cidr` range holds publicly routable addresses; `--no-exposure-warning` suppresses either in authorized environments. The warning does not stop the command.
- **Proxies**: `--proxy` sends the connection, and the PLC traffic in clear text, through the SOCKS5 proxy you name; use only a proxy you control, such as an SSH jump host. The exposure warning checks the PLC's address, not the proxy's.
- **Writes**: The `write` command can modify PLC memory and requires explicit `--dangerous`. Unless `--force` is set, it asks for confirmation with a prompt that names the length, type and value, the address, area, DB, offset and bit, the IP and port, and the rack and slot or TSAPs; these can come from `S7COMMCTL_*` variables. `--type bool` requires `--bit` and writes that one bit; without `--bit` it is refused before the prompt. `--type string` reads the STRING's declared maximum (byte 0) first, refuses a longer value and leaves byte 0 unchanged. Use with care in production.
- **Generated code**: `generate` writes to no PLC. Code made with `--writable` can write, in the program that uses it: that is experimental, was tried with simulators only, and is no safety function. The names in an export become Go identifiers and quoted text; read the code of an export that you do not trust before you build it. `--output` replaces a file that `generate go` wrote, and another one only with `--overwrite`.
- **Device-supplied text**: identification texts come from the device. Text and table output (and `--quiet`) of `identify`, `fingerprint` and `profile`, and the text output of `project`, `generate` and `serve` for texts of an export, and all error messages, print non-printable characters and invalid UTF-8 as `\xNN`; JSON escapes them as JSON does.
- **Protection level**: when `fingerprint` or `diagnostic` cannot read the protection level, they report it as unknown (`null` and `protection_error` in JSON, `unknown` with the reason in text and table output), and `fingerprint` reports `write_likely_allowed: false`. That value is concluded from the protection level, and is false too when the CPU refuses a read: true is no evidence that a write is allowed, and false is also the answer when the level is unknown.
- **Credentials**: The tool does not store passwords; S7 over ISO-on-TCP (port 102) typically relies on network segmentation and PLC protection levels rather than application-level authentication. Ensure targets are not exposed to untrusted networks.

## Listeners

`sniff`, `replay` and `serve` are the only commands that accept connections:

| Command | Default `--listen` | Accepts |
|---|---|---|
| `sniff` | `127.0.0.1:15102` | The first client; its frames are decoded and printed |
| `replay` | `127.0.0.1:1102` | The first client; it receives the scripted responses |
| `serve` | `127.0.0.1:1102` | 32 clients at once, which read and write the memory of a simulated controller |

The defaults accept local clients only. None of them authenticates or encrypts. Of `sniff` and `replay`, the first client that connects is the client, and a later client is not served. `--listen :PORT` (or `S7COMMCTL_SNIFF_LISTEN`, `S7COMMCTL_REPLAY_LISTEN`) listens on every interface, so that any host that can reach the port can be that client; use it only on a network you control, with a host firewall that admits the intended peer. Before v0.10.0 the defaults were `:15102` and `:1102`, every interface.

`serve` refuses to start on an address that is not a loopback address, unless `--allow-client` names the IP address of each client or `--insecure-allow-any-client` is given. IPv4 and IPv6 are the same in this; `0.0.0.0` is IPv4 only, `[::]` is both. Classic S7comm has no authentication, and an IP address is what the network says: the list keeps out mistakes, not attackers. Another client that reaches the port gets its TCP connection, which ends before any request is served. Every program on the machine, of every user, reaches the default address.

- **What a client can do:** read and write the simulated memory. `serve` connects to no PLC and passes nothing on, so it has no `--dangerous`.
- **What it tells:** the values, and with them the numbers and lengths of the data blocks of your project. The export itself and the names in it do not go over the network. They are in the output: look at who can read a CI log.
- **In the container image** it listens on every IPv4 address of the container, and still starts only when somebody is named. `-p 1102:1102` publishes the port to every network of the machine, and `-p 127.0.0.1:1102:1102` does not. A client through a published port can have an address of Docker, and `--allow-client` with that one lets in everybody who comes that way ([docs/container.md](docs/container.md#who-gets-in)).
- It has no passwords and no protection levels, and shows none. Write protection of a whole data block is part of the simulation. Restrictions of single members are checked by generated code only, and another client can write there.

## Limits

| Input | Limit | Beyond it |
|---|---|---|
| A TPKT frame (`sniff`, `replay`, `pcap-decode`) | Version 3, 7 to 65535 octets (the 16-bit TPKT length) | Another header is not a frame: `sniff` and `replay` stop with an error, `pcap-decode` skips one octet and looks for the next header |
| A packet of a pcap capture | 262144 octets captured | `pcap-decode` stops with an error; frames decoded before it are printed |
| Memory of `pcap-decode` | One packet at a time, and per direction of a connection less than one TPKT maximum pending after each packet | Captures of any size are read packet by packet |
| The files of a project (`project`, `generate`, `serve`) | 64 MiB and 10,000 files together, regular files only; the reader's own limits on names, depth, arrays and parts are those of go-s7comm's package `project` | Refused with exit 3 |
| A scenario (`serve`) | 1 MiB, and the limits of go-s7comm's package `twin` on values, signals and faults | Refused with exit 3 |
| A simulated controller (`serve`) | 10,000 data blocks with 16 MiB together, 1 MiB for the other areas, 32 connections | Refused with exit 3; a further connection is refused |
| Lines of `serve` that wait for stdout | 1024 | Dropped. Each missing line is counted on stderr at the end, with the reason |
| The end of `serve`, with the writes to stdout and stderr | 9 s | It ends all the same: with 0 when only stderr takes nothing, else with 10 |
| Waiting for the next frame | `sniff` 120 s, `replay` 300 s | The command ends with exit 5 (timeout) |
| Waiting for the PLC's answer to one request | `--request-timeout` (`0`: no limit; negative: refused with exit 2), since v0.12.0; when it is not set, `--timeout`, default 5000 ms (`0` or negative: no limit), since v0.11.0. With `--source-addr` or `--proxy`, no limit means `--timeout` (`0` or negative: 5 s) plus 100 ms, since v0.14.0 | The command ends with exit 5 (timeout) and the connection is closed; a read reports status `timeout` |
| A `write --type string` or `wstring` value | 254 octets or 16382 characters, and the declared maximum (byte 0 or the first word, read before the write) | Refused with exit 2; nothing is written |
| Consecutive `record` samples that fail with a transport error or timeout | `--max-failures`, default 5 (`0`: no limit) | `record` stops: the connection is lost, exit 4 or 5 |

## The container image

`ghcr.io/otfabric/s7commctl` runs without root and without a shell, and needs no capability and no writable file system. Each version is scanned before it gets its tag, and a critical or high vulnerability that has a fix stops it. A tag never gets another image, so a fix for one that becomes known later is a new version. Its provenance can be [verified](docs/container.md#what-is-in-it).

For protocol and safety behavior, see [README.md](README.md) and [PROTOCOL.md](PROTOCOL.md).
