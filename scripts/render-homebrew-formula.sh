#!/bin/sh
set -eu

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <version> <checksums-file> <output-formula>" >&2
  exit 2
fi

version=${1#v}
checksums=$2
output=$3
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
template="$script_dir/../packaging/homebrew/Formula/mdview.rb.tmpl"

case "$version" in
  ''|*[!0-9A-Za-z.-]*)
    echo "invalid version: $1" >&2
    exit 1
    ;;
esac

if [ ! -f "$checksums" ]; then
  echo "checksums file not found: $checksums" >&2
  exit 1
fi

checksum_for() {
  awk -v asset="$1" '$2 == asset { print $1 }' "$checksums"
}

arm64_asset="mdview_${version}_darwin_arm64.tar.gz"
amd64_asset="mdview_${version}_darwin_amd64.tar.gz"
arm64_sha=$(checksum_for "$arm64_asset")
amd64_sha=$(checksum_for "$amd64_asset")

for entry in "$arm64_asset:$arm64_sha" "$amd64_asset:$amd64_sha"; do
  asset=${entry%%:*}
  checksum=${entry#*:}
  if ! printf '%s\n' "$checksum" | grep -Eq '^[0-9a-f]{64}$'; then
    echo "missing or invalid SHA256 for $asset" >&2
    exit 1
  fi
done

temporary=$(mktemp "${TMPDIR:-/tmp}/mdview-formula.XXXXXX")
trap 'rm -f "$temporary"' EXIT HUP INT TERM

awk \
  -v version="$version" \
  -v arm64_sha="$arm64_sha" \
  -v amd64_sha="$amd64_sha" \
  '{
    gsub(/__VERSION__/, version)
    gsub(/__DARWIN_ARM64_SHA256__/, arm64_sha)
    gsub(/__DARWIN_AMD64_SHA256__/, amd64_sha)
    print
  }' "$template" > "$temporary"

chmod 0644 "$temporary"
mv "$temporary" "$output"
trap - EXIT HUP INT TERM
printf 'wrote %s\n' "$output"
