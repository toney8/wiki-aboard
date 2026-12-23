#!/bin/sh
# Starts wiki-aboard in Termux. Run it from the folder it was unpacked in.
#
#   ./start.sh            use library.pack, or make it from .zim files in Downloads
#   ./start.sh sample     use the small sample library
#
# Anything after that goes to the server, for example: ./start.sh -tokens 600
set -eu
cd "$(dirname "$0")"

# Take the first program that runs on this phone.
bin=""
for b in ./wiki-aboard-android ./wiki-aboard-linux; do
	chmod +x "$b" 2>/dev/null || continue
	if "$b" version >/dev/null 2>&1; then
		bin=$b
		break
	fi
done
if [ -z "$bin" ]; then
	echo "This phone cannot run the program. It needs a 64-bit ARM phone. Error:"
	./wiki-aboard-android version || true
	./wiki-aboard-linux version || true
	exit 1
fi

# The file names go through a function, so that "$@" keeps the server options.
build() {
	set --
	for f in "$HOME"/storage/downloads/*.zim; do
		[ -f "$f" ] && set -- "$@" "$f"
	done
	[ $# -gt 0 ] || return 1
	echo "Making the library from $# file(s) in Downloads. This is needed once."
	"$bin" build -o library.pack "$@" || exit 1
}

lib=library.pack
if [ "${1:-}" = sample ]; then
	lib=sample.pack
	shift
elif [ ! -f library.pack ] && ! build; then
	echo "No .zim file in Downloads, so this uses the small sample library."
	lib=sample.pack
fi

# Ask Android not to put the processor to sleep while the screen is off.
command -v termux-wake-lock >/dev/null 2>&1 && termux-wake-lock || true
exec "$bin" serve "$@" "$lib"
