#!/usr/bin/env bash
# Fails when tracked files, new commit messages or the PR title/body name
# private projects or infrastructure. The patterns (one extended regex per
# line) come from $PRIVATE_REF_PATTERNS or the file at
# $PRIVATE_REF_PATTERNS_FILE. They stay out of this repo on purpose, and
# matches are reported by file or commit only, never by content.
# Usage: check-private-refs.sh [<rev-range>]
set -euo pipefail

patterns="${PRIVATE_REF_PATTERNS:-}"
if [ -z "$patterns" ] && [ -r "${PRIVATE_REF_PATTERNS_FILE:-}" ]; then
	patterns="$(cat "$PRIVATE_REF_PATTERNS_FILE")"
fi
if [ -z "$patterns" ]; then
	if [ "${ALLOW_MISSING_PATTERNS:-}" = 1 ]; then
		echo "private-refs: no patterns configured, skipped" >&2
		exit 0
	fi
	echo "private-refs: no patterns configured; set PRIVATE_REF_PATTERNS or PRIVATE_REF_PATTERNS_FILE" >&2
	exit 1
fi

pf="$(mktemp)"
trap 'rm -f "$pf"' EXIT
printf '%s\n' "$patterns" | sed -e '/^[[:space:]]*$/d' -e '/^#/d' >"$pf"

fail=0
if files="$(git grep -lIiE -f "$pf" -- .)"; then
	echo "private-refs: tracked files name a private project or host:" >&2
	printf '  %s\n' $files >&2
	fail=1
fi
if [ -n "${1:-}" ]; then
	commits="$(git rev-list "$1")"
	for c in $commits; do
		if git log -1 --format=%B "$c" | grep -qiE -f "$pf"; then
			echo "private-refs: commit message of $c names a private project or host" >&2
			fail=1
		fi
	done
fi
if printf '%s\n%s\n' "${PR_TITLE:-}" "${PR_BODY:-}" | grep -qiE -f "$pf"; then
	echo "private-refs: the PR title or body names a private project or host" >&2
	fail=1
fi
exit "$fail"
