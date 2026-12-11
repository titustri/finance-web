# Prompt Claude Code (VS Code)

Cara pakai:
- Buka folder `keuangan` sebagai workspace di VS Code, panel Claude Code.
- Sebelum tiap tahap: `/clear`.
- Tahap bertanda **[plan]**: aktifkan plan mode dulu (`Shift+Tab`), review rencana, baru approve.
- Selesai tiap tahap: cek di browser (`make dev`, buka `localhost:8080`), baru lanjut. Kalau pakai git: commit.
- Rollback tanpa git: `Esc` 2x (checkpoint Claude Code).

---

## A. Setup git (opsional)

```
Setup git untuk project ini:
- git identity global: nama "<nama>", email "<email>"
- remote origin: https://gitlab.surabaya.go.id/<group>/keuangan.git
- credential helper: store
- commit semua file yang sudah di-stage dengan pesan "docs: PRD, arsitektur, CLAUDE.md"
Push-nya nanti gua jalanin sendiri.
```

Push pertama (jalankan sendiri di terminal): `git push -u origin main`
(username GitLab + Personal Access Token sebagai password).

---

## B. Development MVP (F1–F8)

| # | Tahap | Alasan urutan |
|---|-------|---------------|
| 0 | Skeleton + semua tabel | Fondasi |
| 1 | F1 Login | Semua halaman butuh auth |
| 2 | F2 Rekening | Transaksi butuh rekening |
| 3 | F8 Kategori | Pemasukan/pengeluaran butuh kategori |
| 4 | F4 + F5 | Aturan saldo pertama kali dibangun |
| 5 | F6 Transfer | Aturan saldo untuk dua rekening |
| 6 | F3 Dashboard | Data sudah ada |
| 7 | F7 Riwayat | Filter & paginasi di atas data |
| 8 | Review | Cek semua acceptance criteria |

### Tahap 0: Skeleton [plan]
```
Baca PRD.md dan docs/architecture.md. Setup skeleton project sesuai arsitektur:
go mod, struktur folder, Makefile, Dockerfile, docker-compose (mysql 9.7 + app),
config dari env (gagal start kalau wajib kosong), koneksi MySQL, goose migration
untuk SEMUA tabel di Data Model, sqlc.yaml, layout.html dengan htmx 2
(di-embed), endpoint /healthz, graceful shutdown, subcommand hash-password,
.env.example. Belum ada fitur PRD.
Verifikasi: make lint, make test, make dev, curl /healthz.
```

### Tahap 1: F1 Login
```
Kerjain F1 (login) sesuai PRD dan docs/architecture.md bagian Auth:
login/logout, sesi di MySQL, middleware auth, lockout, CSRF, cleanup sesi
tiap 1 jam. Test semua acceptance criteria F1.
```

### Tahap 2: F2 Rekening
```
Kerjain F2 (CRUD rekening) sesuai PRD. Rekening yang masih punya transaksi
tidak bisa dihapus. Edit saldo awal wajib ikut aturan saldo (untuk sekarang
belum ada transaksi, tapi siapkan lewat service). Test acceptance criteria F2.
```

### Tahap 3: F8 Kategori
```
Kerjain F8 (CRUD kategori) sesuai PRD: unik per jenis, yang dipakai transaksi
tidak bisa dihapus tapi bisa di-rename. Test acceptance criteria F8.
```

### Tahap 4: F4 + F5 [plan]
```
Kerjain F4 (pemasukan) dan F5 (pengeluaran) sesuai PRD, termasuk edit/hapus.
Implementasikan alur saldo di docs/architecture.md bagian "Perhitungan & Aturan
Saldo" (lock FOR UPDATE, cek >= 0, rollback, ErrSaldoTidakCukup -> 422).
Test semua kasus PRD "Aturan saldo" yang relevan dengan pemasukan/pengeluaran,
termasuk hapus pemasukan yang bikin saldo minus.
```

### Tahap 5: F6 Transfer [plan]
```
Kerjain F6 (transfer antar rekening) sesuai PRD, termasuk biaya admin dan
edit/hapus. Pakai alur saldo yang sudah ada, lock dua rekening urut id.
Test semua kasus "Aturan saldo" untuk transfer, termasuk ganti rekening
asal/tujuan saat edit.
```

