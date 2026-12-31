#!/bin/sh
# Nozcast guard: looks for what must not enter Git.
#   sh .githooks/scan.sh staged   the added lines and the files of the index (pre-commit hook)
#   sh .githooks/scan.sh all      all the tracked files (make scan, GitHub Actions)
# It prints where the problem is (file:line) and which rule reacted, never the value found.
#
# The personal words to block (domain, first name, paths...) are not in this file, which is versioned:
# they are in .git/forbidden-terms, specific to each copy of the repository, one word per line, case ignored.
set -u

mode=${1:-staged}
case "$mode" in
staged | all) ;;
*)
	echo "usage: scan.sh staged|all" >&2
	exit 2
	;;
esac

cd "$(git rev-parse --show-toplevel)" || exit 2
gitdir=$(git rev-parse --git-common-dir) # the same for every working tree of the repository

tmp=$(mktemp)   # one line per line of code: file:number:text
names=$(mktemp) # the file names
terms=$(mktemp) # the personal words
found=$(mktemp) # what was found: rule, tab, place
trap 'rm -f "$tmp" "$names" "$terms" "$found"' EXIT

hit() { printf '%s\t%s\n' "$1" "$2" >>"$found"; }

# The scripts of this folder quote the patterns searched for: they are not analyzed.
if [ "$mode" = staged ]; then
	git -c core.quotepath=false diff --cached --name-only --diff-filter=ACMR >"$names"
	git -c core.quotepath=false diff --cached -U0 --no-color --no-ext-diff --diff-filter=ACMR -- . ':!.githooks' |
		awk '
			/^\+\+\+ / { file = ($0 == "+++ /dev/null") ? "" : substr($0, 7); next }
			/^@@/      { s = $3; sub(/^\+/, "", s); sub(/,.*/, "", s); line = s + 0; next }
			/^\+/      { if (file != "") print file ":" line ":" substr($0, 2); line++ }
		' >"$tmp"
else
	git -c core.quotepath=false ls-files >"$names"
	git -c core.quotepath=false grep -nI --no-color -e '' -- . ':!.githooks' >"$tmp"
fi

# 1. Files that have no business in the repository (*.example templates are allowed).
while IFS= read -r rule; do
	[ -n "$rule" ] || continue
	label=${rule%%::*}
	re=${rule#*::}
	grep -E -e "$re" "$names" | grep -Ev '\.example$' | while IFS= read -r f; do hit "$label" "$f"; done
done <<'EOF'
private Claude notes::(^|/)(CLAUDE\.md|\.claude)(/|$)
local settings::(^|/)\.env($|\.[^/]+$)
signing keys and settings::(^|/)(local|keystore)\.properties$
key or certificate::\.(jks|keystore|p12|pfx|pem|key)$
compiled app::\.(apk|aab)$
dev data or compiled program::(^|/)(dev-data|bin)/
database::\.(db|db-wal|db-shm|sqlite|sqlite3)$
audio::\.(mp3|m4a|ogg|opus|wav|flac)$
compressed archive::\.zip$
EOF

# 2. Files larger than 5 MB.
while IFS= read -r f; do
	[ -n "$f" ] || continue
	size=$(git cat-file -s ":$f" 2>/dev/null) || continue
	[ "${size:-0}" -gt 5242880 ] && hit "file larger than 5 MB" "$f"
done <"$names"

# 3. Secrets in the content.
while IFS= read -r rule; do
	[ -n "$rule" ] || continue
	label=${rule%%::*}
	re=${rule#*::}
	grep -E -e "$re" "$tmp" | cut -d: -f1,2 | sort -u | while IFS= read -r loc; do hit "$label" "$loc"; done
done <<'EOF'
private key::-----BEGIN [A-Z ]*PRIVATE KEY-----
Nozcast API token::noz_[A-Z2-7]{20,}
GitHub token::(gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,})
AWS key::AKIA[0-9A-Z]{16}
hard-coded Bearer token::[Bb]earer [A-Za-z0-9._~+/=-]{30,}
hard-coded signing password::(storePassword|keyPassword)[[:space:]]*=[[:space:]]*"[^"]+"
EOF

# 4. Real email addresses (allowed: examples, GitHub noreply, addresses in a URL, Kotlin's this@Class).
grep -E -e '[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}' "$tmp" |
	grep -Ev -e '@(example\.(org|com|net)|users\.noreply\.github\.com)' -e 'noreply@' -e '://[^/ "]*@' -e '(this|return)@[A-Za-z]' |
	cut -d: -f1,2 | sort -u | while IFS= read -r loc; do hit "email address" "$loc"; done

# 5. Personal words of this copy of the repository.
termfile="$gitdir/forbidden-terms"
if [ -f "$termfile" ]; then
	tr -d '\r' <"$termfile" | grep -v -e '^[[:space:]]*#' -e '^[[:space:]]*$' >"$terms"
	if [ -s "$terms" ]; then
		grep -i -F -f "$terms" "$tmp" | cut -d: -f1,2 | sort -u |
			while IFS= read -r loc; do hit "personal word (.git/forbidden-terms)" "$loc"; done
	fi
fi

if [ -s "$found" ]; then
	echo "The guard found what must not enter Git:" >&2
	sort -u "$found" | while IFS="$(printf '\t')" read -r label loc; do
		printf '  - %s: %s\n' "$label" "$loc" >&2
	done
	cat >&2 <<'MSG'

The values found are deliberately not shown. Fix them, then try again.
False positive? Ask the maintainer: do not use --no-verify without their agreement.
MSG
	exit 1
fi
exit 0
