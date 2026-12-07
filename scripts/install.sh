#!/bin/sh
set -eu
version=${1:?usage: install.sh VERSION [RELEASE_DIRECTORY|--online] [DESTINATION]}
case "$version" in
    v[0-9]*) ;;
    *) printf '%s\n' 'Invalid version' >&2; exit 2 ;;
esac
case "$version" in
    *[!A-Za-z0-9._-]*) printf '%s\n' 'Invalid version' >&2; exit 2 ;;
esac
release_dir=${2:-dist}
destination=${3:-"$HOME/.local/bin"}
case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) printf '%s\n' 'Unsupported OS' >&2; exit 2 ;;
esac
case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) printf '%s\n' 'Unsupported CPU architecture' >&2; exit 2 ;;
esac
name=bridge-$version-$os-$arch
if [ "$release_dir" = --online ]; then
    release_dir=$(mktemp -d)
    trap 'rm -f "$release_dir/SHA256SUMS" "$release_dir/$name"; rmdir "$release_dir"' 0
    base="https://github.com/mc-harness-bridge/cli/releases/download/$version"
    curl -fsSL "$base/SHA256SUMS" -o "$release_dir/SHA256SUMS"
    curl -fsSL "$base/$name" -o "$release_dir/$name"
fi
expected=$(awk -v name="$name" '{ sub(/\r$/, "") } $2 == name { print $1 }' "$release_dir/SHA256SUMS")
if [ "$os" = linux ]; then
    actual=$(sha256sum < "$release_dir/$name")
else
    actual=$(shasum -a 256 < "$release_dir/$name")
fi
if [ "$expected" != "${actual%% *}" ]; then
    printf '%s\n' "Missing or invalid SHA-256 for $name" >&2
    exit 1
fi
mkdir -p "$destination"
install -m 0755 "$release_dir/$name" "$destination/bridge"
printf '%s\n' "$destination/bridge"