### Tahap 6: F3 Dashboard
```
Kerjain F3 (dashboard) sesuai PRD: kartu saldo per rekening, total,
10 transaksi terakhir, format Rupiah. Test rumus saldo dan format Rupiah.
```

### Tahap 7: F7 Riwayat
```
Kerjain F7 (riwayat transaksi) sesuai PRD: urut terbaru, filter rekening/jenis/
rentang tanggal yang bisa dikombinasikan, paginasi 20 item. Test acceptance criteria F7.
```

### Tahap 8: Review MVP
```
Cek semua acceptance criteria F1-F8 di PRD.md satu per satu terhadap kode dan test.
Laporkan yang belum terpenuhi saja, jangan langsung diperbaiki.
```

---

## C. Design system: migrasi Pico ke Tailwind [plan]

```
Baca docs/design.md dan docs/architecture.md. Migrasi styling dari Pico ke Tailwind v4:
- Makefile: target css & css-watch (download Tailwind standalone CLI, versi di-pin)
- web/styles/input.css: @import "tailwindcss", @theme dari token design.md,
  @layer components untuk button, card, input, chip, table
- Hapus pico.min.css, terapkan design ke semua halaman & partial: sidebar desktop +
  bottom nav HP, kartu saldo, tabel/list transaksi, modal form & konfirmasi hapus,
  toast, empty/loading state. Font Inter self-hosted.
Jangan ubah logic/handler kecuali yang perlu untuk modal/toast.
Verifikasi: make css, make test, make lint, cek tampilan desktop & lebar 375px.
```

---

## D. Fitur lanjutan (F9–F28)

| # | Tahap | Catatan |
|---|-------|---------|
| D1 | F9 Planning bulanan | Fondasi planning |
| D2 | F10 Centang realisasi | Butuh F9 + refactor service transaksi |
| D3 | F11 Ringkasan planning | Butuh F9 |
| D4 | F12 Template planning | Di atas planning |
| D5 | F13 Kategori cepat | Setelah F12 (menyentuh form planning & template) |
| D6 | F14 Analitik dashboard | Bebas urutan setelah F7 |
| D7 | F15 Import Excel | Bebas urutan setelah F8 |
| D7b | F16 Heatmap tahunan | Setelah F14 (pakai definisi pengeluaran yang sama) |
| D7c | F17 Multi-template & event | Mengubah F9, F11, F12 yang sudah jadi; ada migration data |
| D8 | Rate limit & hardening | Bebas urutan |
| D7g | F22 Bubble + kalkulator | Bebas urutan; hanya client-side |
| D7i | F23 Planning belanja | Bebas urutan; fitur terpisah dari planning bulanan |
| D7j | F24 Shortcut transaksi di bubble | Setelah F22 |
| D7k | F27 Cari teks riwayat | Paling kecil |
| D7l | F26 Penyesuaian saldo | Pakai alur saldo |
| D7n | F28 Profil | Mengubah skema |
| D7o | Update F25 untuk tabel akun | Setelah D7n (F25 sudah jadi) |
| D7m | F25 Backup & restore | Paling besar; kerjakan setelah fitur yang mengubah skema, karena restore butuh schema sama |
| D9 | Review lanjutan | Paling akhir |

