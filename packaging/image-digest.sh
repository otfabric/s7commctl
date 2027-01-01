#!/bin/sh
# Prints the digest that a tag in a registry has, or "none". It fails when the registry does
# not say, since an error is not the answer that there is no such tag: with 2 when it gives no
# access, which is also the answer of ghcr.io for a name without any image, and with 1 otherwise.
# Usage: image-digest.sh <image>:<tag>
set -u
if out=$(docker buildx imagetools inspect --format '{{.Manifest.Digest}}' "$1" 2>&1); then
	case $out in sha256:*) echo "$out" && exit 0 ;; esac
fi
case $out in *"$1: not found") echo none && exit 0 ;; esac
echo "image-digest: $1: $out" >&2
case $out in *": 403 Forbidden" | *": denied" | *": denied: "*) exit 2 ;; esac
exit 1
