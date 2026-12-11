# Keuangan

Web app pencatatan keuangan pribadi (Go + MySQL), dijalankan dengan Docker Compose.
Spesifikasi: `PRD.md`, `docs/architecture.md`, `docs/design.md`.

## Prasyarat server
- Docker Engine + Docker Compose v2
- Git, akses ke repo GitLab
- Port 8080 terbuka (atau reverse proxy di depannya, lihat bagian HTTPS)

## Deploy pertama

```bash
git clone https://gitlab.surabaya.go.id/<group>/keuangan.git
cd keuangan
cp .env.example .env
chmod 600 .env
```

Buat hash password login (hanya dipakai saat start pertama untuk membuat akun di database):

```bash
echo -n 'password-login-kamu' | docker compose run --rm -T --no-deps --build app hash-password
```

Isi `.env` (wajib diganti semua nilai `ganti-*`):

| Variabel | Isi |
|----------|-----|
| `APP_ENV` | `dev` kalau akses lewat HTTP (LAN), `prod` hanya kalau sudah ada HTTPS |
| `APP_USERNAME` | username login awal |
| `APP_PASSWORD_HASH` | hasil `hash-password`, **pakai kutip tunggal** |
| `MYSQL_ROOT_PASSWORD`, `MYSQL_PASSWORD` | password acak yang kuat |
| `TRUSTED_PROXIES` | IP reverse proxy (kosongkan kalau tanpa proxy) |

`DATABASE_DSN` di `.env` hanya untuk `make dev`; di Docker Compose DSN dibentuk otomatis dari `MYSQL_*`.

Jalankan:

```bash
docker compose up -d --build
docker compose ps                 # mysql harus healthy, app running
curl -s localhost:8080/healthz    # harus: ok
```

Migration database berjalan otomatis saat app start. Start pertama membuat akun dari `APP_USERNAME` + `APP_PASSWORD_HASH`
(app gagal start kalau keduanya kosong). Setelah itu akun disimpan di database dan dua variabel itu diabaikan;
username & password diganti lewat menu **Profil**.

## Lupa password

```bash
docker compose exec app /keuangan reset-password                     # password acak baru, username tetap
docker compose exec app /keuangan reset-password --username admin2   # sekalian ganti username
```

Password baru dicetak sekali (catat), semua sesi login di-logout. Login pakai password itu lalu ganti lewat menu **Profil**.

## Update versi

```bash
git pull
docker compose up -d --build
docker compose logs -f app        # cek migration & start tanpa error
```

## Backup & restore

Backup: login, buka menu **Backup** (sidebar, atau ikon database di header HP), klik **Download backup**.
Hasilnya `keuangan-YYYYMMDD-HHMMSS.sql.gz` berisi struktur + data semua tabel dan versi migration (tanpa sesi login).
Simpan di luar server; file ini berisi data keuangan.

Restore lewat aplikasi (versi aplikasi harus sama dengan saat backup dibuat): menu **Backup** -> pilih file `.sql.gz` -> **Periksa**
-> cek ringkasan -> **Restore** -> ketik `RESTORE`. Semua data diganti isi backup; user tetap login.

Restore manual lewat `mysql` (misal pindah server, setelah `docker compose up -d` di server baru, atau backup dari versi aplikasi lama):

```bash
gunzip -c keuangan-YYYYMMDD-HHMMSS.sql.gz \
  | docker compose exec -T mysql sh -c 'mysql -u root -p"$MYSQL_ROOT_PASSWORD" "$MYSQL_DATABASE"'
docker compose restart app
```

Restart app menjalankan migration otomatis, jadi backup versi lama ikut dibawa ke skema terbaru.
Backup versi lama di-restore ke database kosong: tabel yang belum ada di backup lama akan bentrok dengan migration.
Akun login dan sesi tidak ikut backup: restore manual ke database kosong membuat akun dari `APP_USERNAME` + `APP_PASSWORD_HASH`
di `.env` saat app start; restore ke database yang sudah ada tidak mengubah akun dan tidak me-logout.

Backup yang dibuat sebelum ada menu Profil (baris pertama file berisi `format=1`) beda versi schema, jadi tidak bisa di-restore
lewat aplikasi. File itu juga tidak memuat tabel sesi login, jadi restore manualnya ke database yang sudah pernah dijalankan
app versi sekarang (jangan ke database kosong), lalu hapus tabel `akun` supaya dibuat ulang migration dan diisi dari `.env`:

```bash
gunzip -c keuangan-YYYYMMDD-HHMMSS.sql.gz \
  | docker compose exec -T mysql sh -c 'mysql -u root -p"$MYSQL_ROOT_PASSWORD" "$MYSQL_DATABASE"'
docker compose exec -T mysql sh -c 'mysql -u root -p"$MYSQL_ROOT_PASSWORD" "$MYSQL_DATABASE" -e "DROP TABLE akun"'
docker compose restart app
```

Login pakai username & password dari `.env`, lalu ganti lewat menu **Profil** kalau perlu.

Alternatif dari server (misal untuk cron), formatnya bisa di-restore manual dengan cara yang sama (tanpa `gunzip`):

```bash
docker compose exec -T mysql sh -c 'mysqldump -u root -p"$MYSQL_ROOT_PASSWORD" --single-transaction "$MYSQL_DATABASE"' \
  > backup-$(date +%F).sql
```

> Data tidak ikut git. Server baru selalu mulai dengan database kosong sampai di-restore.

## HTTPS

- `APP_ENV=prod` membuat cookie sesi `Secure`: **tanpa HTTPS login akan selalu kembali ke halaman login**.
- Untuk akses dari internet: pasang reverse proxy TLS (Caddy/nginx) di depan app, isi `TRUSTED_PROXIES`
  dengan IP proxy, dan ubah port app di `docker-compose.yml` jadi `"127.0.0.1:8080:8080"` supaya app tidak bisa diakses langsung.

## Catatan

- `.env` tidak di-commit. Simpan salinannya di tempat aman (password manager).
- Service `mysql` di `docker-compose.yml` tidak punya `restart:`, jadi tidak otomatis nyala setelah server reboot.
  Setelah reboot jalankan `docker compose up -d`, atau tambahkan `restart: unless-stopped` di service `mysql`.

## Development

Lihat `CLAUDE.md` untuk command (`make dev`, `make test`, `make lint`, `make css`).
