#!/bin/sh
# Tests the guard: creates a throwaway repository, tries commits in it and checks what passes or is blocked.
# Run: sh .githooks/test.sh   (or: make hooks-test)
set -u
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work" || exit 2

git init -q -b main .
git config user.name test
git config user.email test@example.invalid
mkdir .githooks
cp "$here/scan.sh" "$here/pre-commit" .githooks/
git config core.hooksPath .githooks
git add -A
git commit -q --no-verify -m "chore: start"
start=$(git rev-parse HEAD)
BASE=$start # the commit we go back to after each try (a try that passes creates a commit)

fails=0
total=0

# try NAME WANTED COMMANDS: prepares the index with COMMANDS, tries a commit, compares with the wanted result
# (pass = the commit passes, block = the hook refuses it), then resets the repository.
try() {
	name=$1 want=$2 setup=$3
	total=$((total + 1))
	eval "$setup"
	git add -A
	if out=$(git commit -q -m "test" 2>&1); then got=pass; else got=block; fi
	if [ "$got" = "$want" ]; then
		printf 'ok    %s\n' "$name"
	else
		printf 'FAIL  %s: wanted %s, got %s\n%s\n' "$name" "$want" "$got" "$out"
		fails=$((fails + 1))
	fi
	LAST_OUT=$out
	git reset -q --hard "$BASE"
	git clean -fdq
	rm -f "$(git rev-parse --git-dir)/forbidden-terms"
}

# The test values are assembled here: this file contains no whole fake secret.
tok="noz_$(printf 'ABCDEFGHIJKLMNOPQRSTUVWX')"
ghp="ghp_$(printf 'abcdefghijklmnopqrstuvwxyz0123456789')"
key="-----BEGIN RSA PRIVATE ""KEY-----"

try "ordinary file"                 pass  'echo "package main" > main.go'
try "noz_example (fake token)"       pass  'echo "token = noz_example" > a.txt'
try ".env.example"                      pass  'echo "A=1" > .env.example'
try ".env"                              block 'echo "A=1" > .env'
try ".env.local"                        block 'echo "A=1" > .env.local'
try "keystore .jks"                     block 'echo x > release.jks'
try "keystore.properties"               block 'mkdir -p android; echo x > android/keystore.properties'
try "keystore.properties.example"       pass  'mkdir -p android; echo "storeFile=" > android/keystore.properties.example'
try "CLAUDE.md"                         block 'echo x > CLAUDE.md'
try "CLAUDE.md dans android/"           block 'mkdir -p android; echo x > android/CLAUDE.md'
try "dossier .claude"                   block 'mkdir -p .claude; echo x > .claude/settings.json'
try "dev-data"                          block 'mkdir -p dev-data; echo x > dev-data/x.txt'
try "base SQLite"                       block 'echo x > nozcast.db'
try "audio mp3"                         block 'echo x > episode.mp3'
try "archive zip"                       block 'echo x > design.zip'
try "APK"                               block 'echo x > app.apk'
try "large file (6 MB)"               block 'head -c 6291456 /dev/zero > big.bin'
try "Nozcast token"                     block 'echo "token = '"$tok"'" > a.txt'
try "GitHub token"                      block 'echo "t = '"$ghp"'" > a.txt'
try "private key"                        block 'echo "'"$key"'" > a.txt'
try "hard-coded signing password"  block 'echo "storePassword = \"hunter2\"" > build.gradle.kts'
try "signing password read from elsewhere"      pass  'echo "storePassword = secret" > build.gradle.kts'
try "real email"                        block 'echo "contact: someone@gmail.com" > a.txt'
try "example email"                   pass  'echo "contact: alice@example.org" > a.txt'
try "email noreply GitHub"              pass  'echo "1+x@users.noreply.github.com" > a.txt'
try "Kotlin this@Class.member"         pass  'echo "this@Foo.server.use { a }" > a.kt'

try "personal term (case ignored)"       block 'printf "# note\n\nMySecret\n" > "$(git rev-parse --git-dir)/forbidden-terms"; echo "here is mysecret here" > a.txt'
try "terms file without a term"      pass  'printf "# note\n\n" > "$(git rev-parse --git-dir)/forbidden-terms"; echo "nothing" > a.txt'

# The hook only looks at the added lines: removing a secret must pass.
echo "token = $tok" > old.txt
git add -A
git commit -q --no-verify -m "chore: secret by mistake"
BASE=$(git rev-parse HEAD)
try "remove a secret"                 pass  'echo "nothing left" > old.txt'
BASE=$start
git reset -q --hard "$BASE"

# The hook never shows the value found.
try "value not shown"               block 'echo "token = '"$tok"'" > a.txt'
total=$((total + 1))
if printf '%s' "$LAST_OUT" | grep -q 'ABCDEFGHIJ'; then
	printf 'FAIL  the value of the token is shown\n'
	fails=$((fails + 1))
else
	printf 'ok    the value of the token is not shown\n'
fi

# "all" mode: analyzes all the tracked files (used by CI).
total=$((total + 1))
if sh .githooks/scan.sh all >/dev/null 2>&1; then
	printf 'ok    scan all: clean repository\n'
else
	printf 'FAIL  scan all: should be clean\n'
	fails=$((fails + 1))
fi
# The personal words are those of the repository, in each of its working trees.
printf 'MySecret\n' > .git/forbidden-terms
git worktree add -q --detach "$PWD-tree"
total=$((total + 1))
if (cd "$PWD-tree" && echo "here is mysecret here" > a.txt && git add -A && sh .githooks/scan.sh staged) >/dev/null 2>&1; then
	printf 'FAIL  personal term in another working tree: should block\n'
	fails=$((fails + 1))
else
	printf 'ok    personal term in another working tree\n'
fi
git worktree remove --force "$PWD-tree"
rm -f .git/forbidden-terms

echo "token = $tok" > leak.txt
git add -A
git commit -q --no-verify -m "chore: leak"
total=$((total + 1))
if sh .githooks/scan.sh all >/dev/null 2>&1; then
	printf 'FAIL  scan all: should find the leak\n'
	fails=$((fails + 1))
else
	printf 'ok    scan all: finds the leak\n'
fi

printf '\n%s check(s), %s failure(s)\n' "$total" "$fails"
[ "$fails" -eq 0 ]
