FROM node:24.21.0-alpine3.24
RUN apk add --no-cache openssh-server openssh-sftp-server bash perl zip coreutils procps \
 && ssh-keygen -A \
 && echo 'root:testpass' | chpasswd \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin yes/; s/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && mkdir -p /yedek/ses_kaydi /yedek/dosya /root/.ssh && chmod 700 /root/.ssh
EXPOSE 22
CMD ["/usr/sbin/sshd", "-D", "-e"]
