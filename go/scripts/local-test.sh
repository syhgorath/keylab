#!/usr/bin/env bash
# local-test.sh - push'tan önce yerel kontrol (GitArc "Test" düğmesi ya da elle): quick | full
#   full, CI'daki işlerin macOS'taki karşılığıdır; CI'ın Linux'taki koşusunun yerini tutmaz.
set -euo pipefail
cd "$(dirname "$0")/../.."
die() { echo "HATA: $*" >&2; exit 1; }
KIP="${1:-quick}"
case "$KIP" in quick|full) ;; *) die "kullanım: $0 quick|full" ;; esac
LOG=$(mktemp -d); trap 'rm -rf "$LOG"' EXIT
ADLAR=()
basla() { # ad komut...: arka planda koşar, çıktısı bitince gösterilir
    local ad="$1" n=${#ADLAR[@]}; shift; ADLAR+=("$ad")
    ( if "$@" >"$LOG/$n" 2>&1 </dev/null; then echo "✓ $ad (${SECONDS} sn)"; else echo "::step::✖ $ad"; : > "$LOG/$n.dustu"; fi ) &
}
bitir() {
    local n dusen=0; wait
    for n in "${!ADLAR[@]}"; do
        [ -f "$LOG/$n.dustu" ] || continue
        dusen=$((dusen + 1)); echo; echo "===== DÜŞTÜ: ${ADLAR[$n]}"; { grep -nE -- '--- FAIL|^FAIL|_test\.go:[0-9]+|FAIL |^not ok|^✖|HATA|rror' "$LOG/$n" || true; } | head -40; echo "----- son satırlar"; tail -40 "$LOG/$n"
    done
    [ "$dusen" = 0 ] || { echo; echo "HATA: $dusen grup düştü" >&2; exit 1; }
    echo "✓ Hepsi geçti (${SECONDS} sn)"
}
ANA=$(git worktree list --porcelain | sed -n '1s/^worktree //p')   # ana kopya: yalıtılmış klasörde kurulu araçlar oradan kullanılır

for c in go node npm; do command -v "$c" >/dev/null || die "$c yok"; done
if [ ! -d go/webtest/node_modules/jsdom ]; then
    if [ -d "$ANA/go/webtest/node_modules/jsdom" ] && cmp -s go/webtest/package-lock.json "$ANA/go/webtest/package-lock.json"; then
        ln -s "$ANA/go/webtest/node_modules" go/webtest/node_modules
        trap 'unlink go/webtest/node_modules; rm -rf "$LOG"' EXIT
    else
        echo "::step::Arayüz testi bağımlılıkları kuruluyor (kilit dosyasıyla)"
        (cd go/webtest && npm ci --ignore-scripts --no-audit --no-fund)
    fi
fi
BETIKLER=(go/launcher/start.command go/scripts/*.sh)

bicim() { local k; k=$(cd go && gofmt -l .); [ -z "$k" ] || { echo "HATA: gofmt gerekli: $k"; return 1; }; (cd go && go vet ./...); }
diger() { local p; p=$(cd go && go list ./... | grep -v '^keylab$' | grep -v '/runner$'); (cd go && printf '%s\n' "$p" | xargs go test -short -count=1); }
# Kök paket en uzun grup: test adları listeden üçe bölünür (liste her koşuda koddan çıkar, yeni test kendiliğinden girer)
KOKN=3
kok() { # parça no
    local adlar
    adlar=$(cd go && go test . -list . | grep -E '^(Test|Example|Fuzz)' | grep -vx TestWebUI | awk -v n="$KOKN" -v k="$1" 'NR % n == k' | paste -sd '|' -)
    [ -n "$adlar" ] || { echo "HATA: kök paketin test listesi alınamadı"; return 1; }
    (cd go && go test . -run "^($adlar)\$" -short -count=1 -v | grep -vE '^=== |^    --- PASS|^--- PASS' ; exit "${PIPESTATUS[0]}")
}
runner() { (cd go && go test ./internal/runner -short -count=1); }
arayuz() { (cd go/webtest && npm test); }
betik() { local f; for f in "${BETIKLER[@]}"; do bash -n "$f" || return 1; done; shellcheck -s bash "${BETIKLER[@]}"; }
derleme() {
    local h
    cd go
    for h in linux/amd64 linux/arm64 windows/amd64 darwin/arm64; do CGO_ENABLED=0 GOOS="${h%/*}" GOARCH="${h#*/}" go build -trimpath ./... || return 1; done
    if [ "$(uname -s)" = Darwin ]; then go mod verify && CGO_ENABLED=1 go vet -tags webview . && CGO_ENABLED=1 go build -trimpath -tags webview -o /dev/null .; fi
}

echo "::step::KeyLab $KIP testi: gruplar paralel koşuyor"
basla "biçim ve vet" bicim
basla "Go testleri" diger
basla "arayüz testleri" arayuz
if command -v shellcheck >/dev/null; then basla "betikler (shellcheck)" betik; else echo "::step::shellcheck kurulu değil: betik denetimi ATLANDI"; fi
if [ "$KIP" = full ]; then
    for ((k = 0; k < KOKN; k++)); do basla "Go testleri (kök $((k + 1))/$KOKN)" kok "$k"; done
    basla "Go testleri (runner)" runner
    basla "platform derlemeleri" derleme
fi
bitir
