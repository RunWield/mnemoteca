#!/usr/bin/env bash
# Generate the installer manifest only when every supported archive is present.
set -euo pipefail

version="${1:?usage: release-checksums.sh VERSION DIRECTORY}"
cd "${2:?usage: release-checksums.sh VERSION DIRECTORY}"
version="${version#v}"
assets=(
  "mnemoteca_${version}_darwin_amd64.tar.gz"
  "mnemoteca_${version}_darwin_arm64.tar.gz"
  "mnemoteca_${version}_linux_amd64.tar.gz"
  "mnemoteca_${version}_linux_arm64.tar.gz"
  "mnemoteca_${version}_windows_amd64.zip"
)
for asset in "${assets[@]}"; do
  if [ ! -s "$asset" ]; then
    echo "Missing or empty release archive: $asset" >&2
    exit 1
  fi
done

manifest="$(mktemp ./checksums.XXXXXX)"
trap 'rm -f "$manifest"' EXIT
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum "${assets[@]}" > "$manifest"
else
  shasum -a 256 "${assets[@]}" > "$manifest"
fi
mv "$manifest" checksums.txt
