#!/bin/sh
# Takes the binaries for the image out of the archives of a release, into <context>/<arch>. Each
# archive needs its own line in the checksum file, since one without is not verified, and each
# binary has to be of the commit that the release has.
# Usage: release-binaries.sh <directory with the assets> <version> <commit> <context>
set -eu
assets=$1 version=$2 commit=$3 context=$4
for arch in amd64 arm64; do
	name=s7commctl-$version-linux-$arch
	line=$(awk -v f="$name.tar.gz" '$2 == f || $2 == "*" f' "$assets/s7commctl-$version-checksums.txt")
	if [ "$(printf '%s\n' "$line" | grep -c .)" != 1 ]; then
		echo "release-binaries: the checksum file needs one line for $name.tar.gz" >&2
		exit 1
	fi
	(cd "$assets" && printf '%s\n' "$line" | sha256sum -c -) >&2
	mkdir -p "$context/$arch"
	tar -xzOf "$assets/$name.tar.gz" "$name" >"$context/$arch/s7commctl"
	if ! grep -qaF "$commit" "$context/$arch/s7commctl"; then
		echo "release-binaries: $name is not of the commit $commit" >&2
		exit 1
	fi
	chmod 0755 "$context/$arch/s7commctl"
done