### D1: F9 Planning bulanan [plan]
```
Kerjain F9 (planning bulanan) sesuai PRD, docs/architecture.md, dan docs/design.md:
migration tabel planning + planning_item, query sqlc, service, handler, halaman
/planning/{bulan} dengan pemilih bulan + history, CRUD item per grup, menu Planning
di sidebar & bottom nav. Rekening/kategori yang dipakai item planning tidak bisa
dihapus (tampilkan pesan alasan di F2/F8). Belum ada centang, ringkasan, template.
Test semua acceptance criteria F9.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D2: F10 Centang realisasi [plan]
```
Kerjain F10 (centang realisasi) sesuai PRD dan docs/architecture.md bagian
"Centang / uncheck planning". Refactor service transaksi supaya bisa jalan di
dalam *sql.Tx dari luar tanpa mengubah perilaku F4-F6. Modal centang & konfirmasi
uncheck sesuai docs/design.md bagian Planning Checklist.
Test semua acceptance criteria F10, termasuk: saldo tidak cukup (item tetap belum
tercentang), transfer ke rekening yang sama ditolak, hapus & edit transaksi dari
riwayat tercermin di item. Pastikan test F4-F7 tetap lolos.
Verifikasi: make test, make lint.
```

### D3: F11 Ringkasan planning
```
Kerjain F11 (ringkasan planning) sesuai PRD dan docs/design.md bagian Progress Bars:
kartu ringkasan, stacked bar, legenda persen per grup, sisa, alert over budget.
Ringkasan ter-update via hx-swap-oob setiap item ditambah/diubah/dihapus/dicentang.
Test persen (pembulatan 1 desimal), sisa, peringatan over, dan pemasukan 0.
Verifikasi: make css, make test, make lint.
```

### D4: F12 Template planning [plan]
```
Kerjain F12 (template planning) sesuai PRD dan docs/architecture.md: migration
planning_template + planning_template_item, halaman list & detail template, CRUD
template & item, opsi "Salin dari template" (pilih template) saat buat planning.
Test semua acceptance criteria F12, termasuk salin ke bulan kosong, template kosong,
dan hapus/ubah template tidak memengaruhi planning hasil salinan.
Verifikasi: make css, make test, make lint.
```

### D5: F13 Tambah kategori cepat
```
Kerjain F13 (tambah kategori cepat) sesuai PRD, docs/architecture.md bagian
"Tambah kategori cepat", dan docs/design.md. Buat partial kategori_select.html
dan pakai di semua form yang punya kategori: pemasukan, pengeluaran, item planning,
item template. Pakai service kategori F8 yang sama.
Test acceptance criteria F13, termasuk duplikat nama dan isian form tidak hilang.
Verifikasi: make css, make test, make lint, cek di modal desktop & 375px.
```

### D6: F14 Analitik dashboard [plan]
```
Kerjain F14 (analitik di dashboard) sesuai PRD, docs/architecture.md bagian
"Analitik dashboard", dan docs/design.md bagian Charts. Embed Chart.js 4.x
(versi di-pin), buat web/static/charts.js, query agregasi sqlc, endpoint
/analitik dan /analitik/tren, section analitik di dashboard dengan pemilih bulan.
Test acceptance criteria F14: zero-fill tanggal & bulan, biaya admin masuk
pengeluaran, transfer tidak dihitung, ranking + "Lainnya", persen, empty state.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7: F15 Import transaksi dari Excel [plan]
```
Kerjain F15 (import transaksi dari Excel) sesuai PRD, docs/architecture.md bagian
"Import transaksi (F15)", dan docs/design.md bagian Import, termasuk download
template .xlsx (sheet Transaksi + Petunjuk, dropdown Jenis & Rekening dari data
saat diunduh). Tambah dependency github.com/xuri/excelize/v2 (versi stabil
terbaru, sudah rilis > 2 minggu).
Test acceptance criteria F15 pakai file .xlsx yang di-generate di test: template
bisa dibuka & dropdown berisi rekening yang ada, tanggal sel Excel & teks, jumlah
teks bertitik, rekening tidak ada, kategori baru, saldo akhir < 0, duplikat,
baris kosong, > 2.000 baris, file bukan xlsx, preview kedaluwarsa, dan saldo
berubah antara preview dan import (rollback semua).
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7b: F16 Heatmap pengeluaran tahunan
```
Kerjain F16 (heatmap pengeluaran tahunan) sesuai PRD, docs/architecture.md bagian
"Heatmap tahunan (F16)", dan docs/design.md bagian Heatmap Tahunan. Render sebagai
tabel HTML (bukan Chart.js), endpoint /analitik/tahunan, pemilih tahun, di bawah
section analitik F14. Reuse definisi pengeluaran F14.
Test acceptance criteria F16: zero-fill, bulan belum lewat kosong, biaya admin
transfer, urutan + "Lainnya" (>15), tingkat warna 1-5, #1 per bulan termasuk seri,
total baris & kolom, empty state, angka konsisten dengan F14 untuk bulan yang sama.
Verifikasi: make css, make test, make lint, cek desktop & 375px (scroll horizontal).
```

### D7c: F17 Planning multi-template & event [plan]
```
Kerjain F17 (planning multi-template & event) sesuai PRD, docs/architecture.md bagian
planning_section, planning_template_terapan, "Multi-template & event (F17)", dan
docs/design.md bagian Planning Checklist & Progress Bars. Ini mengubah F9, F11, F12
yang sudah jalan: buat migration goose yang memindahkan data lama (planning ->
section bulanan, item -> section_id, template lama -> tipe bulanan) dan bisa di-rollback.
Ganti endpoint /planning/{bulan}/salin dengan /template dan /event. Tambah template
default, duplikat template, duplikat dari bulan lalu, lepas template, event ad-hoc.
Test acceptance criteria F17 + pastikan test F9-F12 lama disesuaikan dan lolos:
migration data lama, 1 section bulanan per bulan, item event tanpa grup & hanya
pengeluaran, terapkan bulanan kedua ditolak, event sama dua kali ditolak, lepas
template (item manual tetap, pemasukan berkurang, ditolak kalau ada yang tercentang),
default unik, duplikat bulan lalu tanpa event, ringkasan bulanan/event/bulan.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D8: Rate limit & hardening HTTP [plan]
```
Implementasikan docs/architecture.md bagian "7a. Rate Limit & Hardening HTTP" dan
lockout per IP + global di bagian Auth, sesuai acceptance criteria F1 dan
Non-Functional di PRD.md. Tanpa dependency baru. Lockout lama yang global
diganti, bukan ditambah.
Test: limit per IP & burst, POST /login lebih ketat, 429 + Retry-After (htmx dan
non-htmx), lockout per IP tidak mengunci IP lain, lockout global, X-Forwarded-For
diabaikan tanpa TRUSTED_PROXIES, prefix IPv6 /64, body > 1 MB -> 413, cleanup entri.
Pakai clock yang bisa di-inject, jangan time.Sleep di test.
Verifikasi: make test, make lint.
```

