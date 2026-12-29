#!/bin/sh
# Every check: go vet, the Go tests with the race detector, then the page tests, four at a time.
#   test/all.sh              everything
#   test/all.sh line want    only these page tests
# What each one printed is in build/test/<name>.log. test/lab.mjs is not in here: it needs Docker and the internet.
set -u
cd "$(dirname "$0")/.."
PATH="$PATH:$HOME/.local/go/bin"; export PATH TASTE_BUILT=1
out=build/test

one() { # name, then the command
  name=$1; shift; t=$(date +%s)
  if timeout 100 "$@" >"$out/$name.log" 2>&1; then r='ok  '; else r=FAIL; echo "$name" >>"$out/failed"; fi
  printf '%s  %-10s %3s s\n' "$r" "$name" $(($(date +%s) - t))
}
if [ "${1-}" = --page ]; then one "$(basename "$2" .mjs)" node "$2"; exit 0; fi

rm -rf "$out"; mkdir -p "$out"; begin=$(date +%s)
one build ./build-dev.sh
if [ $# -eq 0 ]; then
  one vet go vet ./...
  one go go test -race ./...
  set -- $(cd test/page && ls ./*.mjs | sed 's,^\./,,; s,\.mjs$,,' | grep -vxE 'browser|looks')
fi
for t; do echo "test/page/$t.mjs"; done | xargs -P 4 -I{} sh test/all.sh --page {}

if [ -s "$out/failed" ]; then
  for t in $(cat "$out/failed"); do printf '\n--- %s, the end of %s/%s.log\n' "$t" "$out" "$t"; tail -n 25 "$out/$t.log"; done
  printf '\nFAILED: %s (%s s)\n' "$(tr '\n' ' ' <"$out/failed")" $(($(date +%s) - begin)); exit 1
fi
printf '\nall passed (%s s)\n' $(($(date +%s) - begin))
