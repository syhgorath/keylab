#!/usr/bin/env bash
# release-gitarc.sh - GitArc'ın "Release" düğmesi ile go/scripts/release-publish.sh arasındaki köprü (bakımcı aracı, yerelde çalışır).
# GitArc sürümü $1 ile, ayarları ortamla verir (.gitarc.json > release.params). Elle deneme:
#   DRY_RUN=true go/scripts/release-gitarc.sh v$(cat VERSION)
#
# - Sürüm VERSION dosyasındakiyle aynı olmalı: burada sürüm YÜKSELTİLMEZ, önce sürüm PR'ı birleşir.
# - DRY_RUN açıkça "false" değilse yalnız deneme yapılır.
# - GitArc penceresinde terminal yoktur: passphrase macOS'un kendi penceresinde BİR KEZ sorulur ve yalnız bu koşu için açılan ssh-agent'a
#   (5 dk ömürlü; koşu bitince kapanır) girer. Günlüğe, diske ya da GitArc'a yazılmaz.
# - y/N sorulmaz: onay, GitArc'taki plan onayıdır.
# - GitArc koşuyu süre dolunca keser (bugün 120 sn). Süre azaldıysa ETİKET ATILMADAN durulur (RELEASE_DEADLINE).
set -euo pipefail
SELF="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
cd "$(dirname "$SELF")/../.."
die() { echo "HATA: $*" >&2; exit 1; }
yayin() { SSHPOCKET_SIGNING_KEY="$KEY" bash go/scripts/release-publish.sh "$@"; }

KEY="${SIGN_KEY_PATH:-$HOME/.ssh/sshpocket_release}"
# shellcheck disable=SC2088 # tırnak içindeki ~ bilerek: GitArc değeri olduğu gibi verir, burada açılır
case "$KEY" in "~/"*) KEY="$HOME/${KEY#??}" ;; esac

if [ "${1:-}" != "--ajanda" ]; then
    VERSION=$(tr -d '[:space:]' < VERSION)
    [ "${1:-}" = "v$VERSION" ] || die "GitArc'ta seçilen sürüm '${1:-yok}', VERSION dosyasında '$VERSION'. Yeni sürüm için önce VERSION ve CHANGELOG'u yükselten PR'ı birleştirin; sonra GitArc'ta v$VERSION yazın"
    # GitArc yayından sonra bu bölümü aynı sürümün başlığına taşıyan bir PR açar: başlık iki kez oluşur, maddeler de Release notuna girmemiş olur
    BEKLEYEN=$(awk '/^## \[(Unreleased|Yayımlanmamış)\]/ {f=1; next} /^## \[/ {f=0} f && NF && !/^#/' CHANGELOG.md | wc -l | tr -d ' ')
    [ "$BEKLEYEN" = 0 ] || die "CHANGELOG'da yayımlanmamış $BEKLEYEN satır var; sürüm PR'ında [$VERSION] başlığının altına taşıyın"
    SURE="${GITARC_TIMEOUT_SECONDS:-120}"
    [[ "$SURE" =~ ^[0-9]+$ ]] || die "GITARC_TIMEOUT_SECONDS sayı olmalı: '$SURE'"
    RELEASE_DEADLINE=$(( $(date +%s) + SURE - 45 )); export RELEASE_DEADLINE

    echo "::step::Ön kontroller (deneme; hiçbir şey yazılmaz)"
    yayin --dry-run
    if [ "${DRY_RUN:-true}" != "false" ]; then echo "✓ Deneme tamam: etiket ve Release oluşturulmadı"; exit 0; fi

    [ -f "$KEY" ] || die "imza anahtarı bulunamadı: $KEY"
    command -v ssh-agent >/dev/null || die "ssh-agent yok"
    # Ajan bu sürecin çocuğudur; süreç bitince ya da öldürülünce kendisi de kapanır
    # (soket /tmp altında: uzun ev klasörü yolunda soket açılamaz)
    GECICI=$(mktemp -d /tmp/yayin.XXXXXX)
    exec ssh-agent -a "$GECICI/s" "$SELF" --ajanda "$GECICI"
fi

# --- ajanın içinde ---
SOR="${2:-}"
case "$SOR" in /tmp/yayin.??????) ;; *) die "--ajanda iç kullanımdır" ;; esac
trap 'rm -rf "$SOR"' EXIT
if [ -z "${SSH_ASKPASS:-}" ] && [ -x /usr/bin/osascript ]; then
    cat > "$SOR/sor" <<'EOF'
#!/bin/sh
exec /usr/bin/osascript -e 'on run argv' \
    -e 'text returned of (display dialog (item 1 of argv) default answer "" with hidden answer with title "KeyLab sürüm imzası" giving up after 45)' \
    -e 'end run' "$1"
EOF
    chmod 700 "$SOR/sor"
    export SSH_ASKPASS="$SOR/sor" SSH_ASKPASS_REQUIRE=force
fi
echo "::step::İmza anahtarı (passphrase ayrı pencerede sorulur)"
ssh-add -q -t 300 "$KEY" </dev/null || die "anahtar açılamadı (passphrase yanlış ya da vazgeçildi); hiçbir şey yapılmadı"
echo "::step::İmzala, etiketle ve yayımla"
export RELEASE_AGENT=1
yayin --yes
echo "✓ Yayın tamam"
