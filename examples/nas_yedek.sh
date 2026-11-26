#!/bin/bash
#
# nas_yedek.sh — VICIdial / Asterisk sunucu yedeği (Remote Runner için)
#
# Yedekler:
#   1) Veritabanı (mysqldump, sıkıştırılmış)        <sunucu>_db_<veritabanı>_<tarih>.sql.gz
#   2) Ayarlar (/etc, astguiclient, agi-bin, cron)  <sunucu>_ayarlar_<tarih>.tar.gz
#   3) Web dosyaları (/srv/www/htdocs, vhosts)      <sunucu>_web_<tarih>.tar.gz
#   4) İsteğe bağlı: özel sesler
#   5) Sistem bilgisi + SHA256 sağlama listesi
#
# Ses kayıtları bu script'te YOK; ayrı görev: gunluk_ses_kayitlari.sh
#
# Remote Runner bu script'e $OUTPUT_DIR verir: oraya yazılan her dosya NAS'a
# indirilir, sonra sunucudan silinir. Sunucuda iz bırakmaz.
# Elle denemek için:  OUTPUT_DIR=/yedek/deneme bash nas_yedek.sh
#
# Çıkış kodu: 0 = tamam, 1 = en az bir bölüm başarısız, 2 = başlatılamadı

set -u
set -o pipefail
umask 077

# ================================ AYARLAR ================================
DATABASES="asterisk"     # Yedeklenecek veritabanları (boşlukla ayırın)
DB_USER="root"           # "auto" = /etc/astguiclient.conf içindeki VARDB_* bilgileri
DB_PASS=""               # Boş = soket kimlik doğrulaması veya /root/.my.cnf
DB_HOST=""               # Boş = yerel sunucu
DUMP_OPTS="--routines --triggers --events --quick --hex-blob"

CONFIG_PATHS="/etc /usr/share/astguiclient /var/lib/asterisk/agi-bin /var/spool/cron"
WEB_PATHS="/srv/www/htdocs /srv/www/vhosts"
WEB_EXCLUDE="RECORDINGS"  # Web yedeğine alınmayacak klasör adları (ses kaydı bağlantısı)

SOUNDS_PATHS=""           # Özel sesler, örn. "/var/lib/asterisk/sounds" (büyük olabilir)

MIN_FREE_MB=2048          # Çıktı klasöründe en az bu kadar boş alan olmalı
# =========================================================================

TS=$(date +%Y-%m-%d_%H%M)
HOST=$(hostname -s 2>/dev/null || hostname)
ERRORS=0

# Remote Runner her satıra saat ekler; elle çalıştırmada script kendisi ekler.
STAMP=1
[ -n "${RR_RUN_ID:-}" ] && STAMP=""
ts()   { [ -n "$STAMP" ] && printf '[%s] ' "$(date +%H:%M:%S)"; }
log()  { echo "$(ts)$*"; }
warn() { echo "$(ts)UYARI: $*" >&2; }
fail() { echo "$(ts)HATA: $*" >&2; ERRORS=$((ERRORS + 1)); }
human() { numfmt --to=iec --suffix=B "$1" 2>/dev/null || echo "$1 bayt"; }
fsize() { stat -c %s "$1" 2>/dev/null || wc -c < "$1"; }

OUT="${OUTPUT_DIR:-}"
if [ -z "$OUT" ]; then
	OUT="/yedek/manuel_$TS"
	warn "OUTPUT_DIR yok (Remote Runner dışında çalışıyor); çıktı: $OUT"
fi
mkdir -p "$OUT" || { echo "HATA: $OUT oluşturulamadı" >&2; exit 2; }

