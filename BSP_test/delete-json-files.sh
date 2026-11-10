#!/bin/busybox bash
# Recursively delete only regular files whose names end in .json under ROOT.
# Usage: busybox bash delete-json-files.sh [ROOT]
# Default ROOT is the current directory.

set -eu

ROOT="${1:-.}"

if [ ! -d "$ROOT" ]; then
	echo "error: not a directory: $ROOT" >&2
	exit 1
fi

# -type f: files only (never directories)
# -name '*.json': extension match (case-sensitive; use -iname on BusyBox builds that support it)
find "$ROOT" -type f -name '*.json' -exec rm -f {} +
