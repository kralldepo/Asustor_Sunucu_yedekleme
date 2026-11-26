#!/bin/bash
#
# aylik_ses_kayitlari.sh — VICIdial MP3 ses kayıtlarının aylık zip arşivi (Remote Runner için)
#
# Varsayılan: bir önceki ayın tüm kayıtları  ->  2026-10.zip
# Eski aylar: aşağıda AY="2026-06" yazın (birden fazla ay: AY="2026-06 2026-07")
#             ya da Remote Runner'da görevin "Argümanlar" alanına 2026-06 yazın.
# İçinde bulunulan ay istenirse ay bitmediği için adı 2026-11-eksik.zip olur.
#
# Hangi kayıt hangi aya düşer?
#   - Adı VICIdial tarihiyle başlıyorsa (20260915-103045_...): adındaki tarih
#     (ayın son dakikasındaki görüşme, MP3'e ertesi gün çevrilse de doğru aya girer)
#   - Başlamıyorsa: dosyanın değişiklik tarihi
#
# Remote Runner bu script'e $OUTPUT_DIR verir: oluşan zip'ler NAS'a indirilir ve
# sunucudan silinir. Elle denemek için:  OUTPUT_DIR=/yedek/deneme bash aylik_ses_kayitlari.sh
#
# Çıkış kodu: 0 = tamam, 1 = en az bir ay başarısız ya da kaydı yok, 2 = başlatılamadı

set -u
set -o pipefail
umask 077

# ================================ AYARLAR ================================
KAYIT_KLASORU="/var/spool/asterisk/monitorDONE/MP3"
AY=""            # Boş = bir önceki ay.  Örnek: AY="2026-06"  veya  AY="2026-06 2026-07"
MIN_BOS_MB=2048  # Zip oluştuktan sonra sunucu diskinde en az bu kadar boş alan kalmalı
# =========================================================================

ERRORS=0
# Remote Runner her satıra saat ekler; elle çalıştırmada script kendisi ekler.
STAMP=1
[ -n "${RR_RUN_ID:-}" ] && STAMP=""
ts()    { [ -n "$STAMP" ] && printf '[%s] ' "$(date +%H:%M:%S)"; }
log()   { echo "$(ts)$*"; }
warn()  { echo "$(ts)UYARI: $*" >&2; }
fail()  { echo "$(ts)HATA: $*" >&2; ERRORS=$((ERRORS + 1)); }
human() { numfmt --to=iec --suffix=B "$1" 2>/dev/null || echo "$1 bayt"; }

OUT="${OUTPUT_DIR:-}"
if [ -z "$OUT" ]; then
	OUT="/yedek/aylik_kayitlar"
	warn "OUTPUT_DIR yok (Remote Runner dışında çalışıyor); zip'ler $OUT klasörüne yazılacak"
fi
mkdir -p "$OUT" || { echo "HATA: $OUT oluşturulamadı" >&2; exit 2; }

# Geçici listeler ayrı klasörde; yarım kalan zip'ler çıkışta silinir.
WORK=$(mktemp -d "${TMPDIR:-/tmp}/aylik_kayit.XXXXXX") || { echo "HATA: geçici klasör oluşturulamadı" >&2; exit 2; }
cleanup() { rm -rf "$WORK"; rm -f "$OUT"/.tmp_*.zip 2>/dev/null; }
trap cleanup EXIT
trap 'exit 143' TERM INT HUP

# Aynı anda iki kez çalışmasın.
LOCK=/var/lock/aylik_ses_kayitlari.lock
[ -d /var/lock ] && [ -w /var/lock ] || LOCK=/tmp/aylik_ses_kayitlari.lock
exec 9>"$LOCK"
if command -v flock >/dev/null 2>&1 && ! flock -n 9; then
	echo "HATA: bu script zaten çalışıyor" >&2
	exit 2
fi

# Canlı çağrıları etkilememek için düşük öncelik.
NICE="nice -n 10"
command -v ionice >/dev/null 2>&1 && NICE="ionice -c2 -n7 $NICE"

[ -d "$KAYIT_KLASORU" ] || { echo "HATA: kayıt klasörü yok: $KAYIT_KLASORU" >&2; exit 2; }
command -v zip >/dev/null 2>&1 || { echo "HATA: sunucuda zip komutu yok (kurulum: zypper install zip)" >&2; exit 2; }

