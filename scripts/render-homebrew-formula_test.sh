#!/bin/sh
set -eu

repository_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
test_dir=$(mktemp -d "${TMPDIR:-/tmp}/mdview-formula-test.XXXXXX")
trap 'rm -rf "$test_dir"' EXIT HUP INT TERM

cat > "$test_dir/checksums.txt" <<'CHECKSUMS'
aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  mdview_0.1.0_darwin_arm64.tar.gz
bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb  mdview_0.1.0_darwin_amd64.tar.gz
CHECKSUMS

"$repository_dir/scripts/render-homebrew-formula.sh" \
  v0.1.0 "$test_dir/checksums.txt" "$test_dir/mdview.rb" >/dev/null

grep -Fq 'version "0.1.0"' "$test_dir/mdview.rb"
grep -Fq 'license "MIT"' "$test_dir/mdview.rb"
grep -Fq 'mdview_0.1.0_darwin_arm64.tar.gz' "$test_dir/mdview.rb"
grep -Fq 'sha256 "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"' "$test_dir/mdview.rb"
grep -Fq 'mdview_0.1.0_darwin_amd64.tar.gz' "$test_dir/mdview.rb"
grep -Fq 'sha256 "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"' "$test_dir/mdview.rb"

printf 'formula renderer test passed\n'
