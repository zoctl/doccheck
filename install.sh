#!/bin/sh
# Use gh so the same installer works with private releases.
set -eu
repo=zoctl/doccheck
dir=${DOCCHECK_INSTALL_DIR:-$HOME/.local/bin}
tag=${DOCCHECK_VERSION:-}
fail() { echo "doccheck install: $*" >&2; exit 1; }
case $(uname -s) in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) fail 'unsupported OS' ;;
esac
case $(uname -m) in
x86_64|amd64) arch=amd64 ;;
arm64|aarch64) arch=arm64 ;;
armv7l) arch=arm ;;
*) fail 'unsupported architecture' ;;
esac
asset=doccheck-$os-$arch
if [ -z "$tag" ]; then
    tag=$(gh release view -R "$repo" --json tagName --jq .tagName)
fi
case $tag in v[0-9]*) ;; *) fail 'invalid version' ;; esac
case $tag in *[!a-zA-Z0-9.-]*) fail 'invalid version' ;; esac
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' 0
trap 'exit 1' INT TERM
gh release download "$tag" -R "$repo" -D "$tmp" -p "$asset" -p checksums.txt
want=$(awk -v file="$asset" '$2 == file { n++; if (NF != 2) exit 1; print $1 } END { if (n != 1) exit 1 }' "$tmp/checksums.txt") || fail 'expected one checksum'
if command -v sha256sum >/dev/null 2>&1; then
    got=$(sha256sum < "$tmp/$asset")
else
    got=$(shasum -a 256 < "$tmp/$asset")
fi
[ "${got%% *}" = "$want" ] || fail 'checksum mismatch'
install -d "$dir"
install -m 0755 "$tmp/$asset" "$dir/doccheck"
echo "installed $dir/doccheck ($tag)"
