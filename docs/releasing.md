# Releasing mdview

This repository prepares release artifacts and a Homebrew formula, but does not
push to the personal tap automatically. Releases are created as GitHub drafts so
the artifacts and formula can be reviewed before publication.

## v0.1.0 artifacts

Pushing the `v0.1.0` tag runs GoReleaser and creates a draft GitHub Release with:

- `mdview_0.1.0_darwin_arm64.tar.gz`
- `mdview_0.1.0_darwin_amd64.tar.gz`
- `mdview_0.1.0_checksums.txt`

The archives contain only the executable `mdview` binary. The checksum file uses
SHA256 and is the source of truth for the Homebrew formula and standalone
installer.

## Before tagging

1. Confirm the repository will be published as
   `github.com/givemethatsewon/mdview`.
2. Run:

   ```sh
   go test ./...
   go test -race ./...
   go vet ./...
   goreleaser check
   goreleaser release --snapshot --clean
   ```

3. Commit a clean tree, then create and push the tag:

   ```sh
   git tag -a v0.1.0 -m "mdview v0.1.0"
   git push origin main v0.1.0
   ```

The workflow creates a draft, not a public release.

## Verify artifacts and render the formula

Download the three draft assets with GitHub CLI authentication:

```sh
release_dir=$(mktemp -d)
gh release download v0.1.0 --dir "$release_dir"
(
  cd "$release_dir"
  shasum -a 256 -c mdview_0.1.0_checksums.txt
)
```

Generate the formula from the verified checksum file:

```sh
scripts/render-homebrew-formula.sh \
  v0.1.0 \
  "$release_dir/mdview_0.1.0_checksums.txt" \
  "$release_dir/mdview.rb"
ruby -c "$release_dir/mdview.rb"
```

Review both architecture URLs and hashes before publishing the GitHub Release.

## Publish to the personal tap later

The intended tap repository is `givemethatsewon/homebrew-tap`, with the generated
formula stored as `Formula/mdview.rb`. Do not create or push it until the GitHub
Release is public and both asset URLs work without authentication.

After the tap exists, validate the formula locally before pushing it:

```sh
brew tap givemethatsewon/tap
brew trust --formula givemethatsewon/tap/mdview
cp "$release_dir/mdview.rb" \
  "$(brew --repository givemethatsewon/tap)/Formula/mdview.rb"
brew install --formula givemethatsewon/tap/mdview
brew test givemethatsewon/tap/mdview
brew audit --strict --online givemethatsewon/tap/mdview
```

Users will then install with:

```sh
brew tap givemethatsewon/tap
brew trust --formula givemethatsewon/tap/mdview
brew install mdview
```

Users without Homebrew or Go can install the checksum-verified release binary:

```sh
curl -fsSL https://raw.githubusercontent.com/givemethatsewon/mdview/v0.1.0/scripts/install.sh | sh -s -- v0.1.0
```

The installer defaults to `$HOME/.local/bin`. Override it with
`MDVIEW_INSTALL_DIR` when needed.
