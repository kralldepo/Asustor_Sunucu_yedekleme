#!/bin/bash
#
# gunluk_ses_kayitlari.sh — VICIdial / Asterisk günlük ses kaydı arşivi (Remote Runner için)
#
# Varsayılan: bir önceki günün (00:00-24:00) tüm kayıtları
#   ->  <sunucu>_ses_kayitlari_<gün>.zip  +  <sunucu>_ses_kayitlari_<gün>.zip.sha256
#
# Kaçan günler: tarih(ler)i argüman verin (Remote Runner'da: görevin "Argümanlar" alanı)
#   bash gunluk_ses_kayitlari.sh 2026-11-17
#   bash gunluk_ses_kayitlari.sh 2026-11-15 2026-11-17
# Çalıştırdıktan sonra Argümanlar alanını geri boşaltın (yoksa her gece aynı günler alınır).
# Bugünün tarihi verilirse gün bitmediği için arşivin adı ..._<gün>_eksik.zip olur.
#
# Hangi kayıt hangi güne düşer? Dosyanın değişiklik zamanı:
#   <gün> 00:00 < zaman <= ertesi gün 00:00   (her kayıt tek bir güne düşer)
#
# Remote Runner bu script'e $OUTPUT_DIR verir: oluşan arşivler NAS'a indirilir ve
# sunucudan silinir. Elle denemek için:  OUTPUT_DIR=/yedek/deneme bash gunluk_ses_kayitlari.sh
# NAS'ta doğrulamak için:  sha256sum -c <arşiv>.sha256
#
# Çıkış kodu: 0 = tamam (kaydı olmayan gün hata sayılmaz), 1 = en az bir gün başarısız,
#             2 = başlatılamadı

set -u
set -o pipefail
umask 077

# ================================ AYARLAR ================================
RECORDINGS_DIR="/var/spool/asterisk/monitorDONE"  # Ses kayıtlarının klasörü
RECORDINGS_EXCLUDE=""     # Alınmayacak alt klasörler, örn. "ORIG" (MP3'e çevrildiyse WAV asılları)
RECORDINGS_FORMAT="zip"   # zip (Windows'ta doğrudan açılır) veya tar
MIN_FREE_MB=2048          # Arşiv oluştuktan sonra çıktı klasöründe en az bu kadar boş alan kalmalı
# =========================================================================

HOST=$(hostname -s 2>/dev/null || hostname)
ERRORS=0

# Remote Runner her satıra saat ekler; elle çalıştırmada script kendisi ekler.
STAMP=1
[ -n "${RR_RUN_ID:-}" ] && STAMP=""
ts()    { [ -n "$STAMP" ] && printf '[%s] ' "$(date +%H:%M:%S)"; }
log()   { echo "$(ts)$*"; }
warn()  { echo "$(ts)UYARI: $*" >&2; }
fail()  { echo "$(ts)HATA: $*" >&2; ERRORS=$((ERRORS + 1)); }
human() { numfmt --to=iec --suffix=B "$1" 2>/dev/null || echo "$1 bayt"; }
fsize() { stat -c %s "$1" 2>/dev/null || wc -c < "$1"; }

OUT="${OUTPUT_DIR:-}"
if [ -z "$OUT" ]; then
	OUT="/yedek/manuel_ses_kayitlari"
	warn "OUTPUT_DIR yok (Remote Runner dışında çalışıyor); çıktı: $OUT"
fi
mkdir -p "$OUT" || { echo "HATA: $OUT oluşturulamadı" >&2; exit 2; }

# Geçici listeler ayrı klasörde (NAS'a inmesin); yarım kalan arşivler çıkışta silinir.
WORK=$(mktemp -d "${TMPDIR:-/tmp}/gunluk_ses.XXXXXX") || { echo "HATA: geçici klasör oluşturulamadı" >&2; exit 2; }
cleanup() { rm -rf "$WORK"; rm -f "$OUT"/.kayitlar_tmp.* 2>/dev/null; }
trap cleanup EXIT
trap 'exit 143' TERM INT HUP

# Aynı anda iki kez çalışmasın.
LOCK=/var/lock/gunluk_ses_kayitlari.lock
[ -d /var/lock ] && [ -w /var/lock ] || LOCK=/tmp/gunluk_ses_kayitlari.lock
exec 9>"$LOCK"
if command -v flock >/dev/null 2>&1 && ! flock -n 9; then
	echo "HATA: bu script zaten çalışıyor" >&2
	exit 2
fi

# Canlı çağrıları etkilememek için düşük öncelik.
NICE="nice -n 10"
command -v ionice >/dev/null 2>&1 && NICE="ionice -c2 -n7 $NICE"

[ -d "$RECORDINGS_DIR" ] || { echo "HATA: kayıt klasörü yok: $RECORDINGS_DIR" >&2; exit 2; }
fmt=$RECORDINGS_FORMAT
case "$fmt" in
	zip | tar) ;;
	*) echo "HATA: RECORDINGS_FORMAT zip veya tar olmalı (şu an: $fmt)" >&2; exit 2 ;;
esac
if [ "$fmt" = "zip" ] && ! command -v zip >/dev/null 2>&1; then
	warn "zip komutu yok (kurulum: zypper install zip), tar kullanılıyor"
	fmt=tar