# Geçici dosyalar ayrı klasörde (NAS'a inmesin); yarım kalan arşivler çıkışta silinir.
WORK=$(mktemp -d "${TMPDIR:-/tmp}/nas_yedek.XXXXXX") || { echo "HATA: geçici klasör oluşturulamadı" >&2; exit 2; }
cleanup() { rm -rf "$WORK"; rm -f "$OUT"/*.part 2>/dev/null; }
trap cleanup EXIT
trap 'exit 143' TERM INT HUP

# Aynı anda iki yedek çalışmasın.
LOCK=/var/lock/nas_yedek.lock
[ -d /var/lock ] && [ -w /var/lock ] || LOCK=/tmp/nas_yedek.lock
exec 9>"$LOCK"
if command -v flock >/dev/null 2>&1 && ! flock -n 9; then
	echo "HATA: başka bir yedekleme hâlâ çalışıyor" >&2
	exit 2
fi

# Canlı çağrıları etkilememek için düşük öncelik.
NICE="nice -n 10"
command -v ionice >/dev/null 2>&1 && NICE="ionice -c2 -n7 $NICE"

check_space() {
	local free
	free=$(df -Pm "$OUT" | awk 'NR==2 {print $4}')
	if [ -n "$free" ] && [ "$free" -lt "$MIN_FREE_MB" ]; then
		fail "Yetersiz disk alanı: $OUT içinde $free MB boş (en az $MIN_FREE_MB MB gerekli)"
		return 1
	fi
	return 0
}

# Var olan yolları "/" olmadan yazdırır (tar -C / için).
existing() {
	local p out=""
	for p in "$@"; do
		if [ -e "$p" ]; then out="$out ${p#/}"; else warn "Bulunamadı, atlandı: $p"; fi
	done
	echo "$out"
}

# make_tar <dosya> <gz|none> <tar seçenekleri ve yollar...>
make_tar() {
	local file=$1 comp=$2 z="-z" rc
	shift 2
	[ "$comp" = "none" ] && z=""
	$NICE tar -c $z -f "$file.part" -C / --warning=no-file-changed --warning=no-file-removed --ignore-failed-read "$@"
	rc=$?
	# GNU tar: 0 = tamam, 1 = bazı dosyalar okunurken değişti (normal), 2 = ciddi hata
	if [ $rc -le 1 ] && [ -s "$file.part" ]; then
		mv "$file.part" "$file"
		log "  ✓ $(basename "$file") ($(human "$(fsize "$file")"))"
		return 0
	fi
	rm -f "$file.part"
	return 1
}

log "Yedekleme başlıyor: $HOST → $OUT"
# Eski görevlerde "Argümanlar" alanında kayıt günü kalmış olabilir.
[ $# -gt 0 ] && warn "Argüman yok sayıldı ($*): ses kayıtları artık gunluk_ses_kayitlari.sh ile alınıyor"

# --------------------------------------------------------------- 1) Veritabanı
DB_CNF=""
DB_PORT=""
if [ "$DB_USER" = "auto" ]; then
	CONF=/etc/astguiclient.conf
	if [ -r "$CONF" ]; then
		get() { sed -n "s/^$1[[:space:]]*=>[[:space:]]*//p" "$CONF" | head -n 1 | tr -d '\r'; }
		DB_USER=$(get VARDB_user)
		DB_PASS=$(get VARDB_pass)
		DB_PORT=$(get VARDB_port)
		srv=$(get VARDB_server)
		if [ -z "$DB_HOST" ] && [ -n "$srv" ] && [ "$srv" != "localhost" ] && [ "$srv" != "127.0.0.1" ]; then DB_HOST=$srv; fi
		log "Veritabanı bilgileri $CONF dosyasından alındı (kullanıcı: $DB_USER)"
	else
		fail "$CONF okunamadı (DB_USER=auto)"
		DB_USER=root
	fi
fi
if [ -n "$DB_PASS" ] || [ -n "$DB_PORT" ]; then
	DB_CNF="$WORK/my.cnf"
	{
		echo "[client]"
		echo "user=$DB_USER"
		[ -n "$DB_PASS" ] && echo "password=\"$DB_PASS\""
		[ -n "$DB_PORT" ] && echo "port=$DB_PORT"
	} > "$DB_CNF"
fi
DUMP_BIN=$(command -v mariadb-dump || command -v mysqldump)
args=()
if [ -n "$DB_CNF" ]; then args+=("--defaults-extra-file=$DB_CNF"); else args+=(-u "$DB_USER"); fi
[ -n "$DB_HOST" ] && args+=(-h "$DB_HOST")

# dump_db <veritabanı> <dosya> <seçenekler...>
dump_db() {
	local db=$1 file=$2
	shift 2
	$NICE "$DUMP_BIN" "${args[@]}" "$@" "$db" 2> "$WORK/dump_err" | gzip -6 > "$file.part"
}

for db in $DATABASES; do
	[ -n "$DUMP_BIN" ] || { fail "mysqldump bulunamadı"; break; }
	check_space || break
	file="$OUT/${HOST}_db_${db}_${TS}.sql.gz"
	log "Veritabanı yedekleniyor: $db"
	ok=0
	# shellcheck disable=SC2086
	if dump_db "$db" "$file" $DUMP_OPTS; then
		ok=1
	elif grep -qiE "access denied|privilege" "$WORK/dump_err" && grep -qiE "event|trigger|routine|procedure" "$WORK/dump_err"; then
		sed 's/^/  mysqldump: /' "$WORK/dump_err" >&2
		warn "Kullanıcının trigger/event/routine yetkisi yok; bu bölümler olmadan tekrar deneniyor"
		dump_db "$db" "$file" --quick --hex-blob --skip-triggers && ok=1
	fi
	[ -s "$WORK/dump_err" ] && sed 's/^/  mysqldump: /' "$WORK/dump_err" >&2
	rm -f "$WORK/dump_err"
	# Döküm sonuna kadar yazılmış mı? (mysqldump son satıra "Dump completed" yazar)
	if [ $ok -eq 1 ] && gzip -cd "$file.part" | tail -n 1 | grep -q "Dump completed"; then
		mv "$file.part" "$file"
		log "  ✓ $(basename "$file") ($(human "$(fsize "$file")"))"
		continue
	fi
	if [ $ok -eq 1 ]; then fail "Veritabanı dökümü eksik: $db"; else fail "mysqldump başarısız: $db"; fi
	rm -f "$file.part"
done

# ------------------------------------------------------------------ 2) Ayarlar
log "Ayarlar arşivleniyor"
if check_space; then
	paths=$(existing $CONFIG_PATHS)
	if [ -z "$paths" ]; then
		fail "Ayar klasörlerinin hiçbiri bulunamadı"
	else
		# shellcheck disable=SC2086
		make_tar "$OUT/${HOST}_ayarlar_${TS}.tar.gz" gz $paths || fail "Ayar arşivi oluşturulamadı"
	fi
fi

# ------------------------------------------------------------- 3) Web dosyaları
log "Web dosyaları arşivleniyor"
if check_space; then
	paths=$(existing $WEB_PATHS)
	if [ -n "$paths" ]; then
		excl=()
		for e in $WEB_EXCLUDE; do excl+=("--exclude=*/$e"); done
		# shellcheck disable=SC2086
		make_tar "$OUT/${HOST}_web_${TS}.tar.gz" gz "${excl[@]}" $paths || fail "Web arşivi oluşturulamadı"
	else
		warn "Web klasörü bulunamadı, atlandı"
	fi
fi

# ------------------------------------------------- 4) Özel sesler (isteğe bağlı)
if [ -n "$SOUNDS_PATHS" ]; then
	log "Sesler arşivleniyor"
	if check_space; then
		paths=$(existing $SOUNDS_PATHS)
		# shellcheck disable=SC2086
		[ -n "$paths" ] && { make_tar "$OUT/${HOST}_sesler_${TS}.tar.gz" gz $paths || fail "Ses arşivi oluşturulamadı"; }
	fi
fi

# --------------------------------------------------------------- 5) Sistem bilgisi
{
	echo "Sunucu : $(hostname -f 2>/dev/null || hostname)"
	echo "Tarih  : $(date)"
	echo "Çekirdek: $(uname -a)"
	echo
	cat /etc/os-release 2>/dev/null
	echo
	command -v asterisk >/dev/null 2>&1 && asterisk -V 2>/dev/null
	command -v mysql >/dev/null 2>&1 && mysql --version 2>/dev/null
	echo
	echo "--- Disk"
	df -h 2>/dev/null
	echo
	echo "--- crontab ($(id -un))"
	crontab -l 2>/dev/null
	echo
	echo "--- astguiclient.conf (parolalar gizli)"
	sed -E 's/(pass[^=]*=>[[:space:]]*).*/\1***/I' /etc/astguiclient.conf 2>/dev/null
	echo
	echo "--- Kurulu paketler"
	{ rpm -qa 2>/dev/null || dpkg -l 2>/dev/null; } | sort
} > "$OUT/${HOST}_sistem_bilgisi_${TS}.txt" 2>&1

# Sağlama toplamları (NAS'ta doğrulamak için: sha256sum -c SHA256SUMS_....txt)
(
	cd "$OUT" || exit
	shopt -s nullglob
	files=(*.gz *.txt)
	[ ${#files[@]} -gt 0 ] && sha256sum -- "${files[@]}" > "SHA256SUMS_${TS}.txt"
)

log "Özet:"
for f in "$OUT"/*; do
	[ -f "$f" ] && log "  $(basename "$f")  $(human "$(fsize "$f")")"
done
if [ "$ERRORS" -gt 0 ]; then
	log "✗ $ERRORS bölüm başarısız"
	exit 1
fi
log "✓ Yedekleme tamamlandı"
exit 0
