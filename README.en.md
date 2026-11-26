<div align="center">

<img src="ui/icon.png" width="104" alt="Remote Runner icon">

# Remote Runner

**Server and web-hosting backup app for ASUSTOR NAS**

Connects to your servers over SSH, runs your scripts on a schedule and downloads the resulting backups to the NAS.<br>
Backs up web hostings (cPanel, Plesk, DirectAdmin…) as files + databases. All from one icon on the ADM desktop.

[![Release](https://img.shields.io/github/v/release/kralldepo/Asustor_Sunucu_yedekleme?label=release&color=2f6fed)](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases/latest)
[![ASUSTOR ADM](https://img.shields.io/badge/ASUSTOR%20ADM-4.0%2B-0a4fd6)](#installation)
[![Architecture](https://img.shields.io/badge/arch-ARM64%20%7C%20x86--64-5b6472)](#installation)
[![Go](https://img.shields.io/github/go-mod/go-version/kralldepo/Asustor_Sunucu_yedekleme?logo=go&logoColor=white)](go.mod)
[![Downloads](https://img.shields.io/github/downloads/kralldepo/Asustor_Sunucu_yedekleme/total?label=downloads&color=1f883d)](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-8a63d2)](LICENSE)

[Türkçe](README.md) · **English**

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/panel-dark.png">
  <img src="docs/screenshots/panel.png" alt="Remote Runner dashboard: overall status, success rate, downloaded data, last 14 days of every task" width="920">
</picture>

<sub>Servers, sites and data in the screenshots are examples. The app's interface is in Turkish; English names are given in parentheses below.</sub>

</div>

---

## Contents

- [What is it for?](#what-is-it-for)
- [Features](#features)
- [Screenshots](#screenshots)
- [How it works](#how-it-works)
- [Installation](#installation)
- [Getting started](#getting-started)
- [Settings reference](#settings-reference)
  - [General](#general-settings) · [E-mail](#e-mail-notifications) · [Telegram](#telegram-notifications) · [Server](#server-settings) · [Task](#task-settings) · [Scheduling](#scheduling) · [Hosting](#hosting-settings) · [Hosting backup task](#hosting-backup-task)
- [How the hosting backup works](#how-the-hosting-backup-works)
- [VICIdial / Asterisk backup (ready-made scripts)](#vicidial--asterisk-backup-ready-made-scripts)
- [Notifications](#notifications)
- [Security](#security)
- [Files on the NAS](#files-on-the-nas)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [Changelog](#changelog)
- [License](#license)

---

## What is it for?

| Scenario | What Remote Runner does |
|---|---|
| A Linux server has a script that makes a backup every night | Runs the script on time, downloads the produced files to the NAS, leaves nothing behind on the server |
| Call center (VICIdial / Asterisk) | Ready-made scripts for the database, configuration, web files and **call recordings** ([`examples/`](examples)) |
| Website (WordPress, WooCommerce…) | Backs up files over FTP / FTP+TLS / SFTP and databases via a PHP helper / remote MySQL / SSH; the zip is built on the NAS, using no space on the hosting |
| Collecting reports / files | Downloads files by pattern (`/opt/rapor/*.pdf`) without running any script |
| Monitoring | Live log, progress/speed, 14-day result strip, server reachability checks, **Telegram** and **e-mail** alerts |

## Features

<table>
<tr>
<td width="50%" valign="top">

**Scheduling**
- Daily · days of the week · monthly · every N hours · every N minutes · **cron**
- Several times per task; preview of the next 5 runs
- At most N tasks at the same time (default 2), the rest wait in the queue

**Scripts**
- A command on the server (`/root/yedek.sh`, `perl …/gunluk_yedekleme.pl`)
- or a script stored in the app (bash, sh, perl, python3, `#!`)
- Timeout, arguments, working directory, retry on connection errors

**Downloads (SFTP)**
- `$OUTPUT_DIR` folder, file patterns, `NAS_FETCH:` lines
- Filter: created in this run / last N hours / all
- Skip already-downloaded files · delete from the server after download
- Large folders are scanned on the server with GNU `find`

</td>
<td width="50%" valign="top">

**Hosting backup**
- FTP, FTP+TLS, FTPS, SFTP · cPanel, Plesk, DirectAdmin…
- **Fast mode**: a temporary PHP helper walks the folders on the hosting and sends files in bulk
- Unchanged files are copied from the previous zip (every archive is still a full backup)
- Databases: PHP helper / remote MySQL / SSH (mysqldump)
- *WordPress'ten bul* (find from WordPress): fills in database details from `wp-config.php`

**Destination and monitoring**
- Dated sub-folder + "keep the last N folders", NAS free-space check
- Dashboard: success rate, downloaded-data chart, server status
- History, live log, log download

**Notifications and security**
- E-mail (SMTP) and Telegram: failure / success / server unreachable
- HTTPS (ADM certificate), separate admin password
- SSH host key verification: the connection is refused if the key changes

</td>
</tr>
</table>

## Screenshots

<table>
<tr>
<td width="50%" align="center"><b>Tasks (Görevler)</b><br><img src="docs/screenshots/gorevler.png" alt="Task list"></td>
<td width="50%" align="center"><b>Servers and reachability (Sunucular)</b><br><img src="docs/screenshots/sunucular.png" alt="Servers page"></td>
</tr>
<tr>
<td align="center"><b>Hostings (Hostingler)</b><br><img src="docs/screenshots/hostingler.png" alt="Hostings page"></td>
<td align="center"><b>Run history (Geçmiş)</b><br><img src="docs/screenshots/gecmis.png" alt="Run history"></td>
</tr>
<tr>
<td align="center"><b>Task editor — script and schedule</b><br><img src="docs/screenshots/gorev-1.png" alt="Task editor 1"></td>
<td align="center"><b>Task editor — downloads, destination, alerts</b><br><img src="docs/screenshots/gorev-2.png" alt="Task editor 2"></td>
</tr>
<tr>
<td align="center"><b>Run details and log</b><br><img src="docs/screenshots/calistirma-log.png" alt="Run details and log"></td>
<td align="center"><b>Hosting editor</b><br><img src="docs/screenshots/hosting-duzenle.png" alt="Hosting editor"></td>
</tr>
</table>

<details>
<summary><b>Settings page and phone view</b></summary>
<br>

<p align="center"><img src="docs/screenshots/ayarlar.png" alt="Settings page" width="820"></p>

<p align="center">
  <img src="docs/screenshots/mobil-panel.png" alt="Dashboard on a phone" width="300">
  &nbsp;&nbsp;
  <img src="docs/screenshots/mobil-gorevler-dark.png" alt="Tasks on a phone, dark theme" width="300">
</p>

</details>

## How it works

```mermaid
flowchart LR
    U["Browser / ADM desktop"] -->|"HTTPS :9480"| RR
    subgraph NAS["ASUSTOR NAS"]
        RR["Remote Runner"]
        V[("/volume1/RemoteRunner")]
    end
    RR -->|"SSH: run script"| S["Linux servers<br/>VICIdial, Asterisk, apps"]
    S -->|"SFTP: download files"| RR
    RR <-->|"FTP / FTP+TLS / SFTP"| H["Web hosting<br/>cPanel, Plesk, DirectAdmin"]
    RR <-->|"PHP helper / MySQL / SSH"| DB[("MySQL / MariaDB")]
    RR --> V
    RR -.->|"alerts"| N["Telegram / E-mail"]
```

The flow of a script task:

```mermaid
sequenceDiagram
    autonumber
    participant Z as Scheduler
    participant RR as Remote Runner (NAS)
    participant S as Server
    participant N as Telegram / E-mail
    Z->>RR: Task is due (e.g. daily at 03:00)
    RR->>S: SSH connection, host key is verified
    RR->>S: Script is uploaded to a temporary folder and run
    S-->>RR: Output streams line by line into the live log
    RR->>S: Files in $OUTPUT_DIR and the patterns are downloaded over SFTP
    RR->>RR: Written to /volume1/... (dated) folder, old folders pruned
    RR->>S: Temporary files are deleted, nothing is left on the server
    RR-)N: Result notification (with the last log lines on failure)
```

## Installation

### 1. Download the package

| NAS CPU | Package | Example models |
|---|---|---|
| **ARM64** (Realtek, Marvell) | [`remoterunner_1.0.7_arm64.apk`](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases/download/v1.0.7/remoterunner_1.0.7_arm64.apk) | AS1104T and other AS11xx, AS33xx, AS40xx |
| **x86-64** (Intel, AMD) | [`remoterunner_1.0.7_x86-64.apk`](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases/download/v1.0.7/remoterunner_1.0.7_x86-64.apk) | Nimbustor, Lockerstor, Flashstor… |

Not sure? Check the CPU name in the **System Information** app in ADM. All versions: [Releases](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases).
Requirement: ADM 4.0 or later (in use on an AS1104T with ADM 5.x).

### 2. Install it in App Central

1. ADM → **App Central** → **Management** → **Manual Install**.
2. Select the downloaded `.apk` and install it. Confirm the *unverified app* warning.
3. The installer creates a shared folder named `RemoteRunner` and starts the app.
4. Click the **Remote Runner** icon on the ADM desktop, or open `https://<NAS-IP>:9480`.
   If the browser shows a certificate warning (ADM's default certificate), continue.
5. On first start, set an **admin password** for the app (independent of your ADM password, at least 8 characters).

> **Update:** install the new `.apk` the same way; settings, keys and history are kept.<br>
> **Uninstall:** remove it from App Central; downloaded files in the `RemoteRunner` folder are not deleted.

## Getting started

1. **Sunucular → Yeni sunucu** (Servers → New server): address, port, user (e.g. `root`).
   Choose **Uygulama anahtarı** (app key) as authentication, enter the server password once and press
   **Anahtarı sunucuya yükle** (install key on server) — the password is not stored.
   **Bağlantıyı test et** (test connection) also checks that SFTP works.
2. **Görevler → Yeni görev** (Tasks → New task): choose what runs, when it runs, and what is downloaded where
   ([ready-made scripts](#vicidial--asterisk-backup-ready-made-scripts) for VICIdial). For websites: **Hostingler → Yeni hosting**.
3. **Ayarlar** (Settings): set up e-mail and/or Telegram and send a test message.
4. Run the task right away with **▶**; clicking a running task opens the live log and progress.

## Settings reference

The interface is in Turkish; labels are shown exactly as on screen, with an English translation.

### General settings

**Ayarlar → Genel** (Settings → General)

| Setting | Default | Values | Description |
|---|---|---|---|
| Saat dilimi (time zone) | NAS time zone | IANA name, e.g. `Europe/Istanbul` | All schedules run in this time zone |
| Aynı anda en fazla çalışan görev (max. concurrent tasks) | `2` | 1 – 8 | The rest wait in the queue |
| NAS'ta boş bırakılacak alan (GB) (free space to keep) | `2` | 0 – 100000 | A download is not started if it would push free space below this |
| Geçmiş saklama süresi (gün) (history retention, days) | `90` | 1 – 3650 | Older run records and logs are deleted |
| Sunucu erişim kontrolü (dakika) (reachability check, min) | `15` | 0 – 1440 (`0` = off) | Every server is probed over SSH at this interval: latency, load, disk usage |
| Sunucuya ulaşılamadığında ve tekrar ulaşıldığında bildir (alert on down / up) | on | — | Alert after 2 failed checks in a row, "reachable again" message when it recovers |

### E-mail notifications

| Setting | Default | Description |
|---|---|---|
| E-posta bildirimlerini etkinleştir (enable) | off | |
| SMTP sunucusu (SMTP server) | — | e.g. `smtp.gmail.com`, `smtp.office365.com` |
| Port / Güvenlik (security) | `587` / STARTTLS | **STARTTLS (587)**, **SSL/TLS (465)** or **Yok (25)** (none) |
| Kullanıcı adı, Parola (user, password) | — | Gmail / Microsoft 365 may require an *app password*. Once saved, the password is never shown again |
| Gönderen adresi (from) | user name | |
| Alıcılar (recipients) | — | Several addresses: separate with commas, semicolons or spaces |

**Test e-postası** (test e-mail) tries the settings without saving them. The outcome of every notification is shown in the **Son gönderim** (last delivery) line.

### Telegram notifications

1. In Telegram, create a bot with **@BotFather** → `/newbot` and paste the token into **Bot token**.
2. Open the chat with your bot and press **Start** (for a group, add the bot and write a message in the group).
3. **Chat ID'yi bul** (find chat ID) → pick yourself or the group → **Test mesajı** (test message) → **Ayarları kaydet** (save).

| Chat ID example | Meaning |
|---|---|
| `123456789` | A person (private chat with the bot) |
| `-1001234567890` | Group / supergroup |
| `@channel_name` | Public channel (the bot must be an admin of the channel) |

- The chat ID can't be the number at the start of the token (the bot's own ID); the app refuses to save it.
- On temporary network / Telegram errors a notification is retried 3 more times (after 10 s, 1 min, 5 min).
- If a group is upgraded to a supergroup, the message goes to the new chat ID and the setting is updated.
- Each notification's outcome is written to the task log (*Telegram bildirimi gönderildi / gönderilemedi*) and the **Son gönderim** line.

### Server settings

**Sunucular → Yeni sunucu / Düzenle** (Servers → New / Edit)

| Field | Description |
|---|---|
| Ad (name) | A unique name (e.g. `VICIdial-01`) |
| Adres, Port | IP or host name; port defaults to `22` |
| Kullanıcı (user) | e.g. `root` or a dedicated backup user |
| Kimlik doğrulama (authentication) | **Uygulama anahtarı** (app key, recommended; an ed25519 key generated on the NAS) · **Parola** (password) · **Özel anahtar** (private key, + optional passphrase) |
| Notlar (notes) | Free text |

- **Anahtarı sunucuya yükle** (install key on server): adds the app's public key to `~/.ssh/authorized_keys` on the server. The password is used once and not stored. To add it by hand, copy it with the **Anahtar** / **Komut** (key / command) buttons at the bottom of the **Sunucular** page.
- **Bağlantıyı test et** (test connection): tries the SSH login and SFTP.
- The server's SSH host key is saved on the first connection; if it changes later, the connection is refused. If the server was reinstalled: **Kayıtlı sunucu anahtarını sıfırla** (reset saved host key).

### Task settings

**Görevler → Yeni görev / Düzenle** (Tasks → New / Edit) — form sections in on-screen order:

<details open>
<summary><b>General and "what runs on the server?"</b></summary>
<br>

| Field | Default | Description |
|---|---|---|
| Görev adı (task name) | — | Up to 80 characters, unique |
| Sunucu (server) | — | The server the task runs on |
| Görev etkin (enabled) | on | When off, the schedule doesn't run; it can still be started by hand |
| **Sunucudaki komut / script** (command on the server) | | An existing command: `/root/yedek.sh`, `perl /usr/share/astguiclient/gunluk_yedekleme.pl` |
| **Script'i burada yaz** (write the script here) | | Stored on the NAS (up to 1 MB), uploaded to the server for each run and deleted afterwards. **Dosyadan yükle** imports a file |
| Yorumlayıcı (interpreter) | `bash` | `bash`, `sh`, `perl`, `python3` or *Doğrudan* (direct, by the `#!` line) |
| Argümanlar (arguments) | empty | Arguments passed to the script (e.g. a date for missed days) |
| **Script yok, sadece dosya indir** (no script, download only) | | Only downloads the files matching the patterns |
| Çalışma dizini (working directory) | user's home | |
| Zaman aşımı (dakika) (timeout, min) | `0` = unlimited | Up to 10080 (7 days). The script is stopped when time runs out |

Variables passed to the script:

| Variable | Description |
|---|---|
| `$OUTPUT_DIR` | **Every file** written here is downloaded to the NAS, then deleted from the server |
| `$RR_TMP_DIR` | The run's private temporary folder (`$OUTPUT_DIR` is inside it) |
| `$RR_JOB_NAME`, `$RR_RUN_ID` | Task name and run ID |
| `NAS_FETCH:/full/path/file.zip` | A file printed in such an output line is downloaded too |

A non-zero exit code marks the task as **failed** and sends a notification.

</details>

<details open>
<summary><b>Files to download and destination folder</b></summary>
<br>

| Field | Default | Description |
|---|---|---|
| Script'in `$OUTPUT_DIR` klasörüne yazdığı dosyaları indir (download `$OUTPUT_DIR`) | on | |
| Çıktıdaki `NAS_FETCH:` satırlarında yazan dosyaları indir (download `NAS_FETCH:` files) | off | |
| Sunucudaki dosya yolları / desenleri (paths / patterns on the server) | empty | One per line. `*` and `?` wildcards; a folder downloads everything below it. For large folders write the folder path instead of a wildcard: only new files are scanned on the server |
| Desenle eşleşen hangi dosyalar indirilsin? (which matching files?) | all matching | **Sadece bu çalıştırmada oluşan / değişen** (created/changed in this run) · **Son N saat içinde değişen** (changed in the last N hours, 1 – 8760) · **Eşleşen tüm dosyalar** (all) |
| Daha önce indirilmiş dosyaları tekrar indirme (skip already downloaded) | off | Same path, size and date; a file already on the NAS with the same size and date is skipped too |
| Script hata verse de dosyaları indir (download even if the script fails) | off | To keep partial backups |
| İndirme başarılı olunca dosyaları sunucudan sil (delete from server after download) | off | Only files taken by pattern / `NAS_FETCH` (`$OUTPUT_DIR` is always cleaned up) |
| Klasör (destination on the NAS) | `/volume1/RemoteRunner` | Must be inside a shared folder. **Seç** opens a folder picker; **Oluştur ve seç** creates a missing one |
| Her çalıştırma için tarihli alt klasör oluştur (dated sub-folder) | off | Format: `2026-11-18_03-00-00` |
| En fazla N tarihli klasör sakla (keep at most N folders) | `0` = all | 0 – 10000. Older ones are deleted after a successful run |

</details>

<details open>
<summary><b>Notifications and advanced</b></summary>
<br>

| Field | Default | Description |
|---|---|---|
| Başarısız olursa bildirim gönder (notify on failure) | on | Together with the last 15 log lines |
| Başarılı olunca da bildirim gönder (notify on success too) | off | With the list of downloaded files |
| Bağlantı hatasında tekrar dene (retry on connection error) | — | *Deneme* (none), 1, 2, 3 or 5 times; waits 30 s, 60 s, 90 s… between attempts |
| Sunucudaki geçici klasör konumu (temp folder on the server) | `$TMPDIR` or `/tmp` | If `$OUTPUT_DIR` will hold big files, pick a disk with enough space (e.g. `/yedek`) |

Temporary folders older than 8 days left on a server by a dropped connection are cleaned up on the next run.
If a task is still running when it is due again, the new run is skipped.

</details>

### Scheduling

Each task can have several times (**Zaman ekle** — add time); the next 5 runs (with the time zone) are shown under the form.

| Type | Settings | Example |
|---|---|---|
| Her gün (daily) | time | every day at 03:00 |
| Haftanın günleri (days of week) | days + time | Mon–Fri 18:30 |
| Her ay (monthly) | day of month (1 – 31) + time | the 1st of every month at 04:00 |
| Saat aralığıyla (every N hours) | every N hours, minute | every 4 hours at :15 |
| Dakika aralığıyla (every N minutes) | every N minutes | every 30 minutes |
| Gelişmiş (cron) | 5-field cron expression or a shortcut like `@daily` | `0 2 * * 1-5` |

### Hosting settings

**Hostingler → Yeni hosting / Düzenle** (Hostings → New / Edit)

| Section | Field | Description |
|---|---|---|
| Bağlantı (connection) | Bağlantı türü (type) | **FTP + TLS** (recommended) · **SFTP** · **FTPS (port 990)** · **FTP** (unencrypted) |
| | Address, port, user, password | FTP / SSH details from the hosting panel |
| | Yedek kök klasörü (backup root) | Empty = the login folder (recommended) |
| Site ve hızlı yedek (site & fast backup) | Site adresi (site URL, recommended) | e.g. `https://www.yourdomain.com` — the PHP helper is called at this address |
| | Web kök klasörü (web root) | The site's folder on FTP, e.g. `public_html` |
| | Hızlı mod (fast mode) | Fetch files with the PHP helper too (much faster; needs the site URL) |
| Veritabanı (database) | Yedekleme yöntemi (method) | **PHP yardımcısı** (PHP helper, recommended) · **Uzak MySQL** (remote MySQL) · **SSH (mysqldump)** · **Veritabanı yok** (no database) |
| | Server / port | For PHP and SSH: the address as seen from the hosting (usually `localhost`); for remote MySQL: the address the NAS connects to |
| | Databases | Name, user, password. **WordPress'ten bul** fills them in from `wp-config.php` |

**Bağlantıyı test et** (test connection) tries FTP, the web root and every database. On shared hosting the FTP certificate
is usually issued for the server's own name; the test shows it and **Bu sertifikaya güven** (trust this certificate) pins it
(you are warned if it changes).

### Hosting backup task

Saving a hosting creates a suggested task: daily at 02:30, dated folder, last 14 backups.

| Field | Default | Description |
|---|---|---|
| Dosyalar (files) | on | Read over FTP/SFTP, zipped on the NAS |
| Klasörler (folders) | `/` (all) | Relative to the backup root, one per line |
| Hariç tutulacaklar (exclude) | `error_log`, `*.log`, `/tmp`, `/logs`, `/access-logs`, `/.trash`, `/.cagefs`, `/.cpanel`, `/.cl.selector`, `/.softaculous`, `wp-content/cache` | `error_log`, `*.log`: this name anywhere · `wp-content/cache`: this folder anywhere · `/tmp`: only at the root |
| Değişmeyen dosyaları önceki yedekten kopyala (reuse unchanged files) | on | Only new and changed files are downloaded; the archive is still complete |
| Veritabanları (databases) | all | Pick from the databases defined on the hosting |
| Sıkıştırma (compression) | Hızlı (fast, recommended) | **Hızlı** (fast) · **Normal** (a bit smaller, slower) · **Sıkıştırmasız** (store, fastest). Images, videos, zips etc. are always stored as-is; databases are always compressed |
| Schedule, destination, keep N backups, notifications, retries | | As for script tasks |

## How the hosting backup works

No archive or temporary file piles up on the hosting; the zip is built on the NAS and your quota stays untouched.

```mermaid
flowchart TD
    A["Hosting backup starts"] --> F{"Site URL set?"}
    F -->|"Yes: fast mode"| P["PHP helper<br/>walks the hosting,<br/>sends in bulk"]
    F -->|"No"| T["FTP / SFTP<br/>6 parallel connections"]
    P --> C{"Same file in the<br/>previous backup?"}
    T --> C
    C -->|"Yes"| R["Copy from the<br/>previous zip"]
    C -->|"No"| D["Download"]
    R --> Z[("name_dosyalar_date.zip")]
    D --> Z
    A --> M["Databases"]
    M --> Y["PHP helper<br/>Remote MySQL<br/>SSH mysqldump"]
    Y --> K[("name_db_database_date.zip")]
```

- **Files** are zipped on the NAS (`<hosting>_dosyalar_<date>.zip`). Images, videos, zips etc. are stored without recompression. Unreadable files are skipped and shown as warnings; an interrupted archive is kept as `_EKSIK.zip` (incomplete).
  - **Fast mode** (default when a site URL is set): FTP needs a separate connection for every folder and file, so the difference is huge on sites with thousands of files. Files PHP can't read and files over 256 MB are fetched over FTP.
  - **Reuse from the previous backup** (default): files with the same size and modification time are copied from the previous zip; only new / changed files are downloaded.
- Each **database** goes into its own zip (`<hosting>_db_<name>_<date>.zip`, containing `<name>.sql`), using one of:
  - **PHP helper** (recommended, works on any PHP hosting): a randomly named temporary PHP file is uploaded to the web root, refuses to work without a secret token, streams the dump gzip-compressed over HTTPS to the NAS and is deleted right away (if deletion fails, it disables itself after 12 hours).
  - **Remote MySQL**: the NAS connects to the hosting's MySQL directly (allow the NAS's public IP in cPanel → *Remote MySQL*).
  - **SSH (mysqldump)**: if the hosting has SSH; the output is streamed without being written to disk.
- Dumps can be restored with `mysql` / phpMyAdmin (tables, views, triggers and procedures included).

## VICIdial / Asterisk backup (ready-made scripts)

| Script | What it does | Suggested schedule |
|---|---|---|
| [`examples/nas_yedek.sh`](examples/nas_yedek.sh) | Database (`.sql.gz`), configuration (`/etc`, astguiclient, AGI, cron), web files, system info, SHA256 list | daily 03:00 |
| [`examples/gunluk_ses_kayitlari.sh`](examples/gunluk_ses_kayitlari.sh) | Previous day's call recordings → `<server>_ses_kayitlari_<day>.zip` + `.sha256` | daily 01:30 |
| [`examples/aylik_ses_kayitlari.sh`](examples/aylik_ses_kayitlari.sh) | Previous month's MP3 recordings → `2026-10.zip` | 1st of each month 04:00 |

All of them write to `$OUTPUT_DIR`; the app downloads the files to the NAS and leaves nothing on the server.

<details>
<summary><b>Task — database and files (<code>nas_yedek.sh</code>)</b></summary>
<br>

*Script'i burada yaz* → *Dosyadan yükle* → `nas_yedek.sh`, interpreter `bash`, timeout 120 min, daily 03:00,
download `$OUTPUT_DIR` ✓, *download even if the script fails* ✓, destination `/volume1/RemoteRunner/VICIdial/Gunluk`,
dated folder ✓ (keep 30), temp folder on the server `/yedek`.

Settings at the top of the script:

| Setting | Default | Description |
|---|---|---|
| `DATABASES` | `asterisk` | Databases to back up (space separated) |
| `DB_USER` | `root` | `auto` = the `VARDB_*` details in `/etc/astguiclient.conf` (use it if you get "Access denied") |
| `DB_PASS`, `DB_HOST` | empty | Empty = socket authentication / `/root/.my.cnf`, local server |
| `CONFIG_PATHS` | `/etc /usr/share/astguiclient /var/lib/asterisk/agi-bin /var/spool/cron` | Folders in the configuration archive |
| `WEB_PATHS`, `WEB_EXCLUDE` | `/srv/www/htdocs /srv/www/vhosts`, `RECORDINGS` | Web archive and excluded folder names |
| `SOUNDS_PATHS` | empty | Custom sounds, e.g. `/var/lib/asterisk/sounds` |
| `MIN_FREE_MB` | `2048` | Minimum free space needed in the output folder |

Exit code: `0` OK, `1` at least one section failed, `2` could not start.

</details>

<details>
<summary><b>Task — daily call recordings (<code>gunluk_ses_kayitlari.sh</code>)</b></summary>
<br>

Archives the previous day's (00:00–24:00) recordings as `<server>_ses_kayitlari_<day>.zip` and writes `<archive>.sha256` next to it
(verify on the NAS with `sha256sum -c`).

*Dosyadan yükle* → `gunluk_ses_kayitlari.sh`, interpreter `bash`, timeout 120 min, daily 01:30
(before the backup task, so they don't load the disk at the same time), download `$OUTPUT_DIR` ✓, *download even if the script fails* ✓,
destination `/volume1/RemoteRunner/VICIdial/SesKayitlari`, temp folder on the server `/yedek` (needs free space for one day of recordings).

| Setting | Default | Description |
|---|---|---|
| `RECORDINGS_DIR` | `/var/spool/asterisk/monitorDONE` | Recordings folder |
| `RECORDINGS_EXCLUDE` | empty | e.g. `ORIG`: skips the WAV originals when recordings are converted to MP3 (smaller archive) |
| `RECORDINGS_FORMAT` | `zip` | `zip` (opens on Windows) or `tar` |
| `MIN_FREE_MB` | `2048` | Free space that must remain after the archive is built |

**Missed days:** put the date in the task's **Argümanlar** (arguments) field (`2026-11-17`, several: `2026-11-15 2026-11-17`),
run it once, then **clear the field and save** (otherwise the same days are taken every night).
A day without recordings (e.g. Sunday) is not an error; it shows up as a warning in the log.

Alternative: to mirror recordings as individual files, use a *Script yok, sadece dosya indir* (download only) task instead
(pattern `/var/spool/asterisk/monitorDONE/MP3`, *last N hours* 168, *skip already downloaded* ✓, dated folder ✗).
Don't use both; the recordings would be stored twice.

</details>

<details>
<summary><b>Task — monthly recordings archive (<code>aylik_ses_kayitlari.sh</code>)</b></summary>
<br>

Archives all recordings of the previous month in the MP3 folder as `2026-10.zip` (recordings whose name starts with
`YYYYMMDD-HHMMSS` go to the month in their name, others by modification date).

*Script'i burada yaz*, **Her ay → 1st of the month, 04:00**, download `$OUTPUT_DIR` ✓, dated folder ✗,
destination `/volume1/RemoteRunner/VICIdial/SesKayitlari_Aylik`, temp folder on the server `/yedek` (needs space for one month).
Older months: set `AY="2026-06"` (or `AY="2026-06 2026-07"`) in the script, or put `2026-06` in the arguments field; clear it after the run.

</details>

> **Note:** if the old `gunluk_yedekleme.pl` also runs from cron, remove its cron line on the server so backups aren't taken twice:
> `crontab -l | grep -v gunluk_yedekleme.pl | crontab -`

## Notifications

Telegram / e-mail notification of a successful run (example; messages are in Turkish):

```text
[Remote Runner] ✅ Başarılı: VICIdial-01 · Veritabanı ve ayarlar (VICIdial-01)

Görev: VICIdial-01 · Veritabanı ve ayarlar
Sunucu: VICIdial-01 (root@10.10.0.21)
Durum: Başarılı (çıkış kodu 0)
Başlangıç: 2026-11-26 03:00:00
Süre: 14 dk 14 sn
Dosyalar: 5 dosya, 1.3 GB → /volume1/RemoteRunner/VICIdial/Gunluk/2026-11-26_03-00-00
  • vicidial01_db_asterisk_2026-11-26_0300.sql.gz (1.1 GB)
  • vicidial01_ayarlar_2026-11-26_0300.tar.gz (37.8 MB)
  • vicidial01_web_2026-11-26_0300.tar.gz (211.8 MB)
  • vicidial01_sistem_2026-11-26_0300.txt (25.1 KB)
  • SHA256SUMS_2026-11-26_0300.txt (412 B)

NAS: AS1104T
```

| Event | When it is sent |
|---|---|
| ❌ Failed / timed out | If *notify on failure* is on; with the error and the last 15 log lines |
| ✅ Succeeded | If *notify on success too* is on; with the file list |
| ⚠️ Server unreachable | After 2 failed reachability checks in a row; another message when it recovers |
| Test | **Test e-postası** / **Test mesajı** buttons in Settings |

## Security

- **HTTPS**: uses ADM's certificate (`/usr/builtin/etc/certificate/`); generates its own if none is found.
- **Separate admin password** (bcrypt). 5 wrong attempts from one IP within 15 minutes lock the login for 10 minutes.
- Session cookie is `HttpOnly` + `SameSite=Strict`; CSRF and Origin checks on every state-changing request; strict Content-Security-Policy.
- Passwords, keys and tokens are **never sent back** to the browser (the form shows "Kayıtlı (değiştirmek için yazın)" — saved, type to change).
- `config.json` is readable by root only (`0600`), the data folder is `0700`.
- **SSH host key verification**: saved on first connection, the connection is refused if it changes. Hostings' SFTP keys are saved the same way; FTPS / site certificates that aren't publicly valid are pinned after you approve them.
- The PHP helper has a random name, requires a secret token, is deleted when done and disables itself after 12 hours if it couldn't be deleted.

> [!WARNING]
> **Don't expose port 9480 to the internet.** The app connects to your servers with root access; reach it only from the local network or over a VPN.

## Files on the NAS

| Path | Contents |
|---|---|
| `/usr/local/AppCentral/remoterunner/var/config.json` | Settings, servers, hostings, tasks (`0600`, root only) |
| `/usr/local/AppCentral/remoterunner/var/ssh/` | The app's SSH key (ed25519) |
| `/usr/local/AppCentral/remoterunner/var/history.json` | Run history |
| `/usr/local/AppCentral/remoterunner/var/logs/` | Log of every run |
| `/usr/local/AppCentral/remoterunner/var/app.log` | Application log (troubleshooting) |
| `/volume1/RemoteRunner/` | Default download folder (shared folder) |

## Troubleshooting

| Symptom | Fix |
|---|---|
| The icon doesn't open | Make sure the app is **On** in App Central and port 9480 is allowed in the ADM firewall |
| "Sunucunun SSH anahtarı değişmiş" (host key changed) | If the server was reinstalled: **Sunucular → Düzenle → test → Kayıtlı sunucu anahtarını sıfırla** |
| "SFTP kullanılamıyor" (SFTP unavailable) | The server's `sshd_config` needs a `Subsystem sftp ...` line |
| "Kimlik doğrulama başarısız" (authentication failed) | With the app key, add it again with **Anahtarı sunucuya yükle** |
| "Zaman aşımı: sunucuya ulaşılamıyor" (timeout) | Check the address, port and the server's firewall; enable *retry on connection error* in the task |
| Database "Access denied" (VICIdial) | Set `DB_USER="auto"` in `nas_yedek.sh` |
| Remote MySQL can't connect | Allow the NAS's public IP in the hosting panel (*Remote MySQL*) or use the PHP helper |
| FTP certificate warning | Normal on shared hosting; check the certificate in the test and press **Bu sertifikaya güven** |
| No Telegram message | Make sure you pressed **Start** in the bot chat and pick the chat again with **Chat ID'yi bul**; see the **Son gönderim** line |
| Low space warning on the NAS | Review *free space to keep* and the tasks' *keep at most N folders* setting |

Detailed error log: `/usr/local/AppCentral/remoterunner/var/app.log`

## Development

A single static Go binary (no CGO) with the web UI embedded; no runtime dependencies.

```bash
go test -race ./...                                     # unit tests
./build.sh                                              # dist/*.apk (arm64 + x86-64)
./build.sh arm64                                        # ARM64 only
go run . -http -listen 127.0.0.1:9480 -data ./devdata -roots ./devvol/volume1 -ui-dir ./ui
```

| Flag | Default | Description |
|---|---|---|
| `-data` | `/usr/local/AppCentral/remoterunner/var` | Data folder (settings, logs, keys) |
| `-listen` | `:9480` | Listen address |
| `-http` | off | Plain HTTP without TLS (testing only) |
| `-roots` | `/volume1, /volume2 …` | Allowed destination roots (comma separated) |
| `-cert`, `-key`, `-pem` | ADM certificate | TLS certificate |
| `-ui-dir` | — | Serve the UI from a folder (development) |
| `-version` | — | Print the version |

Integration tests (Docker):
- `test/sshserver/` (BusyBox) and `test/vicidial-sim/` (MariaDB + GNU find):
  `RR_IT_ADDR=127.0.0.1:2222 RR_IT_PASS=... go test -race -run Integration`
- `test/hosting-sim/` (vsftpd + TLS, SFTP, PHP, MariaDB; run command in the Dockerfile):
  `RR_HOSTSIM=1 go test -race -run HostingSim` — backs up with all three database methods, restores the dump and compares.

<details>
<summary><b>Project layout</b></summary>
<br>

```text
.
├── main.go               entry point, flags, HTTPS server
├── config.go             settings, servers, tasks (config.json) and validation
├── runner.go             task engine: SSH, script, SFTP download, cleanup
├── schedule.go           scheduling (day, week, month, interval, cron)
├── sshclient.go          SSH connection, app key, host key verification
├── health.go             server reachability checks
├── notify.go             e-mail (SMTP) and Telegram notifications
├── history.go            run history and logs
├── hosting*.go, host*.go hosting backup: FTP/SFTP, fast mode, zip, databases
├── hosting_helper.php    temporary PHP helper
├── web.go, tlscert.go    REST API, sessions, security headers, certificate
├── ui/                   web interface (embedded in the binary)
├── package/CONTROL/      App Central package metadata and scripts
├── tools/mkapk/          ASUSTOR APKG 2.0 packager
├── tools/icon/           icon generator
├── examples/             VICIdial / Asterisk backup scripts
├── test/                 Docker test environments
├── docs/screenshots/     README images
└── build.sh              build arm64 + x86-64 .apk
```

</details>

## Changelog

Latest release **1.0.7** — much faster hosting backups (fast mode, reuse from the previous backup, 6 parallel FTP connections).
All changes (Turkish): [`package/CONTROL/changelog.txt`](package/CONTROL/changelog.txt) · [Releases](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases)

## License

[MIT](LICENSE) © 2026 kralldepo — free to use, modify and distribute; keep the copyright and license notice.
The software is provided "as is", without warranty of any kind; test your backups by restoring them regularly.
