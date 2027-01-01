# Contributing to otfabric/s7commctl

Thank you for your interest in contributing to s7commctl. This document explains how to get started.

## Development setup

- **Go**: 1.26 or later (CI: 1.26 and 1.27).
- **Network**: Optional; required only for live tests against S7 targets.

```sh
git clone https://github.com/otfabric/s7commctl.git
cd s7commctl
go mod download
```

## Running tests

- **Unit tests**: `make test` (runs tests with race detector).
- **Coverage**: `make coverage` to generate `coverage.out`; `make cover` to view the report in the browser.
- **Quick test** (no race): `go test ./...`
- **With the binary**: `make e2e`.
- **The container image** (Docker): `make image-test` for what it promises, and `make interop` for python-snap7 and Snap7 as clients of `serve` in it.
- **Modules**: when one changes, `THIRD_PARTY_NOTICES.md` needs its version and the text of its licence. `make e2e` compares them.

By default, tests do not require a live PLC; they cover CLI wiring, config, validation, and output formatting.

## Code style and linting

- **Format**: `make fmt` (gofmt; gofumpt if available).
- **Lint**: `make lint` (staticcheck) and `make lint-ci` (golangci-lint). Install with:
  - `go install honnef.co/go/tools/cmd/staticcheck@latest`
  - `go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest`
- **Vet**: `make vet` (go vet).

Please run `make fmt` and `make quality` (or at least `make check`) before submitting a PR.

## Submitting changes

1. Open an issue or pick an existing one to discuss the change.
2. Fork the repo, create a branch, and make your changes.
3. Add or update tests as needed.
4. Run `make quality` (format, lint, vet, test).
5. Open a pull request with a clear description and reference to the issue.

## Project context


- **Protocol background**: [PROTOCOL.md](PROTOCOL.md) introduces S7comm concepts and how the CLI maps onto them.
- **Library**: The protocol and client logic live in the separate [otfabric/go-s7comm](https://github.com/otfabric/go-s7comm) module; this repo is the CLI and consumes it via `go.mod`.

## Error handling and output

- Prefer `fmt.Errorf("...: %w", err)` so callers can use `errors.Is` / `errors.As`.
- Runtime failures (e.g. connect error, short-read) should not trigger Cobra usage output; keep `SilenceUsage: true` on the root command.

## When CI runs

| Event | Workflow | What runs |
|---|---|---|
| Pull request | `pr.yml` | `docs.yml` (docsync, otfabric-policy) always; `ci.yml` unless every changed file is documentation; then `OT Fabric Required Checks` |
| Push to a branch | none | nothing; dispatch `ci.yml` to test a branch without a pull request |
| Push to `main` | `docs.yml` | the light checks; the merged commit was tested as the pull request's merge commit |
| Release | `release.yml` | the image of the release commit is tested and scanned, then the release workflow tests the commit again and publishes the archives, then the image is made of them, tested, and gets its tag |

### When a release fails

**Run the failed jobs again ("Re-run failed jobs"), and never all jobs.** "Re-run all jobs" starts from the first one, and that gives another version when the tag is there already. The failed jobs take the archives that are published, so the image and the archives stay the same build. The image gets its tag last: what fails before that leaves no tag.

- **The tag is there and the archives are not complete:** the job cannot run again, since its tag exists. Fix the cause and release the next version. `release.yml` has no `bump: none`, which would build the archives again, from another commit and with another date.
- **"Everybody can pull the image" is red:** the release and its notes are complete, and users cannot have the image. The first time, the package on ghcr.io is private, and only an owner of the organization can change that, by hand and once: [settings of the package](https://github.com/orgs/otfabric/packages/container/s7commctl/settings), "Change visibility", "Public". Then run the failed jobs again.

Documentation means an added or modified `*.md` file outside `.github/`, `testdata/` and `vendor/`, other than `AGENTS.md` and `CLAUDE.md`. A deleted or renamed document, or any other file, runs everything. `OT Fabric Required Checks` fails unless every job that applies succeeded; its summary lists them.
