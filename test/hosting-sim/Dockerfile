# Shared-hosting simulator for Remote Runner's hosting backup tests:
# vsftpd (FTP + explicit TLS, session reuse required), Pure-FTPd with TLS (the
# usual cPanel server, MLSD; port 2100), OpenSSH (SFTP/SSH),
# PHP 8.5 built-in web server, MariaDB with a WordPress-like database.
#
#   docker build -t rr-hostsim test/hosting-sim
#   docker run -d --name rr-hostsim -p 127.0.0.1:2121:21 -p 127.0.0.1:30000-30019:30000-30019 \
#     -p 127.0.0.1:2122:2100 -p 127.0.0.1:2224:22 -p 127.0.0.1:8088:8080 -p 127.0.0.1:3307:3306 rr-hostsim
#
# FTP/SFTP user: site / sitepass   MySQL: wpuser / wppass (database wpdb)
FROM node:24.21.0-alpine3.24
RUN apk add --no-cache vsftpd pure-ftpd openssh-server openssh-sftp-server mariadb mariadb-client php85 php85-mysqli openssl bash coreutils gzip \
 && ssh-keygen -A \
 && adduser -D -h /home/site -s /bin/bash site \
 && echo 'site:sitepass' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=hostsim.local" \
      -keyout /etc/ssl/private/vsftpd.key -out /etc/ssl/certs/vsftpd.crt 2>/dev/null \
 && cat /etc/ssl/private/vsftpd.key /etc/ssl/certs/vsftpd.crt > /etc/ssl/private/pure-ftpd.pem \
 && chmod 600 /etc/ssl/private/pure-ftpd.pem
COPY vsftpd.conf /etc/vsftpd/vsftpd.conf
COPY setup.sh /setup.sh
COPY seed.sql /seed.sql
RUN chmod +x /setup.sh && /setup.sh build
EXPOSE 21 22 2100 8080 3306 30000-30019
CMD ["/setup.sh", "run"]
