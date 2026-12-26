#!/usr/bin/env bash
# Render ecosystem package manifests (Homebrew, Scoop, WinGet, AUR) and SHA256SUMS
# from the release artifacts in <dist-dir>.
#
# Usage:
#   scripts/render-manifests.sh <version> <dist-dir> [output-dir]
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?usage: scripts/render-manifests.sh <version> <dist-dir> [output-dir]}
dist_dir=${2:?missing dist directory}
out_dir=${3:-"$dist_dir/manifests"}

semver='^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'
[[ $version =~ $semver ]] || { echo "not a version: $version" >&2; exit 64; }
[[ -d $dist_dir ]] || { echo "dist directory not found: $dist_dir" >&2; exit 64; }

sha256_file() {
    local file=$1
    [[ -f $file ]] || { echo "missing expected release artifact: $file" >&2; exit 1; }
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$file" | awk '{print tolower($1)}'
    else
        shasum -a 256 "$file" | awk '{print tolower($1)}'
    fi
}

macos_sha=$(sha256_file "$dist_dir/nju-connect-$version-macos-universal.zip")
linux_x86_64_sha=$(sha256_file "$dist_dir/nju-connect-$version-linux-x86_64.tar.gz")
linux_aarch64_sha=$(sha256_file "$dist_dir/nju-connect-$version-linux-aarch64.tar.gz")
win_x86_64_sha=$(sha256_file "$dist_dir/nju-connect-$version-windows-x86_64.zip")
win_aarch64_sha=$(sha256_file "$dist_dir/nju-connect-$version-windows-aarch64.zip")

win_x86_64_sha_upper=$(printf '%s' "$win_x86_64_sha" | tr '[:lower:]' '[:upper:]')
win_aarch64_sha_upper=$(printf '%s' "$win_aarch64_sha" | tr '[:lower:]' '[:upper:]')
aur_ver=${version//-/_}

mkdir -p "$out_dir/homebrew" "$out_dir/scoop" "$out_dir/winget" "$out_dir/aur"

render_template() {
    local src=$1 dst=$2 ver_override=${3:-$version}
    sed \
        -e "s/@VERSION@/$ver_override/g" \
        -e "s/@MACOS_SHA256@/$macos_sha/g" \
        -e "s/@LINUX_X86_64_SHA256@/$linux_x86_64_sha/g" \
        -e "s/@LINUX_AARCH64_SHA256@/$linux_aarch64_sha/g" \
        -e "s/@WINDOWS_X86_64_SHA256_UPPER@/$win_x86_64_sha_upper/g" \
        -e "s/@WINDOWS_AARCH64_SHA256_UPPER@/$win_aarch64_sha_upper/g" \
        -e "s/@WINDOWS_X86_64_SHA256@/$win_x86_64_sha/g" \
        -e "s/@WINDOWS_AARCH64_SHA256@/$win_aarch64_sha/g" \
        "$src" >"$dst"
    if grep -En '@[A-Z0-9_]+@' "$dst" >&2; then
        echo "unexpanded placeholder in $dst" >&2
        exit 1
    fi
}

render_template packaging/homebrew/nju-connect.rb "$out_dir/homebrew/nju-connect.rb"
render_template packaging/scoop/nju-connect.json "$out_dir/scoop/nju-connect.json"
for wf in packaging/winget/soundadam.nju-connect*.yaml; do
    render_template "$wf" "$out_dir/winget/$(basename "$wf")"
done
# Arch PKGBUILD pkgver forbids hyphens; use underscore-normalized version for pkgver while keeping upstream tag URLs accurate.
sed \
    -e "s/^pkgver=@VERSION@/pkgver=$aur_ver/" \
    -e "s/\${pkgver}/$version/g" \
    -e "s/@VERSION@/$version/g" \
    -e "s/@LINUX_X86_64_SHA256@/$linux_x86_64_sha/g" \
    -e "s/@LINUX_AARCH64_SHA256@/$linux_aarch64_sha/g" \
    packaging/aur/PKGBUILD >"$out_dir/aur/PKGBUILD"
if grep -En '@[A-Z0-9_]+@' "$out_dir/aur/PKGBUILD" >&2; then
    echo "unexpanded placeholder in $out_dir/aur/PKGBUILD" >&2
    exit 1
fi

# Emit deterministic SHA256SUMS across all release archives (.zip, .tar.gz, .deb)
sums_file="$out_dir/SHA256SUMS"
: >"$sums_file"
while IFS= read -r artifact; do
    base=$(basename "$artifact")
    sum=$(sha256_file "$artifact")
    printf '%s  %s\n' "$sum" "$base" >>"$sums_file"
done < <(find "$dist_dir" -maxdepth 1 -type f \( -name '*.zip' -o -name '*.tar.gz' -o -name '*.deb' \) | LC_ALL=C sort)