### D7d: F19 Rincian pemasukan planning [plan]
```
Kerjain F19 (rincian pemasukan planning) sesuai PRD, docs/architecture.md bagian
planning_pemasukan, planning_template / planning_template_item, "Rincian pemasukan
planning (F19)", dan docs/design.md bagian Daftar Pemasukan. Ini mengubah F12 & F17
yang sudah jalan: migration goose pindahkan kolom pemasukan lama jadi baris "Pemasukan"
dan drop kolom pemasukan + pemasukan_ditambahkan, harus bisa di-rollback. Hapus input
pemasukan dari form section, template, dan event ad-hoc.
Test acceptance criteria F19 + sesuaikan test F12/F17 lama: migration data lama,
total = jumlah baris, terapkan/lepas template (baris manual tetap), duplikat template
& bulan lalu ikut menyalin, pemasukan tetap bisa diedit saat ada item tercentang.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7e: F20 Grafik planning
```
Kerjain F20 (grafik planning) sesuai PRD, docs/architecture.md bagian "Grafik
planning (F20)", dan docs/design.md bagian Ringkasan & Grafik Planning. Pakai
Chart.js + charts.js yang sudah ada, donut menggantikan stacked bar. Pastikan grafik
ter-update lewat respons hx-swap-oob (tambah/edit/hapus/centang item & pemasukan).
Test acceptance criteria F20 (hitungan segmen di Go: normal, over, pemasukan 0) dan
template render test untuk partial baru.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7f: F21 Surplus/minus bulanan
```
Kerjain F21 (surplus/minus bulanan) sesuai PRD, docs/architecture.md bagian
"Surplus/minus bulanan (F21)", dan docs/design.md bagian Surplus/Minus Bulanan.
Masuk ke fragment /analitik, ikut pemilih bulan F14.
Test acceptance criteria F21: zero-fill, biaya admin ikut pengeluaran, transfer pokok
tidak dihitung, hitung bulan minus, label bulan berjalan, rentang lintas tahun.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7g: F22 Bubble alat cepat + kalkulator [plan]
```
Kerjain F22 (bubble alat cepat + kalkulator) sesuai PRD, docs/architecture.md bagian
"Bubble alat cepat + kalkulator (F22)", dan docs/design.md bagian Bubble Alat Cepat &
Kalkulator. Vanilla JS di web/static/alat.js, tanpa dependency baru dan tanpa eval.
Tambah atribut data-uang ke semua input uang. Jangan ubah perilaku modal yang ada.
Test: template render test layout (bubble tampil saat login, tidak di halaman login).
Logika JS cek manual di browser, laporkan hasil tiap poin acceptance criteria F22, terutama:
kalkulator tetap terbuka saat klik luar / Esc / modal form dibuka-tutup / pindah halaman,
bisa dipakai saat modal form terbuka, "Pakai" ke input nominal, drag bubble & snap tepi,
presedensi (2+3×4=14), persen (200.000+10%=220.000), bagi nol.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7h: Item event boleh transfer (F17)
```
Update F17 sesuai PRD (AC section event, template event, centang item event) dan
docs/architecture.md bagian "Multi-template & event (F17)": item event (planning &
template) sekarang boleh jenis transfer seperti item bulanan, tetap tanpa grup.
Hapus batasan "hanya pengeluaran" di validasi service dan tampilkan pilihan jenis
di form item event. Tidak perlu migration.
Test: tambah/edit item event transfer (planning & template), tolak rekening tujuan
kosong, centang/uncheck item event transfer (aturan saldo), terapkan template event
berisi transfer, ringkasan event ikut menghitung transfer. Sesuaikan test lama yang
mengharapkan error "Item event hanya bisa jenis pengeluaran".
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7i: F23 Planning belanja [plan]
```
Kerjain F23 (planning belanja) sesuai PRD, docs/architecture.md bagian belanja_plan,
belanja_item, "Planning belanja (F23)", route /belanja, dan docs/design.md bagian
Planning Belanja. Migration goose baru (bisa di-rollback). Tidak menyentuh tabel
planning dan tidak membuat transaksi.
Test acceptance criteria F23: validasi plan & barang, link hanya http/https
(tolak javascript:, ftp:, tanpa host), subtotal harga × jumlah, ringkasan (normal,
over budget, info cukup untuk Wajib, sudah/belum dibeli), centang tidak membuat
transaksi, plan arsip read-only, hapus plan ikut hapus barang, template render test.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7j: F24 Shortcut transaksi di bubble
```
Kerjain F24 (shortcut transaksi di bubble) sesuai PRD, docs/architecture.md bagian
"Shortcut transaksi di bubble (F24)", dan docs/design.md bagian Menu Bubble. Pakai
ulang form & route transaksi yang ada (penanda asal=alat), jangan bikin form baru.
Test handler: GET form dengan asal=alat (hidden input, tanpa target #transaksi-list),
POST sukses asal=alat (HX-Trigger tutupModal+toast, HX-Refresh hanya untuk HX-Current-URL
/, /transaksi, /rekening, /kategori), POST 422 tetap tampil error, alur lama tanpa asal
tidak berubah. Cek manual di browser: shortcut dari Planning & Belanja, saldo kurang,
tambah kategori cepat, kalkulator "Pakai" ke jumlah, shortcut nonaktif saat modal lain terbuka.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7k: F27 Cari teks di riwayat
```
Kerjain F27 (cari teks di riwayat) sesuai PRD, docs/architecture.md bagian "Cari teks
riwayat (F27)", dan docs/design.md bagian Cari Riwayat.
Test: cocok sebagian & tidak case-sensitive, % dan _ dianggap huruf biasa, gabung
filter F7, paginasi + q di URL, kosong/spasi = tanpa filter, > 100 karakter ditolak/dipotong.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7l: F26 Penyesuaian saldo
```
Kerjain F26 (penyesuaian saldo) sesuai PRD, docs/architecture.md bagian "Penyesuaian
saldo (F26)", dan docs/design.md bagian Sesuaikan Saldo. Wajib lewat alur saldo
(lock FOR UPDATE) di service transaksi.
Test: selisih positif -> pemasukan, negatif -> pengeluaran, 0 ditolak, saldo
sebenarnya < 0 ditolak, kategori dibuat otomatis sekali lalu dipakai ulang, selisih
dihitung ulang di server (saldo berubah antara preview dan simpan), saldo akhir =
saldo sebenarnya.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7m: F25 Backup & restore [plan]
```
Kerjain F25 (backup & restore) sesuai PRD, docs/architecture.md bagian "Backup &
restore (F25)", dan docs/design.md bagian Backup. Restore TIDAK boleh mengeksekusi
SQL dari file: parser INSERT ketat + whitelist tabel/kolom + parameter.
Update README bagian Backup & restore (download dari aplikasi + restore manual .sql.gz).
Test: round-trip (seed data -> backup -> kosongkan -> restore -> data sama persis,
termasuk NULL, string dengan kutip/backslash/newline, emoji), file bukan backup,
schema beda, file terpotong (tanpa penutup), statement selain INSERT (mis. DROP/UPDATE
di tengah), tabel/kolom tak dikenal, gzip bomb > 200 MB, konfirmasi salah, restore
gagal di tengah -> data lama utuh, sesi login tetap, restore_id kedaluwarsa.
Cek manual: restore manual pakai mysql dari file hasil download juga jalan.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7n: F28 Profil (ganti username & password) [plan]
```
Kerjain F28 (profil) sesuai PRD (F1 & F28), docs/architecture.md bagian akun,
Auth, "Profil & reset password (F28)", Config, dan docs/design.md bagian Profil.
Migration goose tabel akun (bisa di-rollback). Seed dari env saat tabel kosong.
Tambah subcommand reset-password. Backup/restore (F25) dikerjakan terpisah di D7o.
Update README (setup awal, reset-password, hapus cara
ganti password lewat .env) dan .env.example (komentar: hanya dipakai start pertama).
Test: seed awal, env diabaikan saat akun ada, login pakai data DB, ganti username
(validasi, password sekarang salah), ganti password tanpa password sekarang (12–72 byte,
ulangi beda, sama dengan lama), sesi lain terhapus & sesi sekarang tetap, rate limit, reset-password
(password baru bisa login, semua sesi terhapus, --username), password tidak masuk log.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```

