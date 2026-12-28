#!/usr/bin/env bash
# Every check, on a clean copy of one commit. Used before each push and by GitHub Actions.
#   tools/ci.sh [--publish] [commit]
set -euo pipefail
publish=false
if [[ "${1:-}" == --publish ]]; then publish=true; shift; fi
repo="$(git rev-parse --show-toplevel)"
sha="$(git -C "$repo" rev-parse --verify "${1:-HEAD}^{commit}")"
work="$(mktemp -d)"
clean() { git -C "$repo" worktree remove --force "$work/copy" >/dev/null 2>&1 || true; rm -rf "$work"; }
trap clean EXIT
git -C "$repo" worktree add --quiet --detach "$work/copy" "$sha"
cd "$work/copy"

# Installed once, outside the project; the folder name changes with the versions.
tools="$(go env GOCACHE)/alveole-tools-staticcheck-0.8.2-govulncheck-1.11.0"
tools="${tools//\\//}"
if [[ ! -d "$tools" ]]; then
  echo "Installing the analysis tools (first time only)"
  mkdir -p "$work/tools"
  GOBIN="$(cd "$work/tools" && (pwd -W 2>/dev/null || pwd))" go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
  GOBIN="$(cd "$work/tools" && (pwd -W 2>/dev/null || pwd))" go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
  mv "$work/tools" "$tools"
fi

format() { local bad; bad="$(gofmt -l .)"; [[ -z "$bad" ]] || { echo "gofmt: $bad"; return 1; }; }
vet() { GOOS=$1 go vet ./...; }
lint() { GOOS=$1 "$tools/staticcheck" ./...; }
vulnerabilities() { "$tools/govulncheck" ./...; }
tests() { go test -shuffle=on ./...; }
# On Windows only: the same tests, compiled here and run by the default WSL system.
linux_tests() {
  local p dir="$work/linux"
  mkdir -p "$dir"
  for p in internal/*/; do
    p="$(basename "$p")"
    compgen -G "internal/$p/*_test.go" >/dev/null && GOOS=linux go test -c -o "$dir/$p.test" "./internal/$p"
  done
  printf '#!/bin/sh\nset -e\nw=$PWD\nfor t in "$w"/linux/*.test; do n=$(basename "$t" .test); echo "$n"; cd "$w/copy/internal/$n"; "$t" -test.timeout 80s; done\n' >"$work/linux.sh"
  # Git Bash would turn Linux paths into Windows ones: let the script find its own folder.
  (cd "$work" && timeout 170 wsl.exe -- sh ./linux.sh </dev/null)
}
build() { go build -trimpath -ldflags "-s -w" -o "$work/alveole" . && [[ "$("$work/alveole" version)" == dev ]]; }
modules() { go mod verify && go mod tidy -diff; }
secrets() {
  local hits
  hits="$(git log -p "$sha" | grep -cE '^\+.*(sk-ant-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|-----BEGIN [A-Z ]*PRIVATE KEY)' || true)"
  [[ "$hits" == 0 ]] || { echo "$hits line(s) look like a secret"; return 1; }
}

names=() pids=()
step() { names+=("$*"); "$@" >"$work/${#names[@]}.log" 2>&1 & pids+=($!); }
step format; step vet windows; step vet linux; step vet darwin; step lint windows; step lint linux
step vulnerabilities; step tests; step build; step modules; step secrets
skipped=""
if command -v wsl.exe >/dev/null; then
  if [[ "$(timeout 30 wsl.exe -- echo ready </dev/null 2>/dev/null | tr -d '\r\0')" == ready ]]; then step linux_tests; else skipped=", Linux tests SKIPPED: WSL does not answer"; fi
fi
failed=0
for i in "${!pids[@]}"; do
  if wait "${pids[$i]}"; then echo "  ok    ${names[$i]}"; else
    failed=1; echo "  FAIL  ${names[$i]}"; tail -n 25 "$work/$((i + 1)).log" | sed 's/^/      /'
  fi
done
[[ $failed == 0 ]] || { echo "CI failed on ${sha:0:7}"; exit 1; }
echo "CI passed on ${sha:0:7} (${#names[@]} checks$skipped)"

if $publish; then
  # The hook runs before the push: wait in the background until GitHub knows the commit.
  cd "$repo"
  (for _ in $(seq 24); do
    gh api "repos/{owner}/{repo}/statuses/$sha" -f state=success -f context=ci-local -f description="${#names[@]} checks passed$skipped" && break
    sleep 5
  done) >/dev/null 2>&1 </dev/null &
fi
