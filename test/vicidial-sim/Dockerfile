# VICIdial-like test server: MariaDB "asterisk" DB, Asterisk/VICIdial files, recordings.
FROM node:24.21.0-alpine3.24
RUN apk add --no-cache openssh-server openssh-sftp-server bash perl zip coreutils procps findutils tar gzip util-linux mariadb mariadb-client \
 && ssh-keygen -A && echo 'root:testpass' | chpasswd \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin yes/; s/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && mkdir -p /run/mysqld /root/.ssh && chown mysql:mysql /run/mysqld && chmod 700 /root/.ssh \
 && mysql_install_db --user=mysql --datadir=/var/lib/mysql >/dev/null
COPY setup.sh /setup.sh
CMD ["bash", "/setup.sh"]
