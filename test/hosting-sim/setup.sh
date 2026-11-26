#!/bin/bash
# build: create the site files and the database; run: start all services.
set -e
H=/home/site
W=$H/public_html

if [ "$1" = build ]; then
	mkdir -p $W/wp-content/uploads/2026/11 $W/wp-content/cache/page $W/wp-content/plugins/demo $H/mail/new $H/tmp $H/logs
	cat > $W/index.php <<'EOF'
<?php echo "Merhaba, test sitesi\n";
EOF
	cat > $W/wp-config.php <<'EOF'
<?php
define( 'DB_NAME', 'wpdb' );
define( 'DB_USER', 'wpuser' );
define( 'DB_PASSWORD', 'wppass' );
define( 'DB_HOST', 'localhost' );
$table_prefix = 'wp_';
EOF
	printf 'RewriteEngine On\n' > $W/.htaccess
	head -c 20000000 /dev/urandom > $W/wp-content/uploads/2026/11/video.mp4
	head -c 6000000 /dev/zero > $W/wp-content/uploads/2026/11/buyuk-log.txt
	for i in $(seq 1 400); do echo "dosya $i $(date +%s%N)" > $W/wp-content/plugins/demo/f$i.php; done
	for i in $(seq 1 50); do echo cache > $W/wp-content/cache/page/c$i.html; done
	echo "Türkçe içerik çğıöşü" > "$W/wp-content/uploads/çalışma şğü.txt"
	echo error > $W/error_log
	echo secret > $W/gizli.txt && chmod 000 $W/gizli.txt
	ln -s /var/log $H/access-logs
	echo "mail" > $H/mail/new/1.eml
	echo tmp > $H/tmp/x
	# a deeper tree (many small folders, like WordPress uploads) and a symlink
	# loop pointing back up, which some FTP servers list as a plain folder
	for y in 2019 2020 2021 2022 2023 2024 2025; do for m in 01 02 03 04 05 06 07 08 09 10 11 12; do
		mkdir -p $W/wp-content/uploads/$y/$m && echo "$y-$m" > $W/wp-content/uploads/$y/$m/resim.jpg; done; done
	ln -s .. $W/wp-content/geri
	chown -R site:site $H
	chown root:root $W/gizli.txt

	mkdir -p /run/mysqld && chown mysql:mysql /run/mysqld
	mariadb-install-db --user=mysql --datadir=/var/lib/mysql >/dev/null
	mariadbd --user=mysql --datadir=/var/lib/mysql --skip-networking=0 --bind-address=0.0.0.0 &
	for i in $(seq 1 30); do mariadb -e 'SELECT 1' >/dev/null 2>&1 && break; sleep 1; done
	mariadb < /seed.sql
	mariadb-admin shutdown
	wait || true
	exit 0
fi

mkdir -p /run/mysqld && chown mysql:mysql /run/mysqld
mariadbd --user=mysql --datadir=/var/lib/mysql --skip-networking=0 --port=3306 --bind-address=0.0.0.0 &
/usr/sbin/sshd
vsftpd /etc/vsftpd/vsftpd.conf &
pure-ftpd -l unix -E -A -H -Y 1 -c 50 -C 8 -p 30010:30019 -P 127.0.0.1 -S 0.0.0.0,2100 &
cd $W && su site -s /bin/sh -c "PHP_CLI_SERVER_WORKERS=4 php85 -d max_execution_time=0 -S 0.0.0.0:8080 -t $W" &
wait -n