### D7o: Update F25 backup & restore untuk tabel akun (setelah D7n)
```
Update F25 sesuai docs/architecture.md bagian "Profil & reset password (F28)" poin
Backup F25: data akun & sessions tidak di-dump dan tidak disentuh restore; struktur
akun ditulis CREATE TABLE IF NOT EXISTS tanpa DROP & data. Tambah daftar tabel yang
dikecualikan di internal/backup dan sesuaikan TestTabelLengkap.
Test: dump tidak berisi data akun, restore tidak mengubah username/password & sesi,
round-trip tetap lolos, restore manual pakai mysql ke DB kosong lalu app start ->
akun di-seed dari env dan bisa login. Catat di README: backup yang dibuat sebelum F28
beda versi schema, jadi restore-nya manual lewat mysql.
Verifikasi: make test, make lint.
```

### D9: Review lanjutan
```
Cek semua acceptance criteria F9-F28, Non-Functional, dan docs/architecture.md
bagian 7a di PRD.md/architecture satu per satu terhadap kode dan test.
Laporkan yang belum terpenuhi saja, jangan langsung diperbaiki.
```

---

## E. Pola prompt fitur baru

Rencana fitur di sesi perencanaan dulu (update PRD/architecture/design), lalu:
```
Kerjain F<N> (<nama fitur>) sesuai PRD, docs/architecture.md bagian "<bagian>",
dan docs/design.md bagian <bagian>. Test semua acceptance criteria F<N>.
Verifikasi: make css, make test, make lint, cek desktop & 375px.
```
