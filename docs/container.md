# The container image

`ghcr.io/otfabric/s7commctl` is s7commctl for Linux on amd64 and arm64, from v0.18.0 on. Its main use is `serve`: a simulated controller for the tests of an S7 client in any language, without TIA Portal, without a PLC and without an installation.

**It is a simulator and no PLC.** A client that works with it fits the export of your project. That is no evidence that it works with a real controller.

## Try it

With the files `Tank.db`, `tank.json` and `scenario.json` of [the example in the README](../README.md#19-a-simulated-controller-to-test-a-client-without-a-plc) in a directory `plc`:

```sh
docker run --rm --name plc -v "$PWD/plc:/plc:ro" -p 127.0.0.1:1102:1102 ghcr.io/otfabric/s7commctl:0.18.1 \
  serve --project /plc/Tank.db --manifest /plc/tank.json --scenario /plc/scenario.json --insecure-allow-any-client
```

Your client connects to `127.0.0.1`, port 1102, and any rack and slot. A client that only knows port 102 needs `-p 127.0.0.1:102:1102`.

- **Mount the project read only,** as above: `serve` writes no file. The user of the image, 65532, has to be able to read the files and to enter the directory.
- **`--listen` is not needed.** In a container the loopback address reaches no client, so the image sets `S7COMMCTL_SERVE_LISTEN=0.0.0.0:1102`.

## Who gets in

**Nobody, unless you say so.** `0.0.0.0` is not a loopback address, so `serve` does not start without one of these:

| | What it lets in | When |
|---|---|---|
| `--insecure-allow-any-client` | Everybody who reaches the port. They read and write the simulated memory | The port is published on `127.0.0.1` only or not at all, **and** you trust every container in the same Docker network |
| `--allow-client <IP address>` | That address, repeatable | You know the address that `serve` sees |

Neither is authentication. Classic S7comm has none, and an IP address is only what the network says. Without `127.0.0.1:` in `-p`, Docker publishes the port to every network of the machine.

**`127.0.0.1:` in `-p` is not the whole boundary.** It concerns the published port. Another container in the same Docker network goes to the address of this one and needs no published port, and without `--network` all containers are in one network. When others run on the machine, give this one and its clients a network of their own: `docker network create plc`, and `--network plc` for each.

**The address that `serve` sees** is not always the one of the client:

- **A client in another container of the same network** has its own address. It can change with each start, unless you give it one, with `--ip` or `ipv4_address` in a network of your own.
- **A client that comes through a published port** can have an address of Docker in place of its own. From the machine itself this is usually the gateway of the network, such as `172.17.0.1`, and then `--allow-client` with it lets in everybody who comes that way. What it is depends on Docker and its settings.

So do not guess it. Start with an address that nobody has, connect once, and read it in the output:

```sh
docker logs plc | grep ConnectionRefused
```

A line with `127.0.0.1` in it is the health check.

## Health check

The image has one: every 30 seconds, and each second while it starts, it looks whether something accepts connections. It needs no flag from you, also with another port, as long as you name that with the variable and not with `--listen`:

```sh
docker run --rm -e S7COMMCTL_SERVE_LISTEN=0.0.0.0:2102 -p 127.0.0.1:1102:2102 ...
```

With `--listen`, or for a command other than `serve`, add `--no-healthcheck`. To wait in a script: `docker exec plc /s7commctl serve --check --timeout 30000`, which ends with 0 when it is ready and with 4 otherwise.

Each check is a TCP connection that ends at once, without a request. The output has a line `ConnectionRefused` from `127.0.0.1` for it.

## The end

`docker stop` and Ctrl-C end `serve` in order: it closes the connections, writes the last lines, and the exit code is 0. It takes at most 9 seconds, also when something hangs, and `docker stop` waits for 10. `docker kill` ends it at once, with 137.

## In CI

Name the image by its digest. The tag of a version is never given to another image, and with the digest your workflow checks that and does not have to believe it. The [notes of each release](https://github.com/otfabric/s7commctl/releases) have it.

GitHub Actions:

```yaml
jobs:
  test:
    runs-on: ubuntu-latest
    env:
      PLC_IMAGE: ghcr.io/otfabric/s7commctl:0.18.1@sha256:<digest from the release notes>
    steps:
      - uses: actions/checkout@v7
      - name: Start the simulated controller
        run: |
          docker run -d --name plc --read-only --cap-drop ALL -v "$PWD/plc:/plc:ro" -p 127.0.0.1:1102:1102 "$PLC_IMAGE" \
            serve --project /plc/Tank.db --manifest /plc/tank.json --scenario /plc/scenario.json --insecure-allow-any-client
          docker exec plc /s7commctl serve --check --timeout 30000 || { docker logs plc; exit 1; }
      - run: make test   # your tests, against 127.0.0.1:1102
      - if: always()
        run: docker logs plc
```

Here `--check` looks inside the container of this job, so no other program can answer it.

Docker Compose, with the client in a container too:

```yaml
services:
  plc:
    image: ghcr.io/otfabric/s7commctl:0.18.1@sha256:<digest from the release notes>
    command: [serve, --project, /plc/Tank.db, --manifest, /plc/tank.json, --insecure-allow-any-client]
    volumes: ["./plc:/plc:ro"]
    read_only: true
    cap_drop: [ALL]
  test:
    image: your-tests        # connect to plc, port 1102
    depends_on:
      plc: {condition: service_healthy}
```

Compose makes a network for these two, and no port is published. So no other container reaches it, unless it joins that network. The machine itself can, on Linux.

## What is in it

- The binary of the release for the platform, and the licences of everything in it, in `/licenses`. Under it is `gcr.io/distroless/static-debian12`, pinned by its digest: certificates, time zones and user names, and no program. There is no shell.
- It runs as the user 65532 and writes no file, so `--read-only --cap-drop ALL --security-opt no-new-privileges` works.
- **The tag is the version of s7commctl, and is never given to another image.** There is no `latest`. So a vulnerability that becomes known later is fixed in a new version, and not in an old tag.
- Before an image gets its tag, the release workflow runs it on amd64 and arm64 machines, lets python-snap7 and Snap7 read and write in it, and scans it: a critical or high vulnerability that has a fix stops it.
- It has build provenance, which says what workflow of this repository built it, and from what commit: `gh attestation verify oci://ghcr.io/otfabric/s7commctl:0.18.1 -R otfabric/s7commctl`. That says where it is from, and not that it has no defects.
- All other commands work too: `docker run --rm ghcr.io/otfabric/s7commctl:0.18.1 identify --ip 192.0.2.10`. They reach a real PLC. Writing needs `--dangerous`, as everywhere, and `-it` for the question before it.

It is not the image of [s7comm-interop](https://github.com/otfabric/s7comm-interop), which is for the tests of these projects.
