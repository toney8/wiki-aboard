#!/bin/sh
# Makes the phone package:  scripts/release.sh VERSION SAMPLE.zim
# SAMPLE.zim becomes the small library that start.sh falls back to.
set -eu
[ $# -eq 2 ] || { sed -n '2,3p' "$0"; exit 2; }
version=$1
sample=$(realpath "$2")
cd "$(dirname "$0")/.."
mkdir -p dist
tmp=$(mktemp -d)
out="$tmp/wiki-aboard"
mkdir "$out"
for os in android linux; do
	CGO_ENABLED=0 GOOS=$os GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out/wiki-aboard-$os" ./cmd/wiki-aboard
done
go run ./cmd/wiki-aboard build -o "$out/sample.pack" "$sample"
cp phone/start.sh phone/SAMPLE_PACK.txt LICENSE NOTICE "$out/"
sh scripts/licenses.sh > "$out/THIRD_PARTY_LICENSES.txt"
chmod +x "$out/start.sh"
tar -C "$tmp" --owner=0 --group=0 -czf "dist/wiki-aboard-phone-$version.tar.gz" wiki-aboard
echo "dist/wiki-aboard-phone-$version.tar.gz"
