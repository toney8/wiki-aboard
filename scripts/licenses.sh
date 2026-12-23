#!/bin/sh
# Collects the licenses of the Go modules that go into the program.
set -eu
cd "$(dirname "$0")/.."
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/wiki-aboard | sort -u |
while read -r path version dir; do
	for f in "$dir"/LICENSE* "$dir"/COPYING* "$dir"/NOTICE*; do
		[ -f "$f" ] || continue
		printf '=== %s %s (%s)\n\n' "$path" "$version" "$(basename "$f")"
		cat "$f"
		printf '\n\n'
	done
done
printf '=== Go standard library\n\n'
cat "$(go env GOROOT)/LICENSE"
printf '\n\n=== OpenCC (internal/textnorm/t2s.txt)\n\n'
cat internal/textnorm/licenses/OpenCC-LICENSE
