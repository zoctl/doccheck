#!/bin/sh
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' 0
trap 'exit 1' INT TERM
export DOCCHECK_INSTALL_DIR="$tmp/with spaces" DOCCHECK_VERSION=v1.0.0
cat > "$tmp/gh" <<'FAKE'
#!/bin/sh
set -eu
[ "$1 $2 $3" = 'release download v1.0.0' ]
dir=$7
asset=$9
printf test > "$dir/$asset"
line="9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08  $asset"
echo "$line" > "$dir/checksums.txt"
case $mode in
bad) echo changed > "$dir/$asset" ;;
duplicate) echo "$line" >> "$dir/checksums.txt" ;;
missing) : > "$dir/checksums.txt" ;;
esac
FAKE
chmod +x "$tmp/gh"
export PATH="$tmp:$PATH"
for mode in bad duplicate missing; do
    if mode=$mode sh install.sh 2>/dev/null; then exit 1; fi
    test ! -e "$DOCCHECK_INSTALL_DIR/doccheck"
done
mode=good sh install.sh >/dev/null
test -x "$DOCCHECK_INSTALL_DIR/doccheck"
