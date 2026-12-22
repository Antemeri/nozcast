#!/bin/sh
# Prints what CHANGELOG.md says of a version, for its release on GitHub. It fails when there is nothing.
# Run: sh .github/release-notes.sh server-v0.13.0   (or android-v0.5.0)
set -eu
tag=$1
case $tag in
server-v*) part='## Server' ;;
android-v*) part='## Android App' ;;
*) echo "not the tag of a version: $tag" >&2 && exit 2 ;;
esac
# A version that is not final, such as server-v1.0.0-rc1, brings what is not released yet.
case ${tag#*-v} in
*-*) section=Unreleased ;;
*) section=$tag ;;
esac
cd "$(dirname "$0")/.."
awk -v part="$part" -v heading="### [$section]" '
	/^## / { inside = 0; there = $0 == part; next }
	/^### \[/ { inside = there && index($0, heading) == 1; next }
	!inside || $0 == "---" { next }
	NF { sub(/^#### /, "### "); printf "%s%s\n", gap, $0; gap = ""; any = 1; next }
	any { gap = gap "\n" }
	END { if (!any) exit 1 }
' CHANGELOG.md || { echo "CHANGELOG.md has no notes for $section in \"$part\"" >&2 && exit 1; }
