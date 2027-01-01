#!/bin/sh
# What docs/container.md promises of the image: no root, no shell, a file system that nobody
# writes, nobody let in by itself, a health check without flags, and an end in order.
# Usage: test-image.sh <image> <s7commctl>, which is one for this machine. Its files are in
# release/image-test.
set -eu
image=$1 s7commctl=$2
root=$(cd "$(dirname "$0")/.." && pwd)
dir=$root/release/image-test
name=s7commctl-image-$$
server=
fail() {
	echo "test-image: $*" >&2
	if [ -n "$server" ]; then cat "$dir/out" "$dir/err" >&2; fi
	exit 1
}
trap 'docker stop "$name" >/dev/null 2>&1 || true' EXIT
run() { docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges "$@"; }
is() { [ "$2" = "$3" ] || fail "$1: $2, want $3"; }

# The test data, as a user has it: files that only have to be readable, mounted read only.
mkdir -p "$dir/plc"
for f in Drive.xml manifest.json scenario.json; do cp "$root/e2e/testdata/drive/$f" "$dir/plc/$f"; done
chmod 0755 "$dir/plc"
chmod 0644 "$dir/plc/Drive.xml" "$dir/plc/manifest.json" "$dir/plc/scenario.json"

# The listen address, which the health check has to follow, and the options of serve.
serve() {
	listen=$1 && shift
	docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges --name "$name" \
		-v "$dir/plc:/plc:ro" -p 127.0.0.1::1102 -e "S7COMMCTL_SERVE_LISTEN=$listen" "$image" \
		serve --project /plc/Drive.xml --manifest /plc/manifest.json --scenario /plc/scenario.json "$@" \
		>"$dir/out" 2>"$dir/err" &
	server=$!
	health=
	for _ in $(seq 120); do
		health=$(docker inspect -f '{{.State.Health.Status}}' "$name" 2>/dev/null || true)
		[ "$health" != healthy ] || return 0
		sleep 0.5
	done
	fail "the health check says $health"
}
# ended <command that ends the container>: its exit code has to be 0.
ended() {
	start=$(date +%s) code=0
	"$@" >/dev/null
	wait "$server" || code=$?
	is "the exit code after $*" "$code" 0
	[ $(($(date +%s) - start)) -lt 10 ] || fail "the end needs more than the 10 s of docker stop"
}
# A client of this machine, through the port that Docker publishes.
read_drive() {
	address=$(docker port "$name" 1102/tcp | head -n 1)
	"$s7commctl" read --ip "${address%:*}" --port "${address##*:}" --area DB --db 20 --offset 10 --size 4 --strict-read
}

# A name by which a shell is known, in a list of files.
shells='(^|/)(ba|da|a|k|z|c|tc|fi)?sh$|(^|/)(busybox|toybox)'

is "the architecture" "$(docker image inspect -f '{{.Architecture}}' "$image")" "$(docker version -f '{{.Server.Arch}}')"
is "the user" "$(docker image inspect -f '{{.Config.User}}' "$image")" 65532:65532
is "the address" "$(docker image inspect -f '{{json .Config.Env}}' "$image" | grep -c S7COMMCTL_SERVE_LISTEN=0.0.0.0:1102)" 1
run "$image" version
for shell in /bin/sh /busybox/sh; do
	if run --entrypoint "$shell" "$image" -c true 2>/dev/null; then fail "it has $shell"; fi
done

code=0
run -v "$dir/plc:/plc:ro" "$image" serve --project /plc/Drive.xml 2>"$dir/refused" || code=$?
is "the exit code when no client is named" "$code" 2
grep -q -- '--allow-client' "$dir/refused" || fail "$(cat "$dir/refused")"

# A client through a published port has the address that Docker gives it. The output names it,
# and with it the client gets in.
serve 0.0.0.0:1102 --allow-client 192.0.2.1 --format jsonl
docker export "$name" | tar -tf - >"$dir/files"
grep -qx s7commctl "$dir/files" || fail "no list of its files"
if grep -E "$shells" "$dir/files" >&2; then fail "it has a shell"; fi
licenses=$(mktemp -d "$dir/licenses.XXXXXX") # with nothing of an earlier image in it
docker cp -q "$name:/licenses/." "$licenses/"
for f in LICENSE THIRD_PARTY_NOTICES.md; do cmp "$licenses/$f" "$root/$f" || fail "another $f"; done
if read_drive >/dev/null 2>&1; then fail "a client that is not named got in"; fi
client=
for _ in $(seq 50); do # the output comes through Docker
	client=$(sed -n 's/.*"ConnectionRefused".*"remote":"\([^"]*\):[0-9]*".*/\1/p' "$dir/out" | grep -v '^127\.' | head -n 1)
	[ -z "$client" ] || break
	sleep 0.1
done
[ -n "$client" ] || fail "the output does not name the client"
echo "test-image: Docker gives a client of this machine the address $client"
ended docker stop -t 30 "$name"

serve 0.0.0.0:1102 --allow-client "$client"
read_drive || fail "the client that is named did not get in"
# It is the first process of the container, where a signal without a handler does nothing.
ended docker stop -t 30 "$name"

serve 0.0.0.0:2102 --insecure-allow-any-client
grep -q 'listening on 0.0.0.0:2102' "$dir/out" || fail "not the address of the variable"
ended docker kill -s INT "$name"
echo "test-image: ok"