# Hangi aylar? Öncelik: argüman > AY ayarı > bir önceki ay
if [ $# -gt 0 ]; then
	AYLAR="$*"
elif [ -n "$AY" ]; then
	AYLAR="$AY"
else
	AYLAR=$(date -d "$(date +%Y-%m-01) -1 month" +%Y-%m)
fi
BU_AY=$(date +%Y-%m)
# VICIdial kayıt adı biçimi: YYYYAAGG-SSDDss_...
TARIHLI_AD='[12][0-9][0-9][0-9][01][0-9][0-3][0-9]-[0-9][0-9][0-9][0-9][0-9][0-9]*'

for ay in $AYLAR; do
	if ! [[ "$ay" =~ ^[0-9]{4}-(0[1-9]|1[0-2])$ ]]; then
		fail "Geçersiz ay: $ay (YYYY-AA olmalı, örn. 2026-06)"
		continue
	fi
	if [[ "$ay" > "$BU_AY" ]]; then
		fail "$ay henüz gelmedi"
		continue
	fi
	ilk="$ay-01"
	sonraki=$(date -d "$ilk +1 month" +%F)
	ad="$ay"
	if [ "$ay" = "$BU_AY" ]; then
		ad="$ay-eksik"
		warn "$ay ayı henüz bitmedi; şu ana kadarki kayıtlar alınıyor ($ad.zip)"
	fi
	log "$ay ayının kayıtları aranıyor: $KAYIT_KLASORU"

	# Ay sınırı: $ilk 00:00 < değişiklik zamanı <= $sonraki 00:00 (adı tarihsiz kayıtlar için)
	touch -d "$ilk 00:00:00" "$WORK/bas" && touch -d "$sonraki 00:00:00" "$WORK/son"
	( cd "$KAYIT_KLASORU" && find . -type f \
		\( -name "${ay/-/}[0-3][0-9]-[0-9][0-9][0-9][0-9][0-9][0-9]*" \
		-o \( ! -name "$TARIHLI_AD" -newer "$WORK/bas" ! -newer "$WORK/son" \) \) \
		-printf '%s %P\n' ) > "$WORK/liste_ham"
	adet=$(wc -l < "$WORK/liste_ham")
	toplam=$(awk '{s += $1} END {printf "%.0f", s}' "$WORK/liste_ham")
	if [ "$adet" -eq 0 ]; then
		fail "$ay için hiç kayıt bulunamadı"
		continue
	fi
	log "  $adet kayıt bulundu, toplam $(human "$toplam")"

	bos=$(df -Pm "$OUT" | awk 'NR==2 {print $4}')
	gerek=$(( toplam / 1048576 + MIN_BOS_MB ))
	if [ -n "$bos" ] && [ "$bos" -lt "$gerek" ]; then
		fail "$ay için sunucuda yer yok: $gerek MB gerekli, $OUT içinde $bos MB boş"
		continue
	fi

	cut -d' ' -f2- "$WORK/liste_ham" > "$WORK/liste"
	tmp="$OUT/.tmp_$ad.zip"
	rm -f "$tmp"
	# MP3 zaten sıkıştırılmış: -0 = sıkıştırmadan sakla (hızlı). -@: adlar listeden okunur.
	( cd "$KAYIT_KLASORU" && $NICE zip -q -0 -@ "$tmp" < "$WORK/liste" )
	rc=$?
	if [ $rc -eq 18 ]; then
		warn "Bazı kayıtlar okunamadı (arada silinmiş/taşınmış olabilir)"
		rc=0
	fi
	if [ $rc -ne 0 ] || [ ! -s "$tmp" ]; then
		rm -f "$tmp"
		fail "$ay zip'i oluşturulamadı (zip kodu $rc)"
		continue
	fi
	if command -v unzip >/dev/null 2>&1; then
		n=$(unzip -Z1 "$tmp" 2>/dev/null | wc -l)
		[ "$n" -lt "$adet" ] && warn "Zip'te $n kayıt var, $adet bulunmuştu"
	fi
	mv "$tmp" "$OUT/$ad.zip"
	log "  ✓ $ad.zip ($(human "$(stat -c %s "$OUT/$ad.zip")"))"
done

if [ "$ERRORS" -gt 0 ]; then
	log "✗ $ERRORS ay başarısız"
	exit 1
fi
log "✓ Tamamlandı"
exit 0
