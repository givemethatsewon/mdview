#!/bin/sh
set -eu

repository_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
test_dir=$(mktemp -d "${TMPDIR:-/tmp}/mdview-install-test.XXXXXX")
trap 'rm -rf "$test_dir"' EXIT HUP INT TERM

mkdir -p "$test_dir/bin" "$test_dir/release" "$test_dir/install"

cat > "$test_dir/mdview" <<'SCRIPT'
#!/bin/sh
echo "mdview test binary"
SCRIPT
chmod 0755 "$test_dir/mdview"

tar -czf "$test_dir/release/mdview_0.1.0_darwin_arm64.tar.gz" \
  -C "$test_dir" mdview
shasum -a 256 "$test_dir/release/mdview_0.1.0_darwin_arm64.tar.gz" | \
  awk '{ print $1 "  mdview_0.1.0_darwin_arm64.tar.gz" }' \
  > "$test_dir/release/mdview_0.1.0_checksums.txt"

cat > "$test_dir/bin/uname" <<'SCRIPT'
#!/bin/sh
case "$1" in
  -s) echo Darwin ;;
  -m) echo arm64 ;;
  *) exit 1 ;;
esac
SCRIPT

cat > "$test_dir/bin/curl" <<'SCRIPT'
#!/bin/sh
url=
output=
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o)
      output=$2
      shift 2
      ;;
    -*)
      shift
      ;;
    *)
      url=$1
      shift
      ;;
  esac
done
cp "$MDVIEW_TEST_RELEASE_DIR/${url##*/}" "$output"
SCRIPT
chmod 0755 "$test_dir/bin/uname" "$test_dir/bin/curl"

PATH="$test_dir/bin:$PATH" \
MDVIEW_TEST_RELEASE_DIR="$test_dir/release" \
MDVIEW_INSTALL_DIR="$test_dir/install" \
  "$repository_dir/scripts/install.sh" v0.1.0 >/dev/null

test -x "$test_dir/install/mdview"
test "$("$test_dir/install/mdview")" = "mdview test binary"
printf 'installer test passed\n'
