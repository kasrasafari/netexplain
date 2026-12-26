#!/bin/bash
set -euo pipefail
umask 077
if [[ $1 == help ]]; then
  echo "make doctor | build | run | test | test-race | test-coverage | lint | security | secrets | vulnerability | benchmark | local-check | verify | fuzz | cross-build | audit-offline | release | release-check | clean"
  exit 0
fi
root=$(cd -- "$(dirname -- "$0")/.." && pwd -P)
[[ -f $root/go.mod && ! -L $root/go.mod && -f $root/Makefile ]] || exit 2
[[ $EUID != 0 && $(pwd -P) == "$root" ]] || { echo "BLOCKED: root or wrong workspace"; exit 2; }
base=$root/.local
for d in "$base" "$base"/{cache,tmp,go-build,go-mod,tools,reports,bin,release}; do
  [[ ! -L $d ]] || { echo "BLOCKED: symlink $d"; exit 2; }
  if [[ ! -d $d ]]; then mkdir "$d"; fi
  [[ -O $d && -w $d ]] || exit 2
done
export TMPDIR=$base/tmp GOTMPDIR=$base/tmp GOCACHE=$base/go-build GOMODCACHE=$base/go-mod
export XDG_CACHE_HOME=$base/cache GOPATH=$base/tools GOENV=off GOWORK=off GOTOOLCHAIN=local
export GOPROXY=off GOVCS='*:off' GOFLAGS='-buildvcs=false' GOTELEMETRY=off
export GO111MODULE=on
unset GOROOT
export GOLANGCI_LINT_CACHE=$base/cache/golangci-lint
if [[ -d $base/tools/audit-bin && ! -L $base/tools/audit-bin ]]; then
  export PATH="$PATH:$base/tools/audit-bin"
fi
require_go() {
  if ! command -v go >/dev/null; then
    echo "BLOCKED: Go 1.26.12 or newer is required on PATH or in .local/tools/go/bin" >&2
    return 127
  fi
}
if [[ $1 == clean ]]; then
  for f in "$base/bin/"{netexplain,netexplain-dev} "$base/reports/"{coverage.out,benchmark.txt} "$base/release/"{netexplain-linux-amd64,netexplain-linux-arm64,netexplain-windows-amd64.exe,netexplain-darwin-amd64,netexplain-darwin-arm64,SHA256SUMS}; do
    if [[ -f $f && ! -L $f ]]; then unlink "$f"; fi
  done
  exit
fi
doctor() (
  echo "Workspace $root UID $EUID"
  uname -srm
  if [[ -r /etc/os-release ]]; then grep '^PRETTY_NAME=' /etc/os-release; fi
  if [[ -r /proc/self/status ]]; then
  grep -E '^(CapEff|NoNewPrivs|Seccomp):' /proc/self/status
  grep MemAvailable /proc/meminfo
  fi
  df -h .
  git --version
  command -v git make
  for t in cc gcc curl openssl staticcheck golangci-lint govulncheck gitleaks /usr/bin/time; do
    command -v "$t" || echo "Optional tool unavailable: $t"
  done
  [[ -s /etc/ssl/certs/ca-certificates.crt ]] || echo "NOT VERIFIED: CA bundle"
  work=$(mktemp -d "$TMPDIR/doctor.XXXXXXXX")
  trap 'rm -f -- "$work/probe.go" "$work/probe" "$work/check" && rmdir "$work" || exit 1' EXIT
  printf first > "$work/check"
  [[ $(cat "$work/check") == first ]]
  printf second > "$work/check"
  [[ $(cat "$work/check") == second ]]
  unlink "$work/check"
  echo "PASS: local file operations"
  require_go
  command -v go
  command -v gofmt || { echo "BLOCKED: gofmt missing"; exit 127; }
  go version
  go env GOOS GOARCH CGO_ENABLED GOMOD GOCACHE GOMODCACHE GOTMPDIR
  go tool vet -V
  cat > "$work/probe.go" <<'GO'
package main
import ("fmt"; "net"; "time"; "os"; "io"; "errors")
func probe(network, host string) (result error) {
 cleanup:=func(c io.Closer){result=errors.Join(result,c.Close())}
 l,err:=net.Listen(network,net.JoinHostPort(host,"0"))
 if err!=nil{return err}
 defer cleanup(l)
 deadline:=time.Now().Add(2*time.Second)
 if err=l.(*net.TCPListener).SetDeadline(deadline);err!=nil{return err}
 c,err:=net.DialTimeout(network,l.Addr().String(),time.Second)
 if err!=nil{return err}
 defer cleanup(c)
 s,err:=l.Accept()
 if err!=nil{return err}
 defer cleanup(s)
 if err=c.SetDeadline(deadline);err!=nil{return err}
 if err=s.SetDeadline(deadline);err!=nil{return err}
 if _,err=c.Write([]byte{42});err!=nil{return err}
 var b [1]byte
 if _,err=io.ReadFull(s,b[:]);err!=nil{return err}
 if b[0]!=42{return fmt.Errorf("incorrect byte")}
 return nil
}
func main(){
 failed:=false
 for _,p:=range [][2]string{{"tcp4","127.0.0.1"},{"tcp6","::1"}}{
  if err:=probe(p[0],p[1]);err!=nil{if _,e:=fmt.Println("FAIL",p[0],err);e!=nil{os.Exit(1)};failed=true}else if _,e:=fmt.Println("PASS",p[0]);e!=nil{os.Exit(1)}
 }
 if failed{os.Exit(1)}
}
GO
  go build -o "$work/probe" "$work/probe.go"
  "$work/probe"
)
case $1 in
 doctor) doctor; exit 0 ;;
 secrets) python3 -BIS scripts/scan.py; exit 0 ;;
