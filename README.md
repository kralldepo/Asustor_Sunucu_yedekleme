<div align="center">

<img src="ui/icon.png" width="104" alt="Remote Runner simgesi">

# Remote Runner

**ASUSTOR NAS için sunucu ve web hosting yedekleme uygulaması**

Sunucularınıza SSH ile bağlanır, scriptlerinizi belirlediğiniz saatlerde çalıştırır ve oluşan yedekleri NAS'a indirir.<br>
Web hostinglerinizi (cPanel, Plesk, DirectAdmin…) dosyalar + veritabanı olarak yedekler. Hepsi ADM masaüstünden, tek ikonla.

[![Sürüm](https://img.shields.io/github/v/release/kralldepo/Asustor_Sunucu_yedekleme?label=s%C3%BCr%C3%BCm&color=2f6fed)](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases/latest)
[![ASUSTOR ADM](https://img.shields.io/badge/ASUSTOR%20ADM-4.0%2B-0a4fd6)](#kurulum)
[![Mimari](https://img.shields.io/badge/mimari-ARM64%20%7C%20x86--64-5b6472)](#kurulum)
[![Go](https://img.shields.io/github/go-mod/go-version/kralldepo/Asustor_Sunucu_yedekleme?logo=go&logoColor=white)](go.mod)
[![İndirme](https://img.shields.io/github/downloads/kralldepo/Asustor_Sunucu_yedekleme/total?label=indirme&color=1f883d)](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases)
[![Lisans: MIT](https://img.shields.io/badge/lisans-MIT-8a63d2)](LICENSE)

**Türkçe** · [English](README.en.md)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/panel-dark.png">
  <img src="docs/screenshots/panel.png" alt="Remote Runner paneli: genel durum, başarı oranı, indirilen veri, görevlerin son 14 günü" width="920">
</picture>

<sub>Ekran görüntülerindeki sunucu, site ve veriler örnektir.</sub>

</div>

---

## İçindekiler

- [Ne işe yarar?](#ne-işe-yarar)
- [Özellikler](#özellikler)
- [Ekran görüntüleri](#ekran-görüntüleri)
- [Nasıl çalışır?](#nasıl-çalışır)
- [Kurulum](#kurulum)
- [İlk kullanım](#ilk-kullanım)
- [Ayarlar (ayrıntılı)](#ayarlar-ayrıntılı)
  - [Genel ayarlar](#genel-ayarlar) · [E-posta](#e-posta-bildirimi) · [Telegram](#telegram-bildirimi) · [Sunucu](#sunucu-ayarları) · [Görev](#görev-ayarları) · [Zamanlama](#zamanlama) · [Hosting](#hosting-ayarları) · [Hosting yedeği görevi](#hosting-yedeği-görevi)
- [Hosting yedeği nasıl çalışır?](#hosting-yedeği-nasıl-çalışır)
- [VICIdial / Asterisk yedeği (hazır scriptler)](#vicidial--asterisk-yedeği-hazır-scriptler)
- [Bildirimler](#bildirimler)
- [Güvenlik](#güvenlik)
- [Dosyalar (NAS üzerinde)](#dosyalar-nas-üzerinde)
- [Sorun giderme](#sorun-giderme)
- [Geliştirme](#geliştirme)
- [Sürüm geçmişi](#sürüm-geçmişi)
- [Lisans](#lisans)

---

## Ne işe yarar?

| Senaryo | Remote Runner ne yapar? |
|---|---|
| Linux sunucunuzda her gece yedek alan bir script var | Script'i zamanında çalıştırır, oluşan dosyaları NAS'a indirir, sunucuda iz bırakmaz |
| Çağrı merkezi (VICIdial / Asterisk) | Veritabanı, ayarlar, web dosyaları ve **ses kayıtları** için hazır scriptler ([`examples/`](examples)) |
| Web sitesi (WordPress, WooCommerce…) | FTP / FTP+TLS / SFTP ile dosyaları, PHP yardımcısı / uzak MySQL / SSH ile veritabanını yedekler; zip NAS'ta oluşur, hostingde yer kaplamaz |
| Rapor / dosya toplama | Script olmadan, sadece desenle (`/opt/rapor/*.pdf`) dosya indirir |
| Takip | Canlı log, ilerleme/hız, 14 günlük sonuç şeridi, sunucu erişim kontrolü, **Telegram** ve **e-posta** bildirimi |

## Özellikler

<table>
<tr>
<td width="50%" valign="top">

**Zamanlama**
- Her gün · haftanın günleri · her ay · saat aralığı · dakika aralığı · **cron**
- Bir göreve birden fazla zaman; sonraki 5 çalışma önizlemesi
- Aynı anda en fazla N görev (varsayılan 2), fazlası sırada bekler

**Script**
- Sunucudaki komut (`/root/yedek.sh`, `perl …/gunluk_yedekleme.pl`)
- veya uygulamada saklanan script (bash, sh, perl, python3, `#!`)
- Zaman aşımı, argümanlar, çalışma dizini, bağlantı hatasında tekrar deneme

**İndirme (SFTP)**
- `$OUTPUT_DIR` klasörü, dosya desenleri, `NAS_FETCH:` satırları
- Filtre: bu çalıştırmada oluşanlar / son N saat / hepsi
- Önceden indirilenleri atla · indirdikten sonra sunucudan sil
- Büyük klasörler sunucuda GNU `find` ile taranır

</td>
<td width="50%" valign="top">

**Hosting yedeği**
- FTP, FTP+TLS, FTPS, SFTP · cPanel, Plesk, DirectAdmin…
- **Hızlı mod**: geçici PHP yardımcısı klasörleri hostingde tarar, dosyaları toplu gönderir
- Değişmeyen dosyalar önceki zip'ten kopyalanır (her arşiv yine tam yedek)
- Veritabanı: PHP yardımcısı / uzak MySQL / SSH (mysqldump)
- *WordPress'ten bul*: `wp-config.php`'den veritabanı bilgileri

**Hedef ve izleme**
- Tarihli alt klasör + "son N klasörü sakla", NAS boş alan kontrolü
- Panel: başarı oranı, indirilen veri grafiği, sunucu durumu
- Geçmiş, canlı log, logu indir

**Bildirim ve güvenlik**
- E-posta (SMTP) ve Telegram: hata / başarı / sunucuya ulaşılamıyor
- HTTPS (ADM sertifikası), ayrı yönetici parolası
- SSH sunucu anahtarı doğrulama: anahtar değişirse bağlantı reddedilir

</td>
</tr>
</table>

## Ekran görüntüleri

<table>
<tr>
<td width="50%" align="center"><b>Görevler</b><br><img src="docs/screenshots/gorevler.png" alt="Görevler listesi"></td>
<td width="50%" align="center"><b>Sunucular ve erişim durumu</b><br><img src="docs/screenshots/sunucular.png" alt="Sunucular sayfası"></td>
</tr>
<tr>
<td align="center"><b>Hostingler</b><br><img src="docs/screenshots/hostingler.png" alt="Hostingler sayfası"></td>
<td align="center"><b>Çalıştırma geçmişi</b><br><img src="docs/screenshots/gecmis.png" alt="Çalıştırma geçmişi"></td>
</tr>
<tr>
<td align="center"><b>Görev düzenleme — script ve zamanlama</b><br><img src="docs/screenshots/gorev-1.png" alt="Görev düzenleme 1"></td>
<td align="center"><b>Görev düzenleme — indirme, hedef, bildirim</b><br><img src="docs/screenshots/gorev-2.png" alt="Görev düzenleme 2"></td>
</tr>
<tr>
<td align="center"><b>Çalıştırma ayrıntısı ve log</b><br><img src="docs/screenshots/calistirma-log.png" alt="Çalıştırma ayrıntısı ve log"></td>
<td align="center"><b>Hosting düzenleme</b><br><img src="docs/screenshots/hosting-duzenle.png" alt="Hosting düzenleme"></td>
</tr>
</table>

<details>
<summary><b>Ayarlar sayfası ve telefon görünümü</b></summary>
<br>

<p align="center"><img src="docs/screenshots/ayarlar.png" alt="Ayarlar sayfası" width="820"></p>

<p align="center">
  <img src="docs/screenshots/mobil-panel.png" alt="Telefonda panel" width="300">
  &nbsp;&nbsp;
  <img src="docs/screenshots/mobil-gorevler-dark.png" alt="Telefonda görevler, koyu tema" width="300">
</p>

</details>

## Nasıl çalışır?

```mermaid
flowchart LR
    U["Tarayıcı / ADM masaüstü"] -->|"HTTPS :9480"| RR
    subgraph NAS["ASUSTOR NAS"]
        RR["Remote Runner"]
        V[("/volume1/RemoteRunner")]
    end
    RR -->|"SSH: script çalıştır"| S["Linux sunucular<br/>VICIdial, Asterisk, uygulama"]
    S -->|"SFTP: dosyaları indir"| RR
    RR <-->|"FTP / FTP+TLS / SFTP"| H["Web hosting<br/>cPanel, Plesk, DirectAdmin"]
    RR <-->|"PHP yardımcısı / MySQL / SSH"| DB[("MySQL / MariaDB")]
    RR --> V
    RR -.->|"bildirim"| N["Telegram / E-posta"]
```

Bir script görevinin akışı:

```mermaid
sequenceDiagram
    autonumber
    participant Z as Zamanlayıcı
    participant RR as Remote Runner (NAS)
    participant S as Sunucu
    participant N as Telegram / E-posta
    Z->>RR: Görev zamanı (ör. her gün 03:00)
    RR->>S: SSH bağlantısı, sunucu anahtarı doğrulanır
    RR->>S: Script sunucudaki geçici klasöre yüklenir ve çalışır
    S-->>RR: Çıktı satır satır canlı loga akar
    RR->>S: $OUTPUT_DIR ve desenlerdeki dosyalar SFTP ile indirilir
    RR->>RR: /volume1/... (tarihli) klasöre yazılır, eski klasörler temizlenir
    RR->>S: Geçici dosyalar silinir, sunucuda iz kalmaz
    RR-)N: Sonuç bildirimi (başarısızsa son log satırlarıyla)
```

## Kurulum

### 1. Paketi indirin

| NAS işlemcisi | Paket | Örnek modeller |
|---|---|---|
| **ARM64** (Realtek, Marvell) | [`remoterunner_1.0.7_arm64.apk`](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases/download/v1.0.7/remoterunner_1.0.7_arm64.apk) | AS1104T ve diğer AS11xx, AS33xx, AS40xx |
| **x86-64** (Intel, AMD) | [`remoterunner_1.0.7_x86-64.apk`](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases/download/v1.0.7/remoterunner_1.0.7_x86-64.apk) | Nimbustor, Lockerstor, Flashstor… |

Emin değilseniz ADM'deki **Sistem Bilgisi** uygulamasında işlemci adına bakın. Tüm sürümler: [Releases](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases).
Gereksinim: ADM 4.0 veya üstü (AS1104T, ADM 5.x üzerinde kullanılıyor).

### 2. App Central'a yükleyin

1. ADM → **App Central** → **Yönetim** → **Manuel Kurulum**.
2. İndirdiğiniz `.apk` dosyasını seçip yükleyin. *Doğrulanmamış uygulama* uyarısını onaylayın.
3. Kurulum `RemoteRunner` adlı paylaşım klasörünü oluşturur ve uygulamayı başlatır.
4. ADM masaüstündeki **Remote Runner** ikonuna tıklayın ya da `https://<NAS-IP>:9480` adresini açın.
   Tarayıcı sertifika uyarısı verirse (ADM'nin varsayılan sertifikası) devam edin.
5. İlk açılışta uygulama için bir **yönetici parolası** belirleyin (ADM parolasından bağımsız, en az 8 karakter).

> **Güncelleme:** yeni `.apk` dosyasını aynı yoldan yükleyin; ayarlar, anahtarlar ve geçmiş korunur.<br>
> **Kaldırma:** App Central'dan kaldırın; `RemoteRunner` klasöründeki indirilmiş dosyalar silinmez.

## İlk kullanım

1. **Sunucular → Yeni sunucu**: adres, port, kullanıcı (ör. `root`).
   Kimlik doğrulama olarak **Uygulama anahtarı**'nı seçin, sunucu parolasını bir kez girip **Anahtarı sunucuya yükle**'ye basın
   (parola saklanmaz). **Bağlantıyı test et** SFTP'nin çalıştığını da kontrol eder.
2. **Görevler → Yeni görev**: ne çalışacağını, ne zaman çalışacağını ve neyin nereye indirileceğini seçin
   (VICIdial için [hazır scriptler](#vicidial--asterisk-yedeği-hazır-scriptler) var). Web siteleri için **Hostingler → Yeni hosting**.
3. **Ayarlar**: e-posta ve/veya Telegram bildirimini ayarlayıp test mesajı gönderin.
4. Görevi **▶** ile hemen çalıştırın; çalışan göreve tıklayınca canlı log ve ilerleme açılır.

## Ayarlar (ayrıntılı)

Arayüz Türkçedir; aşağıdaki adlar ekrandakiyle aynıdır.

### Genel ayarlar

**Ayarlar → Genel**

| Ayar | Varsayılan | Değerler | Açıklama |
|---|---|---|---|
| Saat dilimi | NAS'ın saat dilimi | IANA adı, ör. `Europe/Istanbul` | Tüm zamanlamalar bu saat dilimine göre çalışır |
| Aynı anda en fazla çalışan görev | `2` | 1 – 8 | Fazlası sırada bekler |
| NAS'ta boş bırakılacak alan (GB) | `2` | 0 – 100000 | İndirme boş alanı bu sınırın altına düşürecekse yapılmaz |
| Geçmiş saklama süresi (gün) | `90` | 1 – 3650 | Daha eski çalıştırma kayıtları ve logları silinir |
| Sunucu erişim kontrolü (dakika) | `15` | 0 – 1440 (`0` = kapalı) | Her sunucu bu aralıkla SSH ile yoklanır: gecikme, yük, disk doluluğu |
| Sunucuya ulaşılamadığında ve tekrar ulaşıldığında bildir | açık | — | Art arda 2 başarısız kontrolde uyarı, düzelince "tekrar erişilebilir" mesajı |

### E-posta bildirimi

| Ayar | Varsayılan | Açıklama |
|---|---|---|
| E-posta bildirimlerini etkinleştir | kapalı | |
| SMTP sunucusu | — | ör. `smtp.gmail.com`, `smtp.office365.com` |
| Port / Güvenlik | `587` / STARTTLS | **STARTTLS (587)**, **SSL/TLS (465)** veya **Yok (25)** |
| Kullanıcı adı, Parola | — | Gmail / Microsoft 365 için *uygulama parolası* gerekebilir. Parola kaydedildikten sonra ekrana geri gelmez |
| Gönderen adresi | kullanıcı adı | |
| Alıcılar | — | Birden fazla adres: virgül, noktalı virgül veya boşlukla ayırın |

**Test e-postası** düğmesi ayarları kaydetmeden dener. Her bildirimin sonucu **Son gönderim** satırında görünür.

### Telegram bildirimi

1. Telegram'da **@BotFather** → `/newbot` ile bot oluşturun, verdiği token'ı **Bot token** alanına yapıştırın.
2. Botunuzun sohbetini açıp **Başlat**'a basın (grup için botu gruba ekleyip grupta bir mesaj yazın).
3. **Chat ID'yi bul** → listeden kendinizi veya grubu seçin → **Test mesajı** → **Ayarları kaydet**.

| Chat ID örneği | Anlamı |
|---|---|
| `123456789` | Kişi (botla özel sohbet) |
| `-1001234567890` | Grup / süper grup |
| `@kanal_adi` | Herkese açık kanal (bot kanalda yönetici olmalı) |

- Chat ID, token'ın başındaki sayı (botun kendi ID'si) olamaz; uygulama bunu kaydetmez.
- Geçici internet / Telegram hatalarında bildirim 3 kez daha denenir (10 sn, 1 dk, 5 dk sonra).
- Grup süper gruba dönüşürse yeni chat ID'ye gönderilir ve ayarlara kaydedilir.
- Her bildirimin sonucu görevin loguna (*Telegram bildirimi gönderildi / gönderilemedi*) ve **Son gönderim** satırına yazılır.

### Sunucu ayarları

**Sunucular → Yeni sunucu / Düzenle**

| Alan | Açıklama |
|---|---|
| Ad | Benzersiz bir ad (ör. `VICIdial-01`) |
| Adres, Port | IP veya alan adı; port varsayılan `22` |
| Kullanıcı | ör. `root` veya yedek için açılmış bir kullanıcı |
| Kimlik doğrulama | **Uygulama anahtarı** (önerilen; NAS'ta üretilen ed25519 anahtarı) · **Parola** · **Özel anahtar** (+ isteğe bağlı parola cümlesi) |
| Notlar | Serbest metin |

- **Anahtarı sunucuya yükle**: uygulamanın açık anahtarını sunucunun `~/.ssh/authorized_keys` dosyasına ekler. Parola bir kez kullanılır, saklanmaz. Elle eklemek için **Sunucular** sayfasının altındaki **Anahtar** / **Komut** düğmeleriyle kopyalayın.
- **Bağlantıyı test et**: SSH girişini ve SFTP'yi dener.
- İlk bağlantıda sunucunun SSH anahtarı kaydedilir; sonradan değişirse bağlantı reddedilir. Sunucu yeniden kurulduysa **Kayıtlı sunucu anahtarını sıfırla**.

### Görev ayarları

**Görevler → Yeni görev / Düzenle** — form bölümleri ekrandaki sırayla:

<details open>
<summary><b>Genel ve "Sunucuda ne çalışacak?"</b></summary>
<br>

| Alan | Varsayılan | Açıklama |
|---|---|---|
| Görev adı | — | En fazla 80 karakter, benzersiz |
| Sunucu | — | Görevin çalışacağı sunucu |
| Görev etkin | açık | Kapalıyken zamanlama çalışmaz, elle çalıştırılabilir |
| **Sunucudaki komut / script** | | Sunucuda var olan komut: `/root/yedek.sh`, `perl /usr/share/astguiclient/gunluk_yedekleme.pl` |
| **Script'i burada yaz** | | Script NAS'ta saklanır (en fazla 1 MB), her çalıştırmada sunucuya geçici yüklenir ve silinir. **Dosyadan yükle** ile içe aktarılır |
| Yorumlayıcı | `bash` | `bash`, `sh`, `perl`, `python3` veya *Doğrudan (#! satırına göre)* |
| Argümanlar | boş | Script'e verilen argümanlar (ör. kaçan günler için tarih) |
| **Script yok, sadece dosya indir** | | Sadece desenlerdeki dosyaları indirir |
| Çalışma dizini | kullanıcının ev dizini | |
| Zaman aşımı (dakika) | `0` = sınırsız | En fazla 10080 (7 gün). Süre dolarsa script durdurulur |

Script'e verilen değişkenler:

| Değişken | Açıklama |
|---|---|
| `$OUTPUT_DIR` | Bu klasöre yazılan **her dosya** NAS'a indirilir, sonra sunucudan silinir |
| `$RR_TMP_DIR` | Çalıştırmaya özel geçici klasör (`$OUTPUT_DIR` bunun içindedir) |
| `$RR_JOB_NAME`, `$RR_RUN_ID` | Görev adı ve çalıştırma kimliği |
| `NAS_FETCH:/tam/yol/dosya.zip` | Çıktıya bu satırı yazdırılan dosya da indirilir |

Çıkış kodu `0` değilse görev **başarısız** sayılır ve bildirim gönderilir.

</details>

<details open>
<summary><b>NAS'a indirilecek dosyalar ve hedef klasör</b></summary>
<br>

| Alan | Varsayılan | Açıklama |
|---|---|---|
| Script'in `$OUTPUT_DIR` klasörüne yazdığı dosyaları indir | açık | |
| Çıktıdaki `NAS_FETCH:` satırlarında yazan dosyaları indir | kapalı | |
| Sunucudaki dosya yolları / desenleri | boş | Her satıra bir tane. `*` ve `?` joker karakterleri; klasör yazılırsa içindeki tüm dosyalar (alt klasörlerle). Büyük klasörlerde joker yerine klasör yolu yazın: sunucuda yalnızca yeni dosyalar taranır |
| Desenle eşleşen hangi dosyalar indirilsin? | Eşleşen tüm dosyalar | **Sadece bu çalıştırmada oluşan / değişen** · **Son N saat içinde değişen** (1 – 8760) · **Eşleşen tüm dosyalar** |
| Daha önce indirilmiş dosyaları tekrar indirme | kapalı | Aynı yol, boyut ve tarih; NAS'ta aynısı duran dosya da atlanır |
| Script hata verse de dosyaları indir | kapalı | Kısmi yedekleri de almak için |
| İndirme başarılı olunca dosyaları sunucudan sil | kapalı | Sadece desen / `NAS_FETCH` ile alınanlar (`$OUTPUT_DIR` her zaman silinir) |
| Klasör (NAS'taki hedef) | `/volume1/RemoteRunner` | Bir paylaşım klasörünün içinde olmalı. **Seç** ile klasör seçici; yoksa **Oluştur ve seç** |
| Her çalıştırma için tarihli alt klasör oluştur | kapalı | Biçim: `2026-11-18_03-00-00` |
| En fazla N tarihli klasör sakla | `0` = hepsi | 0 – 10000. Daha eskiler başarılı çalıştırmadan sonra silinir |

</details>

<details open>
<summary><b>Bildirim ve gelişmiş</b></summary>
<br>

| Alan | Varsayılan | Açıklama |
|---|---|---|
| Başarısız olursa bildirim gönder | açık | Son 15 log satırıyla birlikte |
| Başarılı olunca da bildirim gönder | kapalı | İndirilen dosyaların listesiyle |
| Bağlantı hatasında tekrar dene | — | *Deneme* (yok), 1, 2, 3 veya 5 kez; denemeler arasında 30 sn, 60 sn, 90 sn… beklenir |
| Sunucudaki geçici klasör konumu | `$TMPDIR` veya `/tmp` | `$OUTPUT_DIR` büyük dosya alacaksa yeterli alanı olan bir disk seçin (ör. `/yedek`) |

Bağlantı koptuğu için sunucuda kalmış 8 günden eski geçici klasörler sonraki çalıştırmada temizlenir.
Bir görev hâlâ çalışırken zamanı tekrar gelirse yeni çalıştırma atlanır.

</details>

### Zamanlama

Her göreve **Zaman ekle** ile birden fazla zaman eklenebilir; formun altında sonraki 5 çalışma (saat dilimiyle) görünür.

| Tür | Ayar | Örnek |
|---|---|---|
| Her gün | saat | her gün 03:00 |
| Haftanın günleri | günler + saat | Pzt–Cum 18:30 |
| Her ay | ayın günü (1 – 31) + saat | her ayın 1'i 04:00 |
| Saat aralığıyla | her N saatte, dakika | her 4 saatte bir, :15'te |
| Dakika aralığıyla | her N dakikada | her 30 dakikada bir |
| Gelişmiş (cron) | 5 alanlı cron ifadesi veya `@daily` gibi kısaltma | `0 2 * * 1-5` |

### Hosting ayarları

**Hostingler → Yeni hosting / Düzenle**

| Bölüm | Alan | Açıklama |
|---|---|---|
| Bağlantı | Bağlantı türü | **FTP + TLS (önerilen)** · **SFTP** · **FTPS (port 990)** · **FTP (şifresiz)** |
| | Sunucu adresi, Port, Kullanıcı adı, Parola | Hosting panelindeki FTP / SSH bilgileri |
| | Yedek kök klasörü | Boş = giriş yapılan klasör (önerilen) |
| Site ve hızlı yedek | Site adresi (önerilen) | ör. `https://www.alanadiniz.com` — PHP yardımcısı bu adresle çağrılır |
| | Web kök klasörü | Sitenin FTP'deki klasörü, ör. `public_html` |
| | Hızlı mod | Dosyaları da PHP yardımcısıyla al (çok daha hızlı; site adresi gerekir) |
| Veritabanı | Yedekleme yöntemi | **PHP yardımcısı (önerilen)** · **Uzak MySQL** · **SSH (mysqldump)** · **Veritabanı yok** |
| | Sunucu / port | PHP ve SSH'de hostingin gördüğü adres (çoğunlukla `localhost`), uzak MySQL'de NAS'ın bağlanacağı adres |
| | Veritabanları | Ad, kullanıcı, parola. **WordPress'ten bul** bunları `wp-config.php`'den doldurur |

**Bağlantıyı test et** FTP'yi, web kökünü ve her veritabanını dener. Paylaşımlı hostinglerde FTP sertifikası çoğunlukla
sunucunun kendi adına olur; test sertifikayı gösterir, **Bu sertifikaya güven** ile sabitlenir (değişirse uyarır).

### Hosting yedeği görevi

Hosting kaydedilince önerilen görev oluşturulur: her gün 02:30, tarihli klasör, son 14 yedek.

| Alan | Varsayılan | Açıklama |
|---|---|---|
| Dosyalar | açık | FTP/SFTP ile okunur, zip NAS'ta oluşturulur |
| Klasörler | `/` (hepsi) | Yedek köküne göre, her satıra bir tane |
| Hariç tutulacaklar | `error_log`, `*.log`, `/tmp`, `/logs`, `/access-logs`, `/.trash`, `/.cagefs`, `/.cpanel`, `/.cl.selector`, `/.softaculous`, `wp-content/cache` | `error_log`, `*.log`: her yerde bu ad · `wp-content/cache`: bu klasör her yerde · `/tmp`: yalnızca kökteki |
| Değişmeyen dosyaları önceki yedekten kopyala | açık | Yalnızca yeni ve değişen dosyalar indirilir; arşiv yine tam olur |
| Veritabanları | hepsi | Hostingde tanımlı veritabanlarından seçim |
| Sıkıştırma | Hızlı (önerilen) | **Hızlı** · **Normal** (biraz daha küçük, daha yavaş) · **Sıkıştırmasız** (en hızlı). Resim, video, zip gibi dosyalar her zaman olduğu gibi saklanır; veritabanları her zaman sıkıştırılır |
| Zamanlama, hedef klasör, en fazla N yedek sakla, bildirim, tekrar deneme | | Script görevindeki gibi |

## Hosting yedeği nasıl çalışır?

Hostingde hiçbir arşiv veya geçici dosya birikmez; zip NAS'ta oluşur, kotanız dolmaz.

```mermaid
flowchart TD
    A["Hosting yedeği başlar"] --> F{"Site adresi var mı?"}
    F -->|"Evet: hızlı mod"| P["PHP yardımcısı<br/>hostingde tarar,<br/>toplu gönderir"]
    F -->|"Hayır"| T["FTP / SFTP<br/>6 paralel bağlantı"]
    P --> C{"Önceki yedekte<br/>aynısı var mı?"}
    T --> C
    C -->|"Evet"| R["Önceki zip'ten<br/>kopyala"]
    C -->|"Hayır"| D["İndir"]
    R --> Z[("ad_dosyalar_tarih.zip")]
    D --> Z
    A --> M["Veritabanları"]
    M --> Y["PHP yardımcısı<br/>Uzak MySQL<br/>SSH mysqldump"]
    Y --> K[("ad_db_veritabani_tarih.zip")]
```

- **Dosyalar** zip olarak NAS'ta oluşturulur (`<hosting>_dosyalar_<tarih>.zip`). Resim, video, zip gibi dosyalar sıkıştırılmadan saklanır. Okunamayan dosyalar atlanır ve uyarı olarak görünür; yarıda kalan arşiv `_EKSIK.zip` adıyla bırakılır.
  - **Hızlı mod** (site adresi girilmişse, varsayılan): FTP'de her klasör ve dosya ayrı bağlantı istediği için binlerce dosyalı sitelerde fark çok büyüktür. PHP'nin okuyamadığı ve 256 MB'tan büyük dosyalar FTP ile alınır.
  - **Önceki yedekten kopyalama** (varsayılan): boyutu ve değişiklik zamanı aynı olan dosyalar önceki zip'ten kopyalanır, yalnızca yeni / değişen dosyalar indirilir.
- **Veritabanı** her biri ayrı zip'e (`<hosting>_db_<ad>_<tarih>.zip`, içinde `<ad>.sql`) alınır:
  - **PHP yardımcısı** (önerilen, her PHP hostingde): web köküne rastgele adlı geçici bir PHP dosyası yüklenir, gizli anahtar olmadan çalışmaz, döküm HTTPS ile gzip olarak NAS'a akar, dosya hemen silinir (silinemezse 12 saat sonra kendini kapatır).
  - **Uzak MySQL**: NAS hostingin MySQL'ine doğrudan bağlanır (cPanel → *Uzak MySQL*'de NAS'ın internet IP adresine izin verin).
  - **SSH (mysqldump)**: hostingde SSH varsa; çıktı diske yazılmadan aktarılır.
- Dökümler `mysql` / phpMyAdmin ile geri yüklenebilir (tablolar, view, trigger, procedure dahil).

## VICIdial / Asterisk yedeği (hazır scriptler)

| Script | Ne yapar? | Önerilen zamanlama |
|---|---|---|
| [`examples/nas_yedek.sh`](examples/nas_yedek.sh) | Veritabanı (`.sql.gz`), ayarlar (`/etc`, astguiclient, AGI, cron), web dosyaları, sistem bilgisi, SHA256 listesi | Her gün 03:00 |
| [`examples/gunluk_ses_kayitlari.sh`](examples/gunluk_ses_kayitlari.sh) | Bir önceki günün ses kayıtları → `<sunucu>_ses_kayitlari_<gün>.zip` + `.sha256` | Her gün 01:30 |
| [`examples/aylik_ses_kayitlari.sh`](examples/aylik_ses_kayitlari.sh) | Bir önceki ayın MP3 kayıtları → `2026-10.zip` | Her ayın 1'i 04:00 |

Hepsi dosyalarını `$OUTPUT_DIR`'e yazar; uygulama NAS'a indirir, sunucuda iz bırakmaz.

<details>
<summary><b>Görev — Veritabanı ve dosyalar (<code>nas_yedek.sh</code>)</b></summary>
<br>

*Script'i burada yaz* → *Dosyadan yükle* → `nas_yedek.sh`, yorumlayıcı `bash`, zaman aşımı 120 dk, her gün 03:00,
`$OUTPUT_DIR` indir ✓, *Script hata verse de indir* ✓, hedef `/volume1/RemoteRunner/VICIdial/Gunluk`,
tarihli klasör ✓ (son 30), sunucudaki geçici klasör `/yedek`.

Script başındaki ayarlar:

| Ayar | Varsayılan | Açıklama |
|---|---|---|
| `DATABASES` | `asterisk` | Yedeklenecek veritabanları (boşlukla ayırın) |
| `DB_USER` | `root` | `auto` = `/etc/astguiclient.conf` içindeki `VARDB_*` bilgileri ("Access denied" alırsanız) |
| `DB_PASS`, `DB_HOST` | boş | Boş = soket kimlik doğrulaması / `/root/.my.cnf`, yerel sunucu |
| `CONFIG_PATHS` | `/etc /usr/share/astguiclient /var/lib/asterisk/agi-bin /var/spool/cron` | Ayar arşivine girecek klasörler |
| `WEB_PATHS`, `WEB_EXCLUDE` | `/srv/www/htdocs /srv/www/vhosts`, `RECORDINGS` | Web arşivi ve hariç tutulan klasör adları |
| `SOUNDS_PATHS` | boş | Özel sesler, ör. `/var/lib/asterisk/sounds` |
| `MIN_FREE_MB` | `2048` | Çıktı klasöründe gereken en az boş alan |

Çıkış kodu: `0` tamam, `1` en az bir bölüm başarısız, `2` başlatılamadı.

</details>

<details>
<summary><b>Görev — Günlük ses kayıtları (<code>gunluk_ses_kayitlari.sh</code>)</b></summary>
<br>

Bir önceki günün (00:00–24:00) kayıtlarını `<sunucu>_ses_kayitlari_<gün>.zip` adıyla arşivler, yanına `<arşiv>.sha256` yazar
(NAS'ta `sha256sum -c` ile doğrulanır).

*Dosyadan yükle* → `gunluk_ses_kayitlari.sh`, yorumlayıcı `bash`, zaman aşımı 120 dk, her gün 01:30
(yedek görevinden önce; ikisi aynı anda diski yormasın), `$OUTPUT_DIR` indir ✓, *Script hata verse de indir* ✓,
hedef `/volume1/RemoteRunner/VICIdial/SesKayitlari`, sunucudaki geçici klasör `/yedek` (bir günlük kayıt kadar boş yer gerekir).

| Ayar | Varsayılan | Açıklama |
|---|---|---|
| `RECORDINGS_DIR` | `/var/spool/asterisk/monitorDONE` | Kayıt klasörü |
| `RECORDINGS_EXCLUDE` | boş | ör. `ORIG`: kayıtlar MP3'e çevriliyorsa WAV asıllarını almaz (arşiv küçülür) |
| `RECORDINGS_FORMAT` | `zip` | `zip` (Windows'ta açılır) veya `tar` |
| `MIN_FREE_MB` | `2048` | Arşivden sonra kalması gereken boş alan |

**Kaçan günler:** görevin **Argümanlar** alanına tarihi yazın (`2026-11-17`, birden fazla: `2026-11-15 2026-11-17`),
bir kez çalıştırın, sonra alanı **temizleyip kaydedin** (yoksa her gece aynı günler alınır).
Kaydı olmayan gün (ör. pazar) hata sayılmaz, logda uyarı olarak görünür.

Alternatif: kayıtları tek tek dosya olarak aynalamak isterseniz bu görev yerine bir *Script yok, sadece dosya indir*
görevi kurun (desen `/var/spool/asterisk/monitorDONE/MP3`, *Son N saat* 168, *Daha önce indirilenleri atla* ✓, tarihli klasör ✗).
İkisini birlikte kullanmayın; kayıtlar iki kez saklanır.

</details>

<details>
<summary><b>Görev — Aylık ses kaydı arşivi (<code>aylik_ses_kayitlari.sh</code>)</b></summary>
<br>

MP3 klasöründeki bir önceki ayın tüm kayıtlarını `2026-10.zip` adıyla arşivler (adı `YYYYAAGG-SSDDss` ile başlayan kayıtlar
adındaki aya, diğerleri değişiklik tarihine göre aya düşer).

*Script'i burada yaz*, **Her ay → ayın 1'i, 04:00**, `$OUTPUT_DIR` indir ✓, tarihli klasör ✗,
hedef `/volume1/RemoteRunner/VICIdial/SesKayitlari_Aylik`, sunucudaki geçici klasör `/yedek` (ay boyutu kadar yer gerekir).
Eski aylar: script'te `AY="2026-06"` (veya `AY="2026-06 2026-07"`) ya da Argümanlar alanına `2026-06`; çalıştırdıktan sonra geri boşaltın.

</details>

> **Not:** Eski `gunluk_yedekleme.pl` cron ile de çalışıyorsa iki kez yedek alınmaması için sunucudaki cron satırını kaldırın:
> `crontab -l | grep -v gunluk_yedekleme.pl | crontab -`

## Bildirimler

Başarılı bir çalıştırmanın Telegram / e-posta bildirimi (örnek):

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

| Olay | Ne zaman gönderilir? |
|---|---|
| ❌ Başarısız / zaman aşımı | Görevde *Başarısız olursa bildirim gönder* açıksa; hata ve son 15 log satırıyla |
| ✅ Başarılı | Görevde *Başarılı olunca da bildirim gönder* açıksa; dosya listesiyle |
| ⚠️ Sunucuya ulaşılamıyor | Erişim kontrolü art arda 2 kez başarısız olunca; sunucu düzelince tekrar mesaj |
| Test | Ayarlar'daki **Test e-postası** / **Test mesajı** düğmeleri |

## Güvenlik

- **HTTPS**: ADM'nin sertifikasını kullanır (`/usr/builtin/etc/certificate/`); yoksa kendi sertifikasını üretir.
- **Ayrı yönetici parolası** (bcrypt). Aynı IP'den 15 dakikada 5 hatalı denemede giriş 10 dakika kilitlenir.
- Oturum çerezi `HttpOnly` + `SameSite=Strict`; değişiklik yapan her istekte CSRF ve köken (Origin) kontrolü; sıkı Content-Security-Policy.
- Parolalar, anahtarlar ve token'lar tarayıcıya **geri gönderilmez** (formda "Kayıtlı (değiştirmek için yazın)" görünür).
- `config.json` yalnızca root okuyabilir (`0600`), veri klasörü `0700`.
- **SSH sunucu anahtarı doğrulama**: ilk bağlantıda kaydedilir, değişirse bağlantı reddedilir. Hostinglerin SFTP anahtarı da böyle kaydedilir; genel geçer olmayan FTPS / site sertifikası onayınızla sabitlenir.
- PHP yardımcısı rastgele adlıdır, gizli anahtar ister, iş bitince silinir, silinemezse 12 saat sonra kendini kapatır.

> [!WARNING]
> **9480 portunu internete açmayın.** Uygulama sunucularınıza root erişimiyle bağlanır; yalnızca yerel ağdan veya VPN üzerinden erişin.

## Dosyalar (NAS üzerinde)

| Yol | İçerik |
|---|---|
| `/usr/local/AppCentral/remoterunner/var/config.json` | Ayarlar, sunucular, hostingler, görevler (`0600`, sadece root) |
| `/usr/local/AppCentral/remoterunner/var/ssh/` | Uygulamanın SSH anahtarı (ed25519) |
| `/usr/local/AppCentral/remoterunner/var/history.json` | Çalıştırma geçmişi |
| `/usr/local/AppCentral/remoterunner/var/logs/` | Her çalıştırmanın logu |
| `/usr/local/AppCentral/remoterunner/var/app.log` | Uygulama logu (sorun giderme) |
| `/volume1/RemoteRunner/` | Varsayılan indirme klasörü (paylaşım klasörü) |

## Sorun giderme

| Belirti | Çözüm |
|---|---|
| İkon açılmıyor | App Central'da uygulamanın **Açık** olduğunu, ADM güvenlik duvarında 9480 portunun izinli olduğunu kontrol edin |
| "Sunucunun SSH anahtarı değişmiş" | Sunucu yeniden kurulduysa **Sunucular → Düzenle → test → Kayıtlı sunucu anahtarını sıfırla** |
| "SFTP kullanılamıyor" | Sunucunun `sshd_config` dosyasında `Subsystem sftp ...` satırı olmalı |
| "Kimlik doğrulama başarısız" | Uygulama anahtarı kullanılıyorsa **Anahtarı sunucuya yükle** ile anahtarı tekrar ekleyin |
| "Zaman aşımı: sunucuya ulaşılamıyor" | Adres, port ve sunucunun güvenlik duvarını kontrol edin; görevde *Bağlantı hatasında tekrar dene*'yi açın |
| Veritabanı "Access denied" (VICIdial) | `nas_yedek.sh` içinde `DB_USER="auto"` |
| Uzak MySQL bağlanamıyor | Hosting panelinde (*Uzak MySQL*) NAS'ın internet IP adresine izin verin veya PHP yardımcısını kullanın |
| FTP sertifika uyarısı | Paylaşımlı hostinglerde normaldir; testte sertifikayı kontrol edip **Bu sertifikaya güven** |
| Telegram mesajı gelmiyor | Bota **Başlat** dediğinizden emin olun, **Chat ID'yi bul** ile yeniden seçin; sonuç **Son gönderim** satırında |
| NAS'ta yer azaldı uyarısı | *NAS'ta boş bırakılacak alan* sınırını ve görevlerin *En fazla N klasör sakla* ayarını gözden geçirin |

Ayrıntılı hata kaydı için: `/usr/local/AppCentral/remoterunner/var/app.log`

## Geliştirme

Tek statik Go ikilisi (CGO yok), gömülü web arayüzü, bağımlılıksız çalışır.

```bash
go test -race ./...                                     # birim testleri
./build.sh                                              # dist/*.apk (arm64 + x86-64)
./build.sh arm64                                        # yalnızca ARM64
go run . -http -listen 127.0.0.1:9480 -data ./devdata -roots ./devvol/volume1 -ui-dir ./ui
```

| Bayrak | Varsayılan | Açıklama |
|---|---|---|
| `-data` | `/usr/local/AppCentral/remoterunner/var` | Veri klasörü (ayarlar, loglar, anahtarlar) |
| `-listen` | `:9480` | Dinlenecek adres |
| `-http` | kapalı | TLS olmadan HTTP (yalnızca test) |
| `-roots` | `/volume1, /volume2 …` | İzin verilen hedef kökleri (virgülle) |
| `-cert`, `-key`, `-pem` | ADM sertifikası | TLS sertifikası |
| `-ui-dir` | — | Arayüzü klasörden sun (geliştirme) |
| `-version` | — | Sürümü yazdır |

Entegrasyon testleri (Docker):
- `test/sshserver/` (BusyBox) ve `test/vicidial-sim/` (MariaDB + GNU find):
  `RR_IT_ADDR=127.0.0.1:2222 RR_IT_PASS=... go test -race -run Integration`
- `test/hosting-sim/` (vsftpd + TLS, SFTP, PHP, MariaDB; çalıştırma komutu Dockerfile'da):
  `RR_HOSTSIM=1 go test -race -run HostingSim` — üç veritabanı yöntemiyle yedekler, dökümü geri yükleyip karşılaştırır.

<details>
<summary><b>Proje yapısı</b></summary>
<br>

```text
.
├── main.go               giriş noktası, bayraklar, HTTPS sunucusu
├── config.go             ayarlar, sunucular, görevler (config.json) ve doğrulama
├── runner.go             görev motoru: SSH, script, SFTP indirme, temizlik
├── schedule.go           zamanlama (gün, hafta, ay, aralık, cron)
├── sshclient.go          SSH bağlantısı, uygulama anahtarı, sunucu anahtarı doğrulama
├── health.go             sunucu erişim kontrolü
├── notify.go             e-posta (SMTP) ve Telegram bildirimleri
├── history.go            çalıştırma geçmişi ve loglar
├── hosting*.go, host*.go hosting yedeği: FTP/SFTP, hızlı mod, zip, veritabanı
├── hosting_helper.php    geçici PHP yardımcısı
├── web.go, tlscert.go    REST API, oturum, güvenlik başlıkları, sertifika
├── ui/                   web arayüzü (ikiliye gömülü)
├── package/CONTROL/      App Central paket bilgileri ve betikleri
├── tools/mkapk/          ASUSTOR APKG 2.0 paketleyici
├── tools/icon/           ikon üretici
├── examples/             VICIdial / Asterisk yedek scriptleri
├── test/                 Docker test ortamları
├── docs/screenshots/     README görselleri
└── build.sh              arm64 + x86-64 .apk derleme
```

</details>

## Sürüm geçmişi

Son sürüm **1.0.7** — hosting yedeği çok daha hızlı (hızlı mod, önceki yedekten kopyalama, 6 paralel FTP bağlantısı).
Tüm değişiklikler: [`package/CONTROL/changelog.txt`](package/CONTROL/changelog.txt) · [Releases](https://github.com/kralldepo/Asustor_Sunucu_yedekleme/releases)

## Lisans

[MIT](LICENSE) © 2026 kralldepo — kullanmak, değiştirmek ve dağıtmak serbesttir; telif ve lisans notu korunmalıdır.
Yazılım "olduğu gibi", hiçbir garanti olmadan sunulur; yedeklerinizi düzenli olarak geri yükleyerek test edin.
