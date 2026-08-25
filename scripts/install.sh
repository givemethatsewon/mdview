#!/bin/sh
set -eu

version=${1:-v0.1.0}
release_version=${version#v}

case "$release_version" in
  ''|*[!0-9A-Za-z.-]*)
    echo "invalid version: $version" >&2
    exit 1
    ;;
esac

if [ "$(uname -s)" != "Darwin" ]; then
  echo "mdview currently supports macOS only" >&2
  exit 1
fi

case "$(uname -m)" in
  arm64)
    architecture=arm64
    ;;
  x86_64)
    architecture=amd64
    ;;
  *)
    echo "unsupported macOS architecture: $(uname -m)" >&2
    exit 1
    ;;
esac

for command_name in curl shasum tar install; do
  if ! command -v "$command_name" >/dev/null 2>&1; then
    echo "required command not found: $command_name" >&2
    exit 1
  fi
done

asset="mdview_${release_version}_darwin_${architecture}.tar.gz"
checksums="mdview_${release_version}_checksums.txt"
release_url="https://github.com/givemethatsewon/mdview/releases/download/v${release_version}"
install_dir=${MDVIEW_INSTALL_DIR:-"$HOME/.local/bin"}
temporary_dir=$(mktemp -d "${TMPDIR:-/tmp}/mdview-install.XXXXXX")
trap 'rm -rf "$temporary_dir"' EXIT HUP INT TERM

curl -fsSL "$release_url/$asset" -o "$temporary_dir/$asset"
curl -fsSL "$release_url/$checksums" -o "$temporary_dir/$checksums"

expected_sha=$(awk -v asset="$asset" '$2 == asset { print $1 }' "$temporary_dir/$checksums")
actual_sha=$(shasum -a 256 "$temporary_dir/$asset" | awk '{ print $1 }')

if [ -z "$expected_sha" ] || [ "$actual_sha" != "$expected_sha" ]; then
  echo "SHA256 verification failed for $asset" >&2
  exit 1
fi

tar -xzf "$temporary_dir/$asset" -C "$temporary_dir"
if [ ! -f "$temporary_dir/mdview" ]; then
  echo "archive does not contain the mdview binary" >&2
  exit 1
fi

mkdir -p "$install_dir"
install -m 0755 "$temporary_dir/mdview" "$install_dir/mdview"

printf 'installed mdview %s to %s/mdview\n' "$release_version" "$install_dir"
case ":$PATH:" in
  *":$install_dir:"*)
    ;;
  *)
    printf 'add %s to PATH to run mdview globally\n' "$install_dir"
    ;;
esac