esac
[[ -f go.mod && ! -L go.mod ]] || { echo "BLOCKED: project module missing"; exit 2; }
require_go
export GOFLAGS="$GOFLAGS -mod=readonly"
build() {
  [[ $(go list -f '{{.Name}}' .) == main ]] || { echo "FAIL: missing root main package"; exit 1; }
  (
    [[ ! -L $base/bin/netexplain ]] || exit 2
    [[ ! -L $base/bin/netexplain-dev ]] || exit 2
    go build -o "$base/bin/netexplain-dev" .
    echo "Development bytes: $(wc -c < "$base/bin/netexplain-dev")"
    CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$base/bin/netexplain" .
    "$base/bin/netexplain" --version
    "$base/bin/netexplain" check --help
    echo "Release bytes: $(wc -c < "$base/bin/netexplain")"
  )
}
lint() {
  dirs=$(go list -f '{{.Dir}}' ./...)
  while IFS= read -r dir; do
    [[ $dir == "$root" || $dir == "$root/"* ]] || exit 2
    for file in "$dir"/*.go; do
      [[ -f $file && ! -L $file ]] || exit 2
      diff=$(gofmt -l "$file")
      if [[ -n $diff ]]; then echo "Needs gofmt: $diff"; exit 1; fi
    done
  done <<< "$dirs"
  go vet ./...
  staticcheck ./...
  golangci-lint run --no-config --enable gosec ./...
}
security() {
  go mod tidy -diff
  go mod verify
  python3 -BIS scripts/test_scan.py
  python3 -BIS scripts/scan.py
}
# Upgrade this allowlist only after reviewing a supported patch and repeating the matrix.
release_toolchain() {
  [[ $(go env GOVERSION) == go1.26.12 ]] || {
    echo "BLOCKED: unreviewed release compiler, expected go1.26.12" >&2
    exit 2
  }
}
scan_db=https://vuln.go.dev
vulnerability() {
  local log status
  command -v govulncheck >/dev/null || { echo "BLOCKED: missing govulncheck"; return 2; }
  log=$(mktemp "$base/reports/vulnerability.XXXXXXXX")
  status=0
  govulncheck -db "$scan_db" "$@" >"$log" 2>&1 || status=$?
  cat "$log"
  bash "$root/scripts/check-vulnerability-result.sh" "$status" "$log"
}
race() {
  if [[ $(go env CGO_ENABLED) == 1 ]] && command -v cc >/dev/null; then
    go test -count=1 -race ./...
  else
    echo "BLOCKED: race detector requires cgo and a C compiler"
    exit 2
  fi
}
coverage() {
  [[ ! -L $base/reports/coverage.out ]] || exit 2
  go test -count=1 -coverprofile="$base/reports/coverage.out" ./...
  go tool cover -func="$base/reports/coverage.out"
  awk 'NR > 1 {total += $2; if ($3 > 0) hit += $2} END {if (!total || hit * 100 < total * 90) {print "FAIL: statement coverage below 90%"; exit 1}}' "$base/reports/coverage.out"
}
benchmark() {
  out=$(mktemp "$base/reports/run.XXXXXXXX")
  trap 'unlink "$out"' EXIT
  local digest
  if command -v sha256sum >/dev/null; then digest=$(sha256sum "$base/bin/netexplain")
  else digest=$(shasum -a 256 "$base/bin/netexplain"); fi
  NETEXPLAIN_BENCH_SHA256=${digest%% *} NETEXPLAIN_BENCH_BINARY=1 go test -v -run='^$' -bench=. -benchmem -count=3 ./... | tee "$out"
  if grep -q 'BLOCKED:' "$out"; then
    [[ ! -L $base/reports/benchmark-partial.txt && ! -d $base/reports/benchmark-partial.txt ]] || exit 2
    mv "$out" "$base/reports/benchmark-partial.txt"
    trap - EXIT
    echo "BLOCKED: partial benchmarks saved separately to protect the baseline"
    exit 2
  fi
  grep -q '^Benchmark' "$out" || { echo "BLOCKED: no benchmarks"; exit 2; }
  [[ ! -L $base/reports/baseline.txt && ! -L $base/reports/benchmark.txt ]] || exit 2
  if [[ ! -e $base/reports/baseline.txt ]]; then ln "$out" "$base/reports/baseline.txt"; fi
  [[ ! -d $base/reports/benchmark.txt ]] || exit 2
  mv "$out" "$base/reports/benchmark.txt"
  trap - EXIT
  diff -u "$base/reports/"{baseline,benchmark}.txt || [[ $? == 1 ]]
  if [[ $(uname -s) == Linux && -x /usr/bin/time ]]; then
    /usr/bin/time -f 'Version startup elapsed=%es user=%Us system=%Ss peak=%MKiB' "$base/bin/netexplain" version
  else echo "NOT VERIFIED: GNU time unavailable"; fi
}
release() (
  release_toolchain
  local mode=$1
  if [[ $mode == offline ]]; then
    local db
    db=$(realpath -e -- "${NETEXPLAIN_VULN_DB:?Set the path to a verified extracted database}")
    [[ $db == "$base/"* && -s $db/index/db.json && -s $db/index/modules.json ]] || exit 2
    scan_db="file://$db"
  fi
  cd "$base/release"
  names=()
  for platform in linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64; do
    name=netexplain-${platform/\//-}
    if [[ $platform == windows/* ]]; then name+=.exe; fi
    [[ ! -L $name && ! -d $name ]] || exit 2
    export GOOS=${platform%/*} GOARCH=${platform#*/} CGO_ENABLED=0
    go build -trimpath -ldflags='-s -w' -o "$name" "$root"
    metadata=$(go version -m "$name")
    [[ ${metadata%%$'\n'*} == "$name: go1.26.12" ]] || exit 2
    if [[ $mode != diagnostic ]]; then
      echo "Source scan $platform"
      (cd "$root"; vulnerability ./...)
      echo "Binary scan $platform"
      vulnerability -mode=binary "$name"
    fi
    names+=("$name")
    echo "$name $(wc -c < "$name") bytes"
  done
  sums=$(mktemp ./sums.XXXXXXXX)
  trap 'if [[ -f $sums ]]; then unlink "$sums"; fi' EXIT
  [[ ! -L SHA256SUMS && ! -d SHA256SUMS ]] || exit 2
  hash=(sha256sum)
  if ! command -v sha256sum >/dev/null; then hash=(shasum -a 256); fi
  "${hash[@]}" "${names[@]}" > "$sums"
  "${hash[@]}" -c "$sums"
  mv "$sums" SHA256SUMS
)
case $1 in
 run) build "$1"; "$base/bin/netexplain" help ;;
 cross-build) release diagnostic ;;
 audit-offline) release offline ;;
 vulnerability) vulnerability ./...; release online ;;
 fuzz) GOMAXPROCS=2 GOMEMLIMIT=256MiB go test -run='^$' -fuzz=FuzzTarget -fuzztime=60s -fuzzminimizetime=2s -parallel=2 . ;;
 build) build "$1" ;;
 test) go test -count=1 ./... ;;
 test-race) race "$1" ;;
 test-coverage) coverage ;;
 lint) lint ;;
 security) security ;;
 benchmark) build "$1"; benchmark ;;
 local-check|verify|release|release-check)
   if [[ $1 == release-check || $1 == release ]]; then
     release_toolchain
     export NETEXPLAIN_REQUIRE_LOOPBACK=1
   fi
   security
   lint
   build "$1"
   tests=$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}tests{{end}}' ./...)
   grep -q tests <<< "$tests" || { echo "BLOCKED: no test files"; exit 2; }
   coverage
   race "$1"
   CGO_ENABLED=0 go test -count=1 ./...
   if [[ $1 != local-check ]]; then doctor; fi
   if [[ $1 == release-check || $1 == release ]]; then
     GOMAXPROCS=2 GOMEMLIMIT=256MiB go test -run='^$' -fuzz=FuzzTarget -fuzztime=60s -fuzzminimizetime=2s -parallel=2 .
     vulnerability ./...
     git rev-parse --verify HEAD >/dev/null || { echo "BLOCKED: no release commit"; exit 2; }
     state=$(git status --porcelain --untracked-files=all)
     [[ -z $state ]] || { echo "BLOCKED: release needs a clean checkout"; exit 2; }
     benchmark
     release online
   fi
   ;;
 *) exit 2 ;;
esac
