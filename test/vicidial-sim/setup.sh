#!/bin/bash
mariadbd --user=mysql --datadir=/var/lib/mysql --skip-networking=0 >/var/log/mariadb.log 2>&1 &
for i in $(seq 1 30); do [ -S /run/mysqld/mysqld.sock ] && break; sleep 0.5; done
mariadb -u root <<'SQL'
CREATE DATABASE IF NOT EXISTS asterisk CHARACTER SET utf8mb4;
USE asterisk;
CREATE TABLE IF NOT EXISTS vicidial_users (user_id INT PRIMARY KEY AUTO_INCREMENT, user VARCHAR(20), full_name VARCHAR(50)) ENGINE=MyISAM;
INSERT INTO vicidial_users (user, full_name) VALUES ('6666','Yönetici Şükrü'),('1001','Ayşe Çağlar');
CREATE TABLE IF NOT EXISTS vicidial_live_agents (live_agent_id INT PRIMARY KEY, status VARCHAR(10)) ENGINE=MEMORY;
CREATE TABLE IF NOT EXISTS call_log (uniqueid VARCHAR(20) PRIMARY KEY, number_dialed VARCHAR(30), start_time DATETIME) ENGINE=MyISAM;
INSERT INTO call_log VALUES ('1700000000.1','05551234567',NOW()),('1700000000.2','02121234567',NOW());
CREATE USER IF NOT EXISTS 'cron'@'localhost' IDENTIFIED BY '1234';
GRANT SELECT,CREATE,ALTER,INSERT,UPDATE,DELETE,LOCK TABLES ON asterisk.* TO 'cron'@'localhost';
FLUSH PRIVILEGES;
SQL
mkdir -p /etc/asterisk /srv/www/htdocs/agc /srv/www/htdocs/vicidial /srv/www/vhosts/site /usr/share/astguiclient /var/lib/asterisk/agi-bin \
  /var/lib/asterisk/sounds/custom /var/spool/asterisk/monitorDONE/MP3 /var/spool/asterisk/monitorDONE/ORIG /yedek
echo "[general]" > /etc/asterisk/sip.conf; echo "[default]" > /etc/asterisk/extensions.conf
printf 'VARDB_server => localhost\nVARDB_database => asterisk\nVARDB_user => cron\nVARDB_pass => 1234\nVARDB_port => 3306\n' > /etc/astguiclient.conf
echo "<?php echo 'agc';" > /srv/www/htdocs/agc/vicidial.php; echo "<?php echo 'admin';" > /srv/www/htdocs/vicidial/admin.php
echo "site" > /srv/www/vhosts/site/index.html
ln -sfn /var/spool/asterisk/monitorDONE /srv/www/htdocs/RECORDINGS
echo "# yedek" > /usr/share/astguiclient/ADMIN_backup.pl; echo "#!/usr/bin/perl" > /var/lib/asterisk/agi-bin/agi-VDAD.agi
head -c 50000 /dev/urandom > /var/lib/asterisk/sounds/custom/karsilama.wav
# recordings: 2 recent, 2 old (10 days), plus WAV originals
for i in 1 2; do head -c 400000 /dev/urandom > /var/spool/asterisk/monitorDONE/MP3/20261118-0900${i}_1001_0555123456${i}-all.mp3; done
for i in 3 4; do f=/var/spool/asterisk/monitorDONE/MP3/20261108-1000${i}_1001_0555123456${i}-all.mp3; head -c 300000 /dev/urandom > $f; touch -d '10 days ago' $f; done
head -c 900000 /dev/urandom > /var/spool/asterisk/monitorDONE/ORIG/20261118-09001_1001_05551234561-all.wav
echo "0 3 * * * perl /usr/share/astguiclient/gunluk_yedekleme.pl" | crontab -
exec /usr/sbin/sshd -D -e