fi

# Hangi günler? Öncelik: argüman > dün
TODAY=$(date +%F)
if [ $# -gt 0 ]; then
	DAYS="$*"
	DAYS=${DAYS//,/ }
else
	DAYS=$(date -d "$TODAY -1 day" +%F)
fi

prune=()
for e in $RECORDINGS_EXCLUDE; do prune+=(-path "./$e" -prune -o); done

log "Ses kayıtları: $HOST, $RECORDINGS_DIR → $OUT"

for day in $DAYS; do
	if ! [[ "$day" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || [ "$(date -d "$day" +%F 2>/dev/null)" != "$day" ]; then
		fail "Geçersiz tarih: $day (YYYY-AA-GG olmalı, örn. 2026-11-17)"
		continue
	fi
	if [[ "$day" > "$TODAY" ]]; then
		fail "$day henüz gelmedi"
		continue
	fi
	next=$(date -d "$day +1 day" +%F)
	name="${HOST}_ses_kayitlari_${day}"
	if [ "$day" = "$TODAY" ]; then
		name="${name}_eksik"
		warn "$day günü henüz bitmedi; şu ana kadarki kayıtlar alınıyor"
	fi
	log "$day günü kayıtları aranıyor"

	# Gün sınırı: $day 00:00 < değişiklik zamanı <= $next 00:00
	if ! touch -d "$day 00:00:00" "$WORK/gun_bas" || ! touch -d "$next 00:00:00" "$WORK/gun_son"; then
		fail "$day için gün sınırı ayarlanamadı"
		continue
	fi
	( cd "$RECORDINGS_DIR" && find . ${prune[@]+"${prune[@]}"} -type f -newer "$WORK/gun_bas" ! -newer "$WORK/gun_son" -printf '%s %P\n' ) > "$WORK/kayit_ham"
	frc=$?
	count=$(wc -l < "$WORK/kayit_ham")
	if [ $frc -ne 0 ] && [ "$count" -eq 0 ]; then
		fail "$day kayıtları aranamadı (find kodu $frc)"
		continue
	fi
	[ $frc -ne 0 ] && warn "Bazı klasörler okunamadı (find kodu $frc); bulunan kayıtlarla devam ediliyor"
	if [ "$count" -eq 0 ]; then
		warn "$day için kayıt bulunamadı"
		continue
	fi
	total=$(awk '{s += $1} END {printf "%.0f", s}' "$WORK/kayit_ham")
	log "  $count kayıt bulundu, toplam $(human "$total")"

	free=$(df -Pm "$OUT" | awk 'NR==2 {print $4}')
	need=$(( total / 1048576 + MIN_FREE_MB ))
	if [ -n "$free" ] && [ "$free" -lt "$need" ]; then
		fail "$day için yer yok: $need MB gerekli, $OUT içinde $free MB boş"
		continue
	fi

	cut -d' ' -f2- "$WORK/kayit_ham" > "$WORK/kayit_listesi"
	file="$OUT/$name.$fmt"
	tmp="$OUT/.kayitlar_tmp.$fmt"
	rm -f "$tmp"
	if [ "$fmt" = "zip" ]; then
		# -@: dosya adları listeden okunur (binlerce kayıtta ve boşluklu adlarda da çalışır)
		( cd "$RECORDINGS_DIR" && $NICE zip -q -1 -@ "$tmp" < "$WORK/kayit_listesi" )
		rc=$?
		if [ $rc -eq 18 ]; then
			warn "Bazı kayıtlar okunamadı (arada taşınmış/silinmiş olabilir)"
			rc=0
		fi
	else
		tr '\n' '\0' < "$WORK/kayit_listesi" > "$WORK/kayit_listesi0"
		$NICE tar -cf "$tmp" -C "$RECORDINGS_DIR" --null -T "$WORK/kayit_listesi0" \
			--ignore-failed-read --warning=no-file-changed --warning=no-file-removed
		rc=$?
		# GNU tar: 0 = tamam, 1 = bazı dosyalar okunurken değişti (normal), 2 = ciddi hata
		[ $rc -le 1 ] && rc=0
	fi
	if [ $rc -ne 0 ] || [ ! -s "$tmp" ]; then
		rm -f "$tmp"
		fail "$day arşivi oluşturulamadı (kod $rc)"
		continue
	fi
	if [ "$fmt" = "zip" ] && command -v unzip >/dev/null 2>&1; then
		n=$(unzip -Z1 "$tmp" 2>/dev/null | wc -l)
		[ "$n" -lt "$count" ] && warn "Arşivde $n kayıt var, $count bulunmuştu"
	fi
	mv "$tmp" "$file"
	base=$(basename "$file")
	( cd "$OUT" && $NICE sha256sum -- "$base" > "$base.sha256" ) || warn "SHA256 hesaplanamadı: $base"
	log "  ✓ $base: $count kayıt ($(human "$(fsize "$file")"))"
done

if [ "$ERRORS" -gt 0 ]; then
	log "✗ $ERRORS gün başarısız"
	exit 1
fi
log "✓ Tamamlandı"
exit 0
