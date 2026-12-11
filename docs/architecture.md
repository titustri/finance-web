# Arsitektur: Keuangan

> Update terakhir: 2026-11-27 | Referensi fitur: `PRD.md`

## 1. Stack
| Layer | Pilihan | Alasan |
|-------|---------|--------|
| Bahasa | Go 1.27 | |
| HTTP | net/http (stdlib), routing pola Go 1.22+ (`GET /rekening/{id}`) | Tanpa framework |
| Template | html/template (stdlib) | Mudah untuk yang terbiasa HTML, tanpa build step |
| Interaksi UI | htmx 2.0.x (file di-embed, bukan CDN) | Update sebagian halaman tanpa nulis JS |
| Excel | github.com/xuri/excelize/v2 (F15) | Baca/tulis .xlsx termasuk data validation (dropdown) |
| Chart | Chart.js 4.6.1 UMD (`web/static/chart.umd.min.js`, di-embed, bukan CDN) | Line & bar + tooltip siap pakai, tanpa build step |
| CSS | Tailwind CSS v4 (standalone CLI, tanpa Node) | Kontrol penuh untuk design system di docs/design.md |
| Database | MySQL 9.7 LTS | Ketentuan project |
| Driver DB | github.com/go-sql-driver/mysql | Driver standar `database/sql` |
| Akses DB | sqlc (engine mysql) | SQL eksplisit, kode Go type-safe |
| Migration | goose | File SQL versioned, bisa dijalankan dari Go |
| Password | golang.org/x/crypto/bcrypt | Hash password |
| CSRF | `http.CrossOriginProtection` (stdlib) | Tanpa library tambahan |
| Deploy | Docker compose (app + mysql) | Setup dev = prod |

## 2. Diagram
```
Browser (HTML + htmx + Tailwind CSS)
   | HTTP: full page (navigasi) / HTML fragment (aksi htmx)
   v
Go HTTP server
   |- middleware : request log (slog), recover, CSRF, auth (cek sesi)
   |- handler    : parse form, validasi input, render template
   |- service    : business logic + aturan saldo, buka DB transaction
   '- repository : query hasil sqlc
   v
MySQL 9.7 LTS
```

## 3. Struktur Folder
```
cmd/keuangan/main.go          entrypoint: load config, migrate, start server
internal/config/              load & validasi env var
internal/handler/             HTTP handler per fitur (auth, rekening, kategori, transaksi, dashboard)
internal/middleware/          log, recover, auth, csrf
internal/service/             business logic per fitur
internal/repository/          query/*.sql (input sqlc) + kode hasil generate
internal/money/               format Rupiah (int64 -> "Rp 1.250.000")
migrations/                   file migration goose (*.sql), di-embed
web/templates/layout.html     layout dasar (nav, include css/js)
web/templates/pages/          satu file per halaman
web/templates/partials/       fragment untuk respons htmx (baris tabel, form, pesan error)
web/styles/input.css          sumber Tailwind: @import "tailwindcss", @theme (token design.md), @layer components
web/static/                   app.css (hasil build Tailwind, di-commit), htmx.min.js, fonts/ (di-embed)
sqlc.yaml
Dockerfile
docker-compose.yml
Makefile
.env.example
```

## 4. Kontrak HTTP
Aturan: navigasi biasa balikin **full page**. Request dengan header `HX-Request: true`
balikin **fragment** dari `partials/`. Redirect setelah sukses pakai header `HX-Redirect`
(htmx) atau 303 (non-htmx).

| Method | Path | Fitur | Respons |
|--------|------|-------|---------|
| GET | /healthz | - | 200 `ok` (tanpa login, cek koneksi DB) |
| GET | /login | F1 | page login |
| POST | /login | F1 | sukses: redirect ke `/`; gagal: fragment error |
| POST | /logout | F1 | hapus sesi, redirect ke `/login` |
| GET | / | F3, F14 | page dashboard (saldo per rekening, total, 10 transaksi terakhir, section analitik bulan ini) |
| GET | /analitik?bulan=YYYY-MM | F14, F21 | fragment section analitik (grafik harian + ranking + tren default + surplus/minus 12 bulan) |
| GET | /analitik/tren?bulan=YYYY-MM&kategori_id= | F14 | fragment grafik tren 12 bulan satu kategori |
| GET | /transaksi/import | F15 | page import (upload) |
| GET | /transaksi/import/template | F15 | download .xlsx template (`Content-Disposition: attachment`) |
| POST | /transaksi/import | F15 | multipart upload, parse + validasi, fragment preview (berisi `import_id`) |
| POST | /transaksi/import/{import_id} | F15 | commit import, fragment ringkasan / error 422 |
| GET | /analitik/tahunan?tahun=YYYY | F16 | fragment heatmap kategori × bulan |
| GET | /profil | F28 | page profil (form ganti username & password) |
| POST | /profil/username | F28 | ganti username (body `username`, `password_sekarang`), toast / 422 |
| POST | /profil/password | F28 | ganti password (body `password_baru`, `password_ulang`), toast / 422 |
| GET | /backup | F25 | page backup (download + form restore) |
| GET | /backup/download | F25 | stream `.sql.gz` (`Content-Disposition: attachment`, `Cache-Control: no-store`) |
| POST | /backup/restore | F25 | multipart upload, validasi + parse, fragment ringkasan (berisi `restore_id`) / 422 |
| POST | /backup/restore/{restore_id} | F25 | body `konfirmasi=RESTORE`; restore, `HX-Refresh` + toast / 422 |
| GET | /rekening/{id}/sesuaikan | F26 | fragment modal sesuaikan saldo |
| GET | /rekening/{id}/sesuaikan/selisih?saldo= | F26 | fragment teks selisih (live, `hx-trigger="input changed delay:300ms"`) |
| POST | /rekening/{id}/sesuaikan | F26 | buat transaksi penyesuaian, `suksesModal` + `HX-Refresh` / 422 |
| GET | /rekening | F2 | page list rekening |
| GET | /rekening/new | F2 | fragment form |
| POST | /rekening | F2 | buat, fragment baris baru / error |
| GET | /rekening/{id}/edit | F2 | fragment form edit |
| PUT | /rekening/{id} | F2 | update, fragment baris / error |
| DELETE | /rekening/{id} | F2 | hapus, fragment kosong / error |
| GET | /kategori | F8 | page list kategori (dikelompokkan per jenis) |
| POST, PUT, DELETE | /kategori, /kategori/{id} | F8 | pola sama dengan rekening |
| GET | /transaksi | F7, F27 | page riwayat; query `rekening_id`, `jenis`, `kategori_id`, `dari`, `sampai`, `q` (cari catatan), `page` |
| GET | /transaksi/new?jenis=pemasukan\|pengeluaran\|transfer | F4-F6 | fragment form sesuai jenis |
| POST | /transaksi | F4-F6 | buat, fragment / error |
| GET | /transaksi/{id}/edit | F4-F6 | fragment form edit |
| PUT | /transaksi/{id} | F4-F6 | update, fragment / error |
| DELETE | /transaksi/{id} | F4-F6 | hapus (konfirmasi lewat modal `<dialog>`, lihat docs/design.md), fragment / error |
| GET | /transaksi/hapus-massal?lingkup=semua\|bulan&bulan=YYYY-MM&rekening_id= | F18 | fragment modal: pilihan lingkup + jumlah transaksi yang akan dihapus (di-refresh htmx saat pilihan berubah) |
| POST | /transaksi/hapus-massal | F18 | body `lingkup`, `bulan`, `rekening_id` (kosong = semua), `konfirmasi=HAPUS`; sukses: toast "N transaksi dihapus" + refresh riwayat; saldo < 0 / konfirmasi salah: 422 |
| POST | /kategori/cepat | F13 | body: `kategori_nama`, `kategori_jenis` (hidden input). Respons: fragment `kategori_select.html` (swap `outerHTML` wrapper). Sukses: kategori baru `selected`, input nama tertutup; duplikat/invalid: 422 fragment yang sama dengan pesan di bawah input, opsi "+ Kategori baru" tetap terpilih. Non-htmx: redirect `/kategori` |
| GET | /planning | F9 | redirect ke `/planning/{bulan}` bulan depan |
| GET | /planning/{bulan} | F9, F11, F17 | page planning (`bulan` = `YYYY-MM`): section bulanan (item per grup) + section event + ringkasan + history |
| POST | /planning/{bulan} | F9, F17 | buat planning; body `sumber` = `default` \| `template` (+`template_id` bulanan) \| `bulan_lalu` \| `kosong` |
| DELETE | /planning/{bulan} | F9 | hapus planning (ditolak kalau ada item tercentang) |
| PUT | /planning/section/{id} | F17 | ubah nama section, fragment / error |
| GET | /planning/section/{id}/pemasukan/new, /planning/pemasukan/{id}/edit | F19 | fragment form baris pemasukan |
| POST | /planning/section/{id}/pemasukan | F19 | tambah baris, fragment list pemasukan section + ringkasan & grafik (`hx-swap-oob`) |
| PUT, DELETE | /planning/pemasukan/{id} | F19 | ubah/hapus baris, respons sama dengan POST |
| POST | /planning/{bulan}/event | F17 | tambah section event: `template_id` (event) atau `nama` (ad-hoc) |
| DELETE | /planning/section/{id} | F17 | hapus section event (ditolak kalau ada item tercentang; section bulanan tidak bisa dihapus) |
| POST | /planning/{bulan}/template | F17 | terapkan template bulanan ke section bulanan (`template_id`) |
| DELETE | /planning/section/{id}/template | F17 | lepas template section itu (bulanan: hapus item asal template yang diterapkan; event: hapus section-nya) |
| GET | /planning/section/{id}/item/new | F9, F17 | fragment form tambah item (form menyesuaikan tipe section; query `grup` untuk preselect) |
| POST | /planning/section/{id}/item | F9, F17 | tambah item, fragment baris + ringkasan (`hx-swap-oob`) |
| GET | /planning/item/{id}/edit | F9 | fragment form edit |
| PUT, DELETE | /planning/item/{id} | F9 | ubah/hapus item (ditolak kalau tercentang) |
| GET | /planning/item/{id}/centang | F10 | fragment modal centang (rekening, nominal, tanggal, biaya admin) |
| POST | /planning/item/{id}/centang | F10 | buat transaksi + tandai item, fragment baris + ringkasan / error 422 |
| DELETE | /planning/item/{id}/centang | F10 | uncheck: hapus transaksi, fragment baris + ringkasan / error 422 |
| GET | /belanja?arsip=1 | F23 | page list plan belanja (tab Aktif/Arsip) |
| GET | /belanja/new, /belanja/{id}/edit | F23 | fragment form plan (nama, budget) |
| POST | /belanja | F23 | buat plan, `HX-Redirect` ke detail / 422 |
| GET | /belanja/{id} | F23 | page detail plan: ringkasan + barang |
| PUT, DELETE | /belanja/{id} | F23 | ubah nama/budget (fragment ringkasan) / hapus plan (redirect ke list) |
| POST | /belanja/{id}/arsip, /belanja/{id}/kembalikan | F23 | arsipkan / kembalikan (redirect ke detail) |
| GET | /belanja/{id}/item/new, /belanja/item/{id}/edit | F23 | fragment form barang |
| POST | /belanja/{id}/item | F23 | tambah barang, fragment baris + ringkasan (`hx-swap-oob`) |
| PUT, DELETE | /belanja/item/{id} | F23 | ubah/hapus barang, respons sama dengan POST |
| POST, DELETE | /belanja/item/{id}/dibeli | F23 | tandai / batal dibeli, fragment baris + ringkasan |
| GET | /planning/template | F12 | page list template |
| POST | /planning/template | F12, F17 | buat template (nama, tipe `bulanan`/`event`) |
| POST | /planning/template/{id}/duplikat | F17 | duplikat template jadi "<nama> (salinan)" |
| POST | /planning/template/{id}/default | F17 | jadikan template bulanan default (lepas default lama) |
| GET | /planning/template/{id} | F12 | page detail template + item |
| PUT, DELETE | /planning/template/{id} | F12 | rename, hapus template (item & pemasukan ikut terhapus) |
| POST | /planning/template/{id}/pemasukan | F19 | tambah baris pemasukan template, fragment list + grafik (`hx-swap-oob`) |
| PUT, DELETE | /planning/template/pemasukan/{id} | F19 | ubah/hapus baris pemasukan template |
| GET | /planning/template/{id}/pemasukan/new, /planning/template/pemasukan/{id}/edit | F19 | fragment form baris pemasukan template |
| POST | /planning/template/{id}/item | F12 | tambah item template |
| PUT, DELETE | /planning/template/item/{id} | F12 | ubah/hapus item template |
| GET | /planning/template/new, /planning/template/{id}/edit | F12 | fragment form template |
| GET | /planning/template/{id}/item/new, /planning/template/item/{id}/edit | F12 | fragment form item template (form item planning yang sama) |
| ~~POST /planning/{bulan}/salin~~ | | F12 | dihapus, diganti `POST /planning/{bulan}/template` dan `/event` (F17) |

Error:
- Validasi / aturan bisnis: status 422, fragment `partials/error.html` berisi pesan
  (mis. "Saldo BCA tidak cukup (saldo: Rp 150.000)"), ditarget ke area pesan di form.
- Tidak ditemukan: 404. Error internal: 500 + pesan umum, detail hanya di log.

## 5. Data Model
Semua uang `BIGINT` dalam Rupiah utuh (tanpa desimal, tanpa float).

### rekening
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| nama_bank | VARCHAR(100) NOT NULL | |
| nama_rekening | VARCHAR(100) NULL | nama/nomor rekening |
| saldo_awal | BIGINT NOT NULL DEFAULT 0 | CHECK >= 0 |
| created_at, updated_at | DATETIME | |

### kategori
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| nama | VARCHAR(100) NOT NULL | |
| jenis | ENUM('pemasukan','pengeluaran') NOT NULL | |
| created_at, updated_at | DATETIME | |
UNIQUE (jenis, nama)

### transaksi
Satu tabel untuk semua jenis supaya riwayat & filter cukup satu query.
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| jenis | ENUM('pemasukan','pengeluaran','transfer') NOT NULL | |
| rekening_id | BIGINT NOT NULL FK rekening | pemasukan: tujuan; pengeluaran & transfer: asal |
| rekening_tujuan_id | BIGINT NULL FK rekening | hanya transfer |
| kategori_id | BIGINT NULL FK kategori | wajib untuk pemasukan/pengeluaran, NULL untuk transfer |
| jumlah | BIGINT NOT NULL | CHECK > 0 |
| biaya_admin | BIGINT NOT NULL DEFAULT 0 | CHECK >= 0, hanya transfer |
| tanggal | DATE NOT NULL | |
| catatan | VARCHAR(255) NULL | |
| created_at, updated_at | DATETIME | |
Index: (rekening_id, tanggal), (rekening_tujuan_id, tanggal), (jenis, tanggal), (tanggal).
FK `ON DELETE RESTRICT` (rekening/kategori yang dipakai tidak bisa dihapus).
CHECK: transfer -> `rekening_tujuan_id IS NOT NULL AND rekening_tujuan_id <> rekening_id`.
Validasi kecocokan jenis kategori dengan jenis transaksi dilakukan di service.

### planning
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| bulan | DATE NOT NULL UNIQUE | selalu tanggal 1 (mis. 2026-12-01) |
| created_at, updated_at | DATETIME | |
Pemasukan ada di `planning_pemasukan` per section (F19). Total pemasukan bulan = `SUM(planning_pemasukan.nominal)` semua section.

### planning_section (F17)
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| planning_id | BIGINT NOT NULL FK planning ON DELETE CASCADE | |
| tipe | ENUM('bulanan','event') NOT NULL | |
| nama | VARCHAR(100) NOT NULL | default "Bulanan" / nama template / nama event ad-hoc |
| template_id | BIGINT NULL FK planning_template ON DELETE SET NULL | template event asal section ini (NULL untuk bulanan & ad-hoc) |
| bulanan_key | BIGINT GENERATED ALWAYS AS (IF(tipe='bulanan', planning_id, NULL)) VIRTUAL, UNIQUE | menjamin tepat satu section bulanan per planning |
| urutan | INT NOT NULL DEFAULT 0 | |
| created_at, updated_at | DATETIME | |
UNIQUE (planning_id, nama), UNIQUE (planning_id, template_id) — NULL boleh berulang.
Kolom `pemasukan` di-drop (F19); pemasukan section = `SUM(planning_pemasukan.nominal)`.

### planning_pemasukan (F19)
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| section_id | BIGINT NOT NULL FK planning_section ON DELETE CASCADE | |
| nama | VARCHAR(100) NOT NULL | |
| nominal | BIGINT NOT NULL | CHECK > 0 |
| template_id | BIGINT NULL FK planning_template ON DELETE SET NULL | template asal baris (dipakai saat lepas template); NULL = manual |
| urutan | INT NOT NULL DEFAULT 0 | |
| created_at, updated_at | DATETIME | |
INDEX (section_id). Tidak ada relasi ke `transaksi`: murni rencana.

### planning_template_terapan (F17)
Mencatat template **bulanan** yang diterapkan ke section bulanan (supaya bisa dilepas dengan benar).
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| section_id | BIGINT PK FK planning_section ON DELETE CASCADE | satu template bulanan per section bulanan |
| template_id | BIGINT NULL FK planning_template ON DELETE SET NULL | |

### planning_item
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| section_id | BIGINT NOT NULL FK planning_section ON DELETE CASCADE | menggantikan `planning_id` (F17) |
| nama | VARCHAR(100) NOT NULL | |
| grup | ENUM('living','playing','saving') NULL | wajib di section bulanan, NULL di section event (divalidasi service) |
| template_id | BIGINT NULL FK planning_template ON DELETE SET NULL | template asal item (dipakai saat lepas template bulanan); NULL = manual / duplikat bulan lalu tanpa template |
| jenis | ENUM('pengeluaran','transfer') NOT NULL | jenis realisasi |
| kategori_id | BIGINT NULL FK kategori RESTRICT | wajib kalau jenis pengeluaran |
| rekening_tujuan_id | BIGINT NULL FK rekening RESTRICT | wajib kalau jenis transfer |
| nominal | BIGINT NOT NULL | CHECK > 0, nominal rencana |
| catatan | VARCHAR(255) NULL | |
| transaksi_id | BIGINT NULL UNIQUE FK transaksi **ON DELETE SET NULL** | NULL = belum tercentang |
| urutan | INT NOT NULL DEFAULT 0 | urutan tampil |
| created_at, updated_at | DATETIME | |
CHECK: `(jenis='pengeluaran' AND kategori_id IS NOT NULL AND rekening_tujuan_id IS NULL)
OR (jenis='transfer' AND rekening_tujuan_id IS NOT NULL AND kategori_id IS NULL)`.
Status tercentang dan nominal realisasi **tidak disimpan**: dibaca dari `transaksi_id` + JOIN `transaksi.jumlah`,
jadi hapus/edit transaksi lewat riwayat otomatis tercermin.

### planning_template / planning_template_item
- `planning_template`: `id` PK, `nama VARCHAR(100) NOT NULL UNIQUE`, `tipe ENUM('bulanan','event') NOT NULL DEFAULT 'bulanan'`,
  `is_default BOOL NOT NULL DEFAULT FALSE`,
  `default_key TINYINT GENERATED ALWAYS AS (IF(is_default, 1, NULL)) STORED UNIQUE` (maks satu default),
  `created_at`, `updated_at`. Default hanya boleh untuk tipe bulanan (CHECK `NOT is_default OR tipe='bulanan'`).
- Kolom `planning_template.pemasukan` di-drop (F19), diganti `planning_template_pemasukan`: `id` PK,
  `template_id BIGINT NOT NULL FK planning_template ON DELETE CASCADE`, `nama VARCHAR(100) NOT NULL`,
  `nominal BIGINT NOT NULL` (CHECK > 0), `urutan INT NOT NULL DEFAULT 0`, `created_at`, `updated_at`.
- `planning_template_item.grup` jadi NULL-able: wajib untuk template bulanan, NULL untuk template event (jenis pengeluaran atau transfer, sama dengan bulanan).
- `planning_template_item`: kolom sama dengan `planning_item`, tapi `planning_id` diganti
  `template_id BIGINT NOT NULL FK planning_template ON DELETE CASCADE`, dan tanpa `transaksi_id`.
- Hasil salin tetap independen (edit planning tidak mengubah template); referensi `template_id` di section/item hanya untuk
  fitur lepas template, dan jadi NULL kalau template dihapus.
- Terapkan/lepas/duplikat = INSERT ... SELECT / DELETE dalam satu DB transaction.

### belanja_plan (F23)
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| nama | VARCHAR(100) NOT NULL UNIQUE | |
| budget | BIGINT NOT NULL DEFAULT 0 | CHECK >= 0 |
| diarsip | BOOL NOT NULL DEFAULT FALSE | |
| created_at, updated_at | DATETIME | `updated_at` juga di-touch saat barang berubah (urutan list) |

### belanja_item (F23)
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | BIGINT PK AUTO_INCREMENT | |
| plan_id | BIGINT NOT NULL FK belanja_plan ON DELETE CASCADE | |
| nama | VARCHAR(150) NOT NULL | |
| harga | BIGINT NOT NULL | CHECK > 0, harga satuan |
| jumlah | INT NOT NULL DEFAULT 1 | CHECK BETWEEN 1 AND 9999 |
| url | VARCHAR(2048) NULL | hanya http/https (divalidasi service) |
| prioritas | ENUM('wajib','opsional') NOT NULL DEFAULT 'wajib' | |
| catatan | VARCHAR(255) NULL | |
| dibeli | BOOL NOT NULL DEFAULT FALSE | murni status, tidak terhubung ke `transaksi` |
| created_at, updated_at | DATETIME | |
INDEX (plan_id, prioritas, id). Subtotal = `harga * jumlah` dihitung di query/Go (maks 9.999 × harga, aman di BIGINT untuk harga wajar; validasi harga maks 10^12).

### akun (F28)
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| id | TINYINT PK | CHECK (id = 1): hanya satu akun |
| username | VARCHAR(50) NOT NULL | |
| password_hash | VARCHAR(255) NOT NULL | bcrypt |
| updated_at | DATETIME NOT NULL | |

### sessions
| Kolom | Tipe | Keterangan |
|-------|------|------------|
| token_hash | CHAR(64) PK | SHA-256 dari token di cookie |
| expires_at | DATETIME NOT NULL | |
| created_at | DATETIME | |

### Relasi
- rekening 1-N transaksi (via `rekening_id` dan `rekening_tujuan_id`)
- kategori 1-N transaksi
- planning 1-N planning_item; planning_item 0..1-1 transaksi (via `transaksi_id`)
- kategori / rekening 1-N planning_item dan planning_template_item (RESTRICT: tidak bisa dihapus selama dipakai)

## 6. Perhitungan & Aturan Saldo
- Saldo **tidak disimpan** sebagai kolom, selalu dihitung:
  ```
  saldo = saldo_awal
        + SUM(jumlah) pemasukan ke rekening
        - SUM(jumlah) pengeluaran dari rekening
        - SUM(jumlah + biaya_admin) transfer keluar
        + SUM(jumlah) transfer masuk
  ```
  Alasan: tidak ada risiko saldo tersimpan beda dengan riwayat.
- Setiap create/update/delete transaksi dan edit saldo awal dijalankan di service dalam
  satu DB transaction:
  1. `SELECT ... FROM rekening WHERE id IN (...) ORDER BY id FOR UPDATE`
     (kunci semua rekening yang terdampak, termasuk rekening lama kalau rekening transaksi diganti;
     urut id supaya tidak deadlock)
  2. Tulis perubahan
  3. Hitung ulang saldo rekening terdampak
  4. Ada yang < 0 -> rollback, return `ErrSaldoTidakCukup{Rekening, Saldo}`; else commit
- Handler menerjemahkan `ErrSaldoTidakCukup` jadi 422 + pesan sesuai PRD.

### Heatmap tahunan (F16)
- Satu query sqlc: `SUM(jumlah)` pengeluaran `GROUP BY kategori_id, MONTH(tanggal)` untuk tahun itu,
  ditambah `SUM(biaya_admin)` transfer `GROUP BY MONTH(tanggal)`. Index `(jenis, tanggal)` sudah cukup.
- Service menyusun matriks kategori × 12 bulan: zero-fill, urut total, gabung "Lainnya" (> 15 baris),
  tandai #1 per bulan, hitung tingkat warna 1–5 (`ceil(nilai / max * 5)`, 0 kalau nilai 0), bulan > bulan berjalan = kosong.
- Dirender server sebagai `<table>` html/template, **bukan Chart.js** (tabel = tampilan aksesibel sekaligus).
  Tooltip pakai atribut `title` + teks tersembunyi untuk screen reader; tidak butuh JS tambahan.
- Reuse fungsi definisi "pengeluaran" dari F14 supaya angka F14 dan F16 selalu konsisten.

### Import transaksi (F15)
- Package `internal/importer`: generate template & parse .xlsx (excelize), hasilnya `[]BarisImport` + error per baris.
  Tidak menyentuh DB. Validasi bisnis (rekening ada, kategori, saldo) di service import.
- Upload: `ParseMultipartForm` dengan batas 5 MB, cek ekstensi + magic bytes ZIP (`PK\x03\x04`); tolak selain .xlsx.
  File dibaca dari memori, **tidak** disimpan ke disk.
- Preview disimpan di memori (map `import_id` acak 16 byte -> hasil parse + waktu), TTL 30 menit,
  dibersihkan background job; hilang kalau restart (user upload ulang). Cukup karena single instance.
- Simulasi saldo di preview: saldo sekarang per rekening + delta semua baris; rekening dengan saldo akhir < 0 ->
  baris pengeluaran rekening itu ditandai error.
- Commit: satu DB transaction: lock semua rekening terdampak (urut id, `FOR UPDATE`) -> buat kategori baru ->
  insert transaksi per baris lewat sqlc (lihat Keputusan) -> cek ulang saldo akhir -> rollback kalau ada < 0 (`ErrSaldoTidakCukup`) -> 422.
- Cek duplikat: satu query ke `transaksi` untuk rentang tanggal file, dicocokkan di Go.
- Label rekening di template = format yang sama dengan dropdown di form (`service.LabelRekening`: "BCA · Tabungan").

### Hapus transaksi massal (F18)
- Query sqlc: `CountTransaksiMassal`, `ListBulanTransaksi` (pilihan bulan), `DeleteTransaksiMassal` (rentang `[dari, sampai)`; "semua" = tanpa batas tanggal; `rekening_id` opsional cocok ke
  rekening asal atau tujuan seperti filter F7; semua parameter `narg`, NULL = tidak dibatasi).
- Service `Transaksi.HapusMassal(ctx, filter)`: satu DB transaction lewat `ubahSaldo` (lock semua rekening
  urut id `FOR UPDATE` -> DELETE -> cek saldo akhir >= 0 -> rollback kalau ada yang < 0). Return jumlah baris terhapus.
- `planning_item.transaksi_id` FK `ON DELETE SET NULL` sudah membuat item kembali belum tercentang; tidak perlu kode tambahan.
- Konfirmasi "HAPUS" dicek di handler (bukan cuma di browser).

### Analitik dashboard (F14)
- Tidak ada tabel baru. Semua agregasi query sqlc langsung dari `transaksi` (index `(jenis, tanggal)` sudah ada):
  - harian: `SUM(jumlah)` pemasukan & pengeluaran + `SUM(biaya_admin)` transfer, `GROUP BY tanggal` dalam rentang bulan
  - ranking: `SUM(jumlah) GROUP BY kategori_id` pengeluaran dalam bulan, `ORDER BY total DESC`
  - tren: `SUM(jumlah) GROUP BY` bulan untuk satu kategori, 12 bulan ke belakang
- Zero-fill tanggal/bulan kosong, penggabungan "Lainnya", dan persen dihitung di service (Go), bukan SQL.
- Data grafik dikirim di fragment sebagai `<script type="application/json" id="...">` (di-encode `json.Marshal`,
  aman di html/template), lalu `web/static/charts.js` (kecil, ditulis sendiri) membaca JSON itu dan
  membuat/menghancurkan instance Chart.js di event `htmx:load`. Tidak ada endpoint JSON terpisah.
- "Lihat tabel" dirender server dari data yang sama (`<details>`), jadi tabel tetap ada tanpa JS.

### Tambah kategori cepat (F13)
- Form transaksi/item ada di dalam `<form>`, jadi input kategori baru **tidak** boleh berupa `<form>` bersarang:
  pakai tombol `hx-post="/kategori/cepat"` + `hx-include` (input nama + hidden jenis) + `hx-target` ke wrapper `<select>`.
- Fragment `<select>` dipakai ulang oleh semua form (satu partial `kategori_select.html`) supaya respons F13 sama di semua tempat.
- Logic simpan memakai service kategori F8 yang sama (validasi unik per jenis tidak diduplikasi).

### Centang / uncheck planning (F10)
- Centang: satu DB transaction di service planning:
  lock item (`SELECT ... FOR UPDATE`, tolak kalau `transaksi_id` sudah terisi) -> panggil service transaksi
  untuk create pengeluaran/transfer (alur saldo di atas, dalam tx yang sama) -> set `planning_item.transaksi_id`.
  `ErrSaldoTidakCukup` -> rollback semua, 422.
- Uncheck: satu DB transaction: lock item -> hapus transaksi lewat service transaksi (alur saldo) ->
  `transaksi_id` otomatis NULL lewat FK.
- Service transaksi menerima `*sql.Tx` dari luar (atau pola `WithTx`) supaya bisa dipakai di tx planning.
- Ringkasan F11 dihitung on-the-fly dengan `SUM(nominal) GROUP BY grup` per **section bulanan**; ringkasan event
  `SUM(nominal) GROUP BY section_id`; persen dihitung di Go
  (integer math, dibulatkan 1 desimal saat format).

### Multi-template & event (F17)
- Migration data: untuk tiap `planning` lama buat satu `planning_section` tipe bulanan (nama "Bulanan",
  pemasukan = `planning.pemasukan`), pindahkan `planning_item.planning_id` -> `section_id`, lalu drop `planning.pemasukan`
  dan `planning_item.planning_id`. Semua template lama jadi tipe `bulanan`. Satu migration goose, bisa di-rollback.
- Buat planning `sumber=default|template`: buat planning + section bulanan, lalu "terapkan template bulanan" (fungsi yang sama dengan F17 terapkan).
- `sumber=bulan_lalu`: salin section bulanan bulan sebelumnya (baris pemasukan + item, termasuk `template_id`-nya) dan baris
  `planning_template_terapan`-nya, tanpa section event. Semua dalam satu DB transaction.
- Lepas template bulanan: lock section, tolak kalau ada item `template_id = X` yang `transaksi_id IS NOT NULL`,
  DELETE item dan `planning_pemasukan` dengan `template_id = X` di section itu, hapus baris `planning_template_terapan`.
- Lepas template event / hapus event: DELETE section (item cascade), dengan cek item tercentang yang sama.
- Validasi aturan item (grup wajib di bulanan / NULL di event; jenis pengeluaran atau transfer di keduanya) di service, dipakai bersama oleh form item planning & template.

### Backup & restore (F25)
- Container app distroless (tanpa `mysqldump`), jadi dump ditulis sendiri di Go (`internal/backup`), di-stream lewat `gzip.Writer` ke response.
- Snapshot: satu transaction REPEATABLE READ read-only (`BeginTx`) untuk semua SELECT (snapshot InnoDB dari SELECT pertama).
- Format file (versi 2; versi 1 = sebelum struktur tabel dikecualikan ikut ditulis):
  - header komentar: `-- keuangan-backup format=2 schema=<goose version> dibuat=<RFC3339>`
  - `SET FOREIGN_KEY_CHECKS=0;`, lalu per tabel: `DROP TABLE IF EXISTS`, `CREATE TABLE` (dari `SHOW CREATE TABLE`),
    ``INSERT INTO `t` (`kolom`, ...) VALUES (...),(...);`` per batch 500 baris; termasuk `goose_db_version`
  - lalu tabel `backup.Dikecualikan` (`sessions`, `akun`): hanya `CREATE TABLE IF NOT EXISTS`, tanpa DROP dan data
  - penutup `SET FOREIGN_KEY_CHECKS=1;` + `-- keuangan-backup selesai baris=<total>` (deteksi file terpotong)
  - Nilai: NULL, angka, string di-escape (`\\`, `\'`, `\n`, `\r`, `\0`, `\Z`); DATETIME/DATE sebagai string. Kolom GENERATED tidak di-dump.
- Restore di aplikasi **tidak mengeksekusi SQL dari file**:
  - parser ketat (`internal/backup`): header wajib + format 1 + schema == versi goose saat ini + penutup ada;
    baris DDL/SET dilewati; hanya `INSERT INTO` untuk tabel di whitelist dengan kolom yang persis sama dengan skema sekarang
    (dibandingkan dengan `information_schema.COLUMNS`); token nilai di-lexer sendiri, lalu dimasukkan sebagai parameter `?`.
  - Statement lain / tabel / kolom tak dikenal / sintaks rusak -> file ditolak (422), data tidak disentuh.
  - Batas: upload 20 MB (`MaxBytesReader` khusus route ini, seperti import F15), hasil ekstrak dibatasi 200 MB (`io.LimitReader`, anti gzip bomb).
- Hasil parse disimpan di memori (map `restore_id` -> data + waktu, kedaluwarsa 30 menit, maks 1 entri; pola sama dengan preview import F15).
- Eksekusi: satu DB transaction, `SET FOREIGN_KEY_CHECKS=0` di sesi koneksi itu, `DELETE` semua tabel whitelist,
  INSERT batch, `SET FOREIGN_KEY_CHECKS=1`, commit. Tanpa DDL supaya tetap atomik (DDL MySQL auto-commit). `sessions` dan `akun` tidak disentuh.
  Setelah commit, cek invarian saldo (semua rekening >= 0) hanya dicatat di log sebagai warning (data backup dianggap sumber kebenaran).
- Timeout: `ReadTimeout`/`WriteTimeout` server 30s tidak cukup untuk file besar -> handler download, periksa (upload), dan restore
  memperpanjang deadline pakai `http.ResponseController` (5 menit). Download gagal di tengah -> koneksi diputus (`http.ErrAbortHandler`)
  supaya browser menandai gagal; file yang sempat tersimpan tanpa penutup ditolak saat restore.
- README: cara restore manual tetap (`gunzip -c file.sql.gz | mysql ...`); auto-migrate saat start membawa backup versi lama ke skema terbaru.

### Profil & reset password (F28)
- Service auth membaca akun dari DB di tiap login (`SELECT ... WHERE id = 1`), tidak di-cache, jadi perubahan langsung berlaku.
  Username tetap dibandingkan `subtle.ConstantTimeCompare`; bcrypt cost sama dengan `hash-password`.
- Ganti username/password: satu DB transaction: `SELECT ... FOR UPDATE` akun -> (username saja) verifikasi password sekarang;
  (password) tolak kalau `bcrypt.CompareHashAndPassword` dengan password baru cocok -> UPDATE ->
  `DELETE FROM sessions WHERE token_hash <> ?` (hash sesi saat ini). Validasi panjang password pakai `len([]byte(pw))` (bcrypt maks 72 byte).
- POST `/profil/*` didaftarkan ke limiter ketat yang sama dengan POST /login.
- Subcommand `reset-password` di `cmd/keuangan` (pola `hash-password`): konek DB pakai `DATABASE_DSN`, generate password acak
  20 karakter (huruf + angka, `crypto/rand`), UPDATE akun (atau INSERT kalau belum ada, wajib `--username` saat itu), `DELETE FROM sessions`,
  cetak password ke stdout. Jalan di container: `docker compose exec app /keuangan reset-password [--username x]`.
- Backup F25: data `akun` dan `sessions` tidak di-dump dan restore aplikasi tidak menyentuhnya. Struktur keduanya tetap ditulis sebagai
  `CREATE TABLE IF NOT EXISTS` (tanpa DROP, tanpa data), supaya restore manual ke DB kosong tetap punya tabelnya
  (goose_db_version di dump sudah menandai migration-nya terpasang); akun lalu di-seed dari env saat app start.
  `backup.Tabel` + `backup.Dikecualikan` = semua tabel DB (dicek `TestTabelLengkap`), jadi tabel baru tidak bisa terlewat.

### Penyesuaian saldo (F26)
- Service `Transaksi.SesuaikanSaldo(ctx, rekeningID, saldoSebenarnya, catatan)`: satu DB transaction lewat alur saldo yang sama
  (lock rekening `FOR UPDATE` -> hitung saldo -> selisih -> kategori "Penyesuaian saldo" jenis yang cocok: cari, kalau tidak ada INSERT
  -> INSERT transaksi tanggal hari ini (zona `Asia/Jakarta`) -> cek saldo >= 0). Selisih 0 -> `ValidationError`.
- Endpoint preview selisih hanya membaca saldo (tanpa lock); angka final selalu dari perhitungan di dalam transaction.

### Cari teks riwayat (F27)
- Query sqlc riwayat & count ditambah `AND (sqlc.narg('q') IS NULL OR catatan LIKE sqlc.narg('q') ESCAPE '\\')`;
  service escape `\`, `%`, `_` lalu membungkus dengan `%…%` sebelum dikirim (bukan `CONCAT` di SQL: sqlc tidak bisa menebak tipe
  parameter di dalam `CONCAT` dan menghasilkan `interface{}`). Collation tabel (`utf8mb4_0900_ai_ci`) sudah case-insensitive.
- Tanpa index fulltext: `LIKE '%x%'` scan 10k baris masih < 500ms (NFR). Kalau nanti lambat, baru pertimbangkan FULLTEXT.
- Input: `hx-get="/transaksi" hx-trigger="input changed delay:300ms, search" hx-include` filter lain, `hx-push-url="true"`.

### Shortcut transaksi di bubble (F24)
- Pakai ulang `GET /transaksi/new?jenis=` dan `POST /transaksi`; tidak ada route baru.
- Form tambah saat ini `hx-target="#transaksi-list"`, yang hanya ada di halaman Transaksi (htmx 2 membatalkan request kalau target
  tidak ditemukan). Dari bubble: request GET form membawa `asal=alat`; form merender hidden `asal=alat` + `hx-swap="none"` (tanpa target list).
- `POST /transaksi` dengan `asal=alat` dan sukses: `suksesModal` (tutup modal + toast) tanpa body; tambah `HX-Refresh: true` kalau
  path dari header `HX-Current-URL` adalah `/`, `/transaksi`, `/rekening`, atau `/kategori` (cek path saja, abaikan host/query).
  Error 422 tetap ke `#pesan-form` seperti sekarang.
- `alat.js`: item menu memanggil `htmx.ajax("GET", "/transaksi/new?jenis=…&asal=alat", {target: "#modal-isi"})`, jadi alur buka modal
  di layout (`htmx:afterSwap` -> `showModal()`) tetap dipakai. Shortcut transaksi nonaktif kalau `dialog:modal` sudah ada.

### Planning belanja (F23)
- Fitur terpisah dari planning bulanan: package/handler/service `belanja` sendiri, tidak menyentuh tabel planning dan tidak memakai alur saldo.
- Validasi link di service: `url.Parse`, scheme `http`/`https`, host tidak kosong. Di template dirender `href` dari nilai tersimpan
  (html/template tetap escape) dengan `target="_blank" rel="noopener noreferrer nofollow"`; teks link = host tanpa `www.`. Server tidak pernah fetch URL (tanpa risiko SSRF).
- Ringkasan dihitung dari satu query agregat per plan (`SUM(harga*jumlah)` total, per prioritas, dan yang `dibeli`); sisa/peringatan/info di fungsi murni Go (bisa dites tanpa DB).
- Partial bar F20 (`planning_bar.html`) dipakai ulang untuk "Budget vs Belanja" kalau bentuk datanya cocok; kalau tidak, ekstrak jadi partial umum.
- Plan diarsip: service menolak semua perubahan barang (`ValidationError` "Plan diarsip, kembalikan dulu untuk mengubah"), UI menyembunyikan tombol aksi.

### Bubble alat cepat + kalkulator (F22)
- Murni client-side: tidak ada route, tabel, atau query baru. Markup di `layout.html` (hanya kalau login),
  logika di `web/static/alat.js` (vanilla JS, ditulis sendiri, di-embed, `defer`). Tanpa dependency baru.
- Hitungan tanpa `eval`/`new Function`: tokenizer + evaluasi 2 tingkat presedensi. Pakai `Number` JS
  (batas 15 digit < 2^53), hasil "Pakai" dibulatkan `Math.round` ke Rupiah utuh. Aturan int64 tetap berlaku di Go/DB; nilai dari kalkulator
  masuk lewat form biasa jadi divalidasi server seperti input manual.
- Jendela kalkulator **bukan** `<dialog>` (handler `tutupModal` di layout menutup semua `dialog[open]`): pakai `<div role="dialog" aria-modal="false">`.
- Modal form dibuka dengan `showModal()`, yang membuat elemen di luar `<dialog>` jadi inert. Saat ada modal terbuka, pindahkan
  bubble + kalkulator ke dalam dialog aktif (`appendChild`, posisi `fixed` tetap relatif viewport), kembalikan ke `<body>` saat dialog `close`.
  Event `cancel` (Esc) dan klik backdrop tidak boleh menutup kalkulator.
- Input target "Pakai": semua input uang diberi atribut `data-uang`; `focusin` menyimpan referensi input terakhir. Isi lewat `input.value = n`
  lalu `dispatchEvent(new Event("input", {bubbles: true}))`.
- State: `sessionStorage` (`alat.kalkulator`: terbuka, ekspresi, hasil, posisi jendela) supaya bertahan pindah halaman;
  `localStorage` (`alat.bubble`: sisi kiri/kanan + posisi vertikal dalam persen viewport). Semua akses dibungkus try/catch; tanpa storage tetap jalan (hanya tidak diingat).
- Drag pakai Pointer Events + `setPointerCapture`; posisi di-clamp ke viewport (dan di atas bottom nav di HP) saat drag dan saat `resize`.

### Rincian pemasukan planning (F19)
- Migration goose (satu file, bisa di-rollback): buat `planning_pemasukan` & `planning_template_pemasukan`;
  tiap section/template dengan `pemasukan > 0` -> satu baris "Pemasukan" (`template_id` NULL); drop kolom `pemasukan`
  di `planning_section` & `planning_template`, dan `pemasukan_ditambahkan` di `planning_template_terapan`.
  Down: kembalikan kolom = `SUM(nominal)` per section/template.
- Konsekuensi data lama: baris hasil migration dianggap manual, jadi lepas template yang diterapkan sebelum F19 tidak mengurangi pemasukan (user hapus barisnya manual).
- Terapkan template = INSERT ... SELECT dari `planning_template_pemasukan` dengan `template_id` terisi; duplikat template/bulan lalu menyalin baris apa adanya.
- Ringkasan memakai `SUM(nominal) GROUP BY section_id` (query sqlc), menggantikan kolom `pemasukan`. Fungsi murni `hitungRingkasan` tetap.
- Form baris pemasukan satu partial dipakai bersama planning & template (pola sama dengan form item).

### Grafik planning (F20)
- Chart.js yang sudah ada (`web/static/charts.js`), pola F14: data JSON di `<script type="application/json">` di dalam partial ringkasan.
- Donut di partial ringkasan section bulanan (`planning_section_ringkasan.html`) menggantikan stacked bar; bar "Pemasukan vs Rencana" di `planning_ringkasan.html`.
  Partial yang sama dipakai di detail template (data dari template).
- Update live lewat respons `hx-swap-oob` yang sudah ada; `charts.js` menghancurkan instance lama sebelum bikin baru
  (pastikan event `htmx:load` juga jalan untuk elemen hasil oob swap, kalau tidak pakai `htmx:afterSettle`).
- Segmen donut & lebar bar dihitung di Go (integer), JS hanya render.

### Surplus/minus bulanan (F21)
- Tidak ada tabel baru. Query sqlc: `SUM` pemasukan, pengeluaran, dan `biaya_admin` transfer `GROUP BY` bulan untuk rentang 12 bulan
  (bisa memakai ulang query tren F14 kalau bentuknya cocok). Zero-fill, selisih, hitung bulan minus di service.
- Dirender di fragment `/analitik` (ikut pemilih bulan F14), Chart.js bar dengan sumbu Y mulai dari nilai negatif terkecil (garis 0 tebal).

## 7. Auth
- Single user, akun di tabel `akun` (F28). Saat start: kalau tabel kosong, isi dari `APP_USERNAME` + `APP_PASSWORD_HASH`
  (gagal start kalau kosong); kalau sudah ada, env var diabaikan.
- Login sukses: buat token acak 32 byte, simpan SHA-256-nya di `sessions`, kirim token
  lewat cookie `session` (HttpOnly, SameSite=Lax, Secure kalau `APP_ENV=prod`).
- Middleware auth: semua route kecuali `/login`, `/healthz`, `/static/*` wajib sesi valid.
  Request htmx tanpa sesi dibalas header `HX-Redirect: /login`.
- Lockout login (di memori, reset kalau restart; cukup karena single instance):
  - per IP: 5x gagal berturut-turut -> IP itu dikunci 1 jam; login sukses me-reset counter IP itu
  - global: 100 gagal dari semua IP dalam jendela 1 jam -> semua login dikunci 1 jam (jaring pengaman brute force
    terdistribusi; event di-log level WARN)
  - Selama terkunci, password tidak diverifikasi sama sekali (bcrypt tidak dijalankan).
- Session expired dibersihkan saat start dan tiap 1 jam (lihat Background Job).
- CSRF: `http.CrossOriginProtection` membungkus semua handler non-GET.

## 7a. Rate Limit & Hardening HTTP
Implementasi sendiri di `internal/middleware/ratelimit.go` (token bucket per key, `map` + `sync.Mutex`),
tanpa dependency baru.

| Lingkup | Key | Batas | Respons |
|---------|-----|-------|---------|
| Semua route kecuali `/static/*`, `/healthz` | IP | 10 req/detik, burst 40 | 429 + `Retry-After` |
| `POST /login`, `POST /profil/username`, `POST /profil/password` | IP (satu bucket bersama) | 5 req/menit, burst 5 | 429 + `Retry-After`, fragment error untuk htmx |
| Lockout login | IP + global | lihat bagian Auth | 429 + pesan "Login dikunci sampai HH:MM" |

- IP klien: `r.RemoteAddr`. Header `X-Forwarded-For` hanya dipakai kalau `r.RemoteAddr` ada di `TRUSTED_PROXIES`
  (ambil IP paling kanan yang bukan proxy tepercaya). Default kosong = header diabaikan, supaya IP tidak bisa dipalsukan.
- IPv6 di-key per prefix /64 supaya satu klien tidak bisa ganti-ganti alamat.
- Memori: entri yang idle > 15 menit dihapus oleh background job; maksimal 10.000 entri, kalau penuh entri tertua dibuang.
- Respons 429: status + header `Retry-After` (detik). Request htmx dapat fragment `partials/error.html`.
- Log: setiap 429 di-log (IP, method, path, lingkup) level WARN, maksimal 1 log per IP per menit supaya log tidak banjir.
  Tidak pernah log body/form/cookie.

Hardening `http.Server` dan request:
| Setting | Nilai |
|---------|-------|
| ReadHeaderTimeout | 10s |
| ReadTimeout | 30s |
| WriteTimeout | 30s |
| IdleTimeout | 120s |
| MaxHeaderBytes | 64 KB |
| Body request | `http.MaxBytesReader` 1 MB di middleware (semua form kecil); khusus `POST /transaksi/import` 5 MB + 64 KB header multipart (file > 5 MB ditolak handler dengan pesan 422) dan `POST /backup/restore` 20 MB + 64 KB; lebih -> 413 |

## 8. Background Job
- **Cleanup sesi**: goroutine + `time.Ticker` tiap 1 jam, hapus `sessions` yang expired.
- **Cleanup rate limiter**: goroutine + `time.Ticker` tiap 5 menit, hapus entri limiter & lockout yang sudah idle/kedaluwarsa,
  preview import F15 dan hasil periksa restore F25 yang lewat 30 menit.
  Berhenti saat graceful shutdown (pakai context).

## 9. Config
| Env var | Default | Keterangan |
|---------|---------|------------|
| APP_ENV | dev | `dev` / `prod` |
| APP_ADDR | :8080 | listen address |
| DATABASE_DSN | - | wajib, format go-sql-driver: `user:pass@tcp(mysql:3306)/keuangan?parseTime=true&loc=Asia%2FJakarta` |
| APP_USERNAME | - | wajib hanya saat start pertama (tabel `akun` kosong), setelah itu diabaikan |
| APP_PASSWORD_HASH | - | idem, bcrypt hash |
| SESSION_TTL | 168h | lama sesi |
| TRUSTED_PROXIES | (kosong) | daftar IP/CIDR reverse proxy dipisah koma; kosong = `X-Forwarded-For` diabaikan |
| TZ | Asia/Jakarta | default tanggal transaksi = hari ini |

`.env` tidak di-commit; contoh ada di `.env.example`.
Generate hash: subcommand `keuangan hash-password` (baca password dari stdin, cetak bcrypt hash).

## 10. Lingkungan & Deploy
- **docker-compose.yml**:
  - `mysql`: image `mysql:9.7`, volume `mysql-data`, healthcheck `mysqladmin ping`
  - `app`: build dari Dockerfile, `depends_on: mysql (service_healthy)`, `env_file: .env`, port 8080
- **Dockerfile**: multi-stage, build `CGO_ENABLED=0`, final image distroless static, user non-root.
- Migration dijalankan otomatis oleh app saat start (goose, file di-embed).
- Asset (`web/templates`, `web/static`, `migrations`) di-embed pakai `embed`, jadi image cukup satu binary.
- Logging: slog JSON ke stdout (dibaca `docker compose logs`).
- Graceful shutdown: tangkap SIGTERM, `server.Shutdown` timeout 10 detik, tutup DB.
- Backup: download/restore dari aplikasi (F25) atau `mysqldump` dari container mysql (README).
- Dev: `make dev` -> `docker compose up mysql` + `go run ./cmd/keuangan` di host.

## 11. Testing
- **Unit test service**: aturan saldo (semua kasus di PRD "Aturan saldo"), validasi input.
- **Integration test repository/service**: MySQL asli dari `docker compose` (bukan mock),
  tiap test pakai transaction yang di-rollback.
- **Template render test**: render setiap page & partial dengan data contoh, harus tanpa error
  (menutup kelemahan html/template yang error-nya baru muncul saat runtime).
- **Handler test**: `httptest` untuk auth redirect, status 422, respons fragment vs full page.

## 12. Keputusan (ADR singkat)
| Tanggal | Keputusan | Alasan |
|---------|-----------|--------|
| 2026-11-27 | html/template, bukan templ | User terbiasa HTML, tanpa build step; risiko runtime error ditutup template render test |
| 2026-11-27 | ~~Pico.css, bukan Tailwind~~ (diganti, lihat bawah) | Mudah untuk pemula, cukup untuk UI form/tabel/kartu |
| 2026-11-27 | Ganti Pico.css ke Tailwind CSS v4 | Pico default kurang bagus; design.md (sidebar, kartu saldo, bottom nav) butuh kontrol penuh |
| 2026-11-27 | Tailwind standalone CLI, versi di-pin di Makefile; `web/static/app.css` di-commit | Tanpa Node; `go build`/`go test`/Docker tetap jalan tanpa Tailwind CLI |
| 2026-11-27 | Docker compose | Setup dev dan prod sama |
| 2026-11-27 | Saldo dihitung, bukan disimpan | Tidak ada drift antara saldo dan riwayat; 10k transaksi masih cepat dengan index |
| 2026-11-27 | Satu tabel `transaksi` untuk 3 jenis | Riwayat + filter cukup satu query |
| 2026-11-27 | Sesi di MySQL, rate limit di memori | Sesi tahan restart; rate limit cukup single instance |
| 2026-11-27 | CSRF pakai `http.CrossOriginProtection` stdlib | Tanpa dependency tambahan |
| 2026-11-27 | MySQL 9.7 LTS, bukan 26.x innovation | Data keuangan butuh support panjang |
| 2026-12-12 | Commit import F15 punya batas performa sendiri (2.000 baris < 3 detik), tidak ikut "halaman < 500ms" | Aksi massal, bukan halaman; 2.000 INSERT satu per satu dalam satu transaksi ~0,6–1 detik. Insert batch butuh query di luar sqlc, tidak sebanding |
| 2026-12-12 | Batas ukuran file upload (import 5 MB, restore 20 MB) dicek di browser lewat `data-maks-byte` + `setCustomValidity`; 413 middleware tetap teks biasa | Go menutup koneksi kalau sisa body yang belum dibaca > 256 KB, jadi browser dapat koneksi putus (htmx `sendError`), bukan 413; pesan hanya bisa tampil kalau dicegah sebelum terkirim |
| 2026-12-12 | Fragmen 429 dari form yang punya `[data-pesan-error]` diarahkan ke slot itu lewat `htmx:beforeSwap` di layout | Form yang swap `outerHTML` dirinya sendiri (Profil) hilang kalau fragmen error menggantikan target |
| 2026-12-12 | F28: logika reset password di `service.Auth.ResetPassword` (subcommand cuma parse flag, konek DB, cetak); password ke stdout satu baris, keterangan ke stderr | Bisa dites dengan DB test yang di-rollback; stdout bisa dipipe tanpa teks lain |
| 2026-12-12 | F28: POST `/profil/*` berbagi bucket limiter dengan POST /login | Semua jalur verifikasi password dibatasi bersama 5/menit per IP, tidak bisa dipakai bergantian untuk menebak |
| 2026-12-12 | F25 (D7o): struktur `sessions` juga ditulis `CREATE TABLE IF NOT EXISTS` (bukan hanya `akun`); format file naik ke 2 | File format 1 tidak memuat `sessions`, jadi restore manual ke DB kosong gagal start (migration sudah tercatat, tabel tidak ada). Format naik supaya file lama ditolak "versi berbeda", bukan error baris; cara restore manual file lama dicatat di README |
| 2026-12-12 | F25: snapshot dump pakai `BeginTx(RepeatableRead, ReadOnly)`, bukan `START TRANSACTION WITH CONSISTENT SNAPSHOT` literal | `database/sql` tidak bisa memulai transaction lewat statement sendiri; snapshot InnoDB terbentuk di SELECT pertama dan dipakai semua SELECT berikutnya di transaction yang sama |
| 2026-12-12 | F25: parser restore hanya menerima urutan persis hasil Dump (header, SET, per tabel DROP/CREATE/INSERT, penutup); isi CREATE dilewati, tidak pernah dijalankan; `goose_db_version` ikut di-dump (untuk restore manual) tapi tidak ditulis restore aplikasi | Bentuk ketat = celah lebih sedikit; versi migration sudah dicek sama |
| 2026-12-12 | F25: hasil restore tampil di section `#restore` (bukan `HX-Refresh` + toast); restore gagal (DB error) dibalas 422 + pesan | Pesan "Restore selesai" harus tetap terlihat (refresh menghapus toast); 5xx tidak di-swap htmx |
| 2026-12-12 | F25: upload restore memperpanjang read & write deadline 5 menit | Upload 20 MB di koneksi lambat dan parse 200 MB bisa lewat ReadTimeout/WriteTimeout 30s |
| 2026-12-12 | F25: integration test backup/restore pakai DB terpisah `keuangan_backup` (`TEST_BACKUP_DSN`) | Restore mengosongkan tabel, tidak bisa di transaction test yang di-rollback; terpisah dari `keuangan_migrasi` karena package test jalan paralel |
| 2026-12-12 | F28: ganti password tanpa password sekarang (ganti username tetap wajib) | Keputusan user. Risiko: siapa pun yang pegang sesi aktif (device tertinggal login) bisa ganti password; diterima karena single user |
| 2026-12-12 | F28: akun pindah dari env var ke tabel `akun` (seed dari env saat kosong); reset lewat subcommand yang mencetak password acak | Ganti username/password dari UI; reset hanya dengan akses server, tanpa mekanisme email; password acak tidak masuk shell history |
| 2026-12-11 | F25: backup .sql.gz ditulis Go; restore di aplikasi lewat parser INSERT ketat + parameter, bukan eksekusi SQL; schema harus sama | Container distroless tanpa mysqldump; menjalankan SQL dari file upload = eksekusi SQL bebas; DDL tidak atomik di MySQL |
| 2026-12-12 | F26: endpoint sesuaikan saldo di `rekeningHandler` (dapat `TransaksiService` untuk `SesuaikanSaldo`, `RekeningService.Saldo` untuk preview); respons preview ikut mengganti tombol Simpan lewat `hx-swap-oob` (nonaktif kalau selisih 0) | Modal & fallback full page ada di halaman Rekening; tombol harus ikut status selisih tanpa JS tambahan |
| 2026-12-11 | F26: penyesuaian = pemasukan/pengeluaran biasa kategori "Penyesuaian saldo", ikut analitik | Keputusan user; selisih biasanya uang yang memang terpakai/masuk tapi lupa dicatat |
| 2026-12-11 | F27: cari catatan pakai LIKE + escape, tanpa FULLTEXT | Data kecil (target 10k transaksi); FULLTEXT tidak cocok untuk pencarian sebagian kata |
| 2026-12-11 | F24: shortcut transaksi pakai form & route transaksi yang ada, ditandai `asal=alat`; refresh halaman hanya untuk Dashboard/Transaksi/Rekening/Kategori | Tidak menduplikasi form/validasi; target list hanya ada di halaman Transaksi, halaman lain cukup toast |
| 2026-12-08 | F23: kembalikan plan dari arsip = `POST /belanja/{id}/kembalikan`, bukan `DELETE /belanja/{id}/arsip` | `DELETE /belanja/{id}/arsip` bentrok dengan `DELETE /belanja/item/{id}` di `net/http` mux (path `/belanja/item/arsip` ambigu, panic saat register) |
| 2026-12-08 | F23: grup Wajib/Opsional kosong dan empty state "Belum ada barang" disembunyikan lewat CSS `:has()`; hanya edit yang memindah prioritas memakai `HX-Refresh` | Tambah/hapus barang cukup swap baris + ringkasan OOB tanpa render ulang daftar |
| 2026-12-08 | F23: planning belanja tabel sendiri (`belanja_plan`, `belanja_item`), tanpa relasi transaksi | Plan belanja tidak terikat bulan; status dibeli cukup flag sesuai keputusan user, jadi tidak perlu alur saldo |
| 2026-12-07 | Item event (planning & template) boleh jenis transfer, bukan cuma pengeluaran | Permintaan user; dana event bisa dipindah ke rekening lain (mis. tabungan THR). Cukup validasi service, CHECK DB sudah mengizinkan |
| 2026-12-06 | F22: bubble + kalkulator client-side (`alat.js`), state di sessionStorage/localStorage, dipindah ke dalam `<dialog>` aktif saat modal terbuka | Tidak ada data yang perlu disimpan server; `showModal()` membuat elemen luar inert, jadi kalkulator harus ikut masuk top layer dialog |
| 2026-12-07 | F22: "Pakai" menjalankan `=` dulu lalu mengisi hasil; persen langsung dikonversi saat ditekan (token simpan teks "10%" + ketikan asal untuk ⌫); `#alat` hanya pindah ke `dialog:modal` (dialog fallback non-JS dengan atribut `open` tidak inert); posisi default bubble dihitung dari `bottom` area toast | Hasil yang masuk ke input selalu sama dengan yang tampil; evaluasi akhir cukup × ÷ lalu + − tanpa aturan persen; tidak ada angka posisi hardcode per breakpoint |
| 2026-12-04 | F19: pemasukan planning/template jadi tabel baris (nama + nominal), kolom `pemasukan` di-drop | User mau merinci sumber pemasukan; jejak `template_id` per baris bikin lepas template tepat tanpa `pemasukan_ditambahkan` |
| 2026-12-04 | F20: donut Chart.js untuk L/P/S/Sisa menggantikan stacked bar | User minta grafik yang jelas; 4 bagian dari satu total cocok untuk donut |
| 2026-12-04 | F21: surplus/minus dari transaksi realisasi, 12 bulan berakhir di bulan terpilih | Konsisten dengan pemilih bulan F14 |
| 2026-12-04 | F19: kolom `pemasukan` di row section/template dihitung subquery `SUM(nominal)` di query sqlc (Get/List section & template) | Kode ringkasan F11/F17 tetap memakai `Section.Pemasukan`; tidak ada query tambahan per section |
| 2026-12-04 | F19: respons tambah/edit/hapus baris pemasukan = seluruh blok pemasukan (outerHTML) + ringkasan bulan & section OOB; template cukup bloknya | Total di header blok ikut ter-update tanpa OOB tambahan; daftar pendek |
| 2026-12-04 | F20: segmen grafik = `SegmenGrafik` (permil dari Go) di `RingkasanPlanning.Donut/Bar`; partial `planning_donut.html` & `planning_bar.html` dipakai planning dan template; teks tengah donut HTML di atas canvas | JS hanya render; angka & persen bisa dites di Go dan tetap terbaca tanpa JS |
| 2026-12-04 | F20: detail template punya kartu `template_ringkasan.html`; respons aksi item/pemasukan template ikut kirim kartu itu lewat `hx-swap-oob` (`template_respons.html`) | Grafik template ter-update tanpa reload, pola sama dengan planning |
| 2026-12-04 | F21: kartu surplus/minus (`analitik_surplus.html`, query `AnalitikSurplusBulanan`) tetap tampil walau bulan terpilih tidak punya transaksi; format bertanda (+/−) lewat template func `bertanda` | Rentang 12 bulan bisa berisi data walau bulan terpilih kosong |
| 2026-11-29 | F17: section planning (1 bulanan + n event), pemasukan per section, jejak template di section/item | Satu bulan bisa pakai template bulanan + event; event tanpa grup L/P/S; lepas template tetap benar |
| 2026-11-29 | F17: duplikat dari bulan lalu hanya section bulanan | Event (Lebaran dll) biasanya tidak berulang tiap bulan |
| 2026-11-28 | F16 heatmap dirender sebagai tabel HTML, bukan Chart.js | Banyak kategori × 12 bulan lebih terbaca sebagai heatmap; tabel sekaligus jadi tampilan aksesibel |
| 2026-11-28 | Import pakai .xlsx + excelize, preview di memori, all-or-nothing | User minta Excel; preview tanpa tabel staging; tidak ada import setengah jadi |
| 2026-11-28 | Rate limit per IP ditulis sendiri (token bucket), lockout login per IP + global | Tanpa dependency baru; lockout global lama bisa dipakai orang lain untuk mengunci pemilik akun |
| 2026-11-28 | Chart.js di-embed untuk F14, data via JSON di fragment | Tooltip/hover siap pakai; tetap pola htmx fragment, tanpa API JSON terpisah |
| 2026-11-28 | Status centang planning = `transaksi_id` FK ON DELETE SET NULL | Hapus/edit transaksi di riwayat otomatis sinkron tanpa kode tambahan |
| 2026-11-28 | Template planning tabel terpisah (bisa banyak, bernama), salin = copy independen | Ubah/hapus template tidak merusak history planning |
| 2026-11-27 | htmx 2.0.x, bukan 4.x | Lebih matang dan dokumentasi banyak; 4.x major baru dengan default berubah |
| 2026-11-27 | Versi persis dependency di-pin di go.mod saat implementasi | Dokumen cukup major version |
| 2026-11-27 | File `embed.go` di `web/` dan `migrations/` (package `web`, `migrations`) | `go:embed` tidak bisa pakai path `..`, jadi embed harus di folder asset itu sendiri |
| 2026-11-27 | `DATABASE_DSN` di `.env` pakai host `127.0.0.1` (untuk `make dev`); `docker-compose.yml` override DSN app ke host `mysql` dari `MYSQL_*` | Satu `.env` untuk dev di host dan full stack di compose |
| 2026-11-27 | Nilai `.env` yang mengandung `$`, `(`, `&` (bcrypt hash, DSN) wajib dikutip tunggal | Aman di-source shell (`make dev`) dan dibaca literal oleh compose |
| 2026-11-27 | Renderer template di `web/render.go`: satu set per page (layout + partials + page), set partials terpisah untuk htmx; output di-buffer dulu | Error template tidak menghasilkan respons setengah jadi |
| 2026-11-27 | `htmx-config` `responseHandling` di layout ikut swap status 422 | htmx 2 default tidak swap 4xx, padahal error validasi dikirim sebagai 422 |
| 2026-11-27 | Waktu sesi (`expires_at`, `created_at`) dikirim dari Go, bukan `NOW()` MySQL | Timezone container MySQL (UTC) beda dengan app (Asia/Jakarta) |
| 2026-11-27 | Integration test pakai env `TEST_DATABASE_DSN` (diisi `make test` dari `.env`); tanpa env itu test DB di-skip | `make test` jalan dengan MySQL compose, `go test` biasa tetap bisa tanpa DB |
| 2026-11-27 | Transaction service lewat `service.TxFunc` (prod: `BeginTx`; test: `SAVEPOINT` di dalam tx test) | Service buka transaction sendiri, test tetap di tx yang di-rollback dan rollback aturan saldo ikut teruji |
| 2026-11-27 | Aturan saldo dipusatkan di `service.ubahSaldo(ids, tulis)`; `ErrSaldoTidakCukup.Saldo` = saldo sebelum operasi | Satu alur untuk edit saldo awal dan transaksi (F4-F6); pesan menyebut saldo yang berlaku setelah rollback |
| 2026-11-27 | Error 422 htmx dikirim dengan `HX-Retarget` + `HX-Reswap: innerHTML` ke area pesan (`#pesan-form` / `#pesan`); sukses simpan pakai `hx-swap-oob` untuk menutup form | Target sukses (baris tabel) beda dengan target error (area pesan) |
| 2026-11-27 | Input uang di form: angka bulat polos (`type="number"`), tanpa titik ribuan | Tidak ambigu dengan desimal; format Rupiah hanya untuk tampilan |
| 2026-11-27 | Keunikan kategori dijaga `UNIQUE (jenis, nama)` di DB; error MySQL 1062 diterjemahkan jadi `ValidationError` | Tanpa race cek-lalu-insert; collation default case-insensitive jadi "Gaji" = "gaji" |
| 2026-11-27 | Create kategori: baris baru diarahkan ke tabel jenisnya lewat `HX-Retarget: #kategori-list-{jenis}` | Target baru diketahui setelah submit (jenis dipilih di form) |
| 2026-11-27 | Transaction service pakai isolation READ COMMITTED | Di REPEATABLE READ snapshot diambil di read pertama; SELECT biasa sebelum lock `FOR UPDATE` bisa bikin saldo dihitung dari data basi. Diuji: 10 pengeluaran paralel ke saldo 100rb -> tepat 3 sukses |
| 2026-11-27 | Edit transaksi tidak mengubah jenis; rekening lama + baru ikut dikunci & dicek | Memindah pemasukan ke rekening lain bisa bikin rekening lama minus |
| 2026-11-27 | Sebelum F7, `GET /transaksi` menampilkan 20 transaksi terbaru tanpa filter/paginasi | Butuh tempat edit/hapus untuk F4/F5; F7 menambah filter & paginasi di halaman yang sama |
| 2026-11-27 | Rekening terdampak transaksi = asal/tujuan lama + asal/tujuan baru (`idsTerdampak`), dikunci urut id lewat `ubahSaldo` | Edit transfer bisa ganti asal & tujuan sekaligus (sampai 4 rekening). Diuji: 10 transfer A->B + 10 B->A paralel tanpa deadlock |
| 2026-11-27 | Rumus saldo ada di dua query sqlc: `GetSaldoRekening` (per rekening, aturan saldo) dan `ListSaldoRekening` (semua rekening, dashboard); `TestRumusSaldo` mengecek keduanya terhadap rumus PRD | Tanpa ubah skema (view); risiko dua rumus beda ditutup test |
| 2026-11-27 | Sel baris transaksi di partial `transaksi_cells.html`, dipakai halaman transaksi dan dashboard | Format tampilan transaksi (tanda +/-, transfer A → B, biaya admin) di satu tempat |
| 2026-11-27 | F7: filter riwayat di satu query sqlc dengan parameter opsional (`narg IS NULL OR ...`) + `CountTransaksi`; `ListTransaksiTerbaru` dihapus (dashboard pakai query yang sama tanpa filter) | Satu sumber query riwayat; WHERE list & count wajib sama |
| 2026-11-27 | Filter rekening mencocokkan `rekening_id` atau `rekening_tujuan_id` | Transfer masuk ikut tampil di riwayat rekening tujuan |
| 2026-11-27 | Filter & paginasi: htmx swap `#riwayat` + `hx-push-url`; request dengan `HX-History-Restore-Request` dibalas full page; tanpa JS pakai form GET biasa | URL bisa di-bookmark/back, tetap jalan tanpa JS |
| 2026-11-27 | Cek kategori saat catat transaksi pakai `SELECT ... FOR SHARE`; ganti jenis kategori pakai `FOR UPDATE` + cek dipakai | Tanpa shared lock, jenis kategori bisa diganti di antara cek dan insert transaksi -> transaksi dengan kategori beda jenis |
| 2026-11-27 | Ganti jenis kategori via htmx dibalas `HX-Refresh: true` (ganti nama saja tetap swap baris) | Baris harus pindah ke tabel jenis lain; jarang terjadi, reload paling sederhana |
| 2026-11-27 | `ErrSaldoTidakCukup.Rekening` = "Bank · nama/nomor rekening" | Dua rekening di bank yang sama bisa dibedakan di pesan penolakan |
| 2026-11-27 | `TestPerforma10kTransaksi` (10k transaksi di tx test) masuk `make test`, batas 500ms per halaman/operasi | Penjaga regresi NFR performa; hasil awal: terberat edit transfer ±190ms, dashboard ±144ms |
| 2026-11-28 | Modal form: satu `<dialog id="modal">` di layout, `hx-get` form ke `#modal-isi` lalu dibuka JS; sukses simpan/hapus dibalas `HX-Trigger: {"tutupModal":true,"toast":{"pesan":...}}` (helper `suksesModal`) | Tanpa OOB swap per halaman; JS inline kecil di layout, tanpa file JS/dependency baru |
| 2026-11-28 | Konfirmasi hapus: `<dialog id="konfirmasi">` + `htmx.ajax("DELETE")` dari atribut `data-hapus-*`; error 422 di-retarget ke `#pesan-konfirmasi` | design.md melarang `confirm()` browser; error tampil di dalam modal |
| 2026-11-28 | Tanpa JS: `/x/new` & `/x/{id}/edit` full page merender form di `<dialog open>` | Form tambah tetap bisa dipakai tanpa JS |
| 2026-11-28 | Menu aktif: page meng-override `{{define "menu-<nama>"}}aktif{{end}}` (default kosong di layout) | Tanpa ubah data/handler tiap halaman |
| 2026-11-28 | Tabel di HP: tiap baris punya sel ringkas `.sel-hp`, kolom desktop `.sel-desktop` | Satu elemen `<tr>` tetap jadi target swap htmx, tanpa markup ganda per breakpoint |
| 2026-11-28 | `@theme` mereset `--color-*`, `--text-*`, `--shadow-*`, `--font-*` lalu hanya mendefinisikan token design.md | Nilai di luar palet tidak bisa dipakai di template |
| 2026-11-28 | Inter variable (latin, `@fontsource-variable/inter@5.3.0`) di `web/static/fonts/` + `OFL.txt` | Self-hosted, satu file 48KB untuk semua weight; lisensi OFL ikut didistribusikan |
| 2026-11-28 | F9: kolom `planning_item.transaksi_id` dibuat sekarang (sebelum F10); "tercentang" = `transaksi_id` terisi | Aturan F9 (item tercentang tidak bisa diedit/dihapus, planning dengan item tercentang tidak bisa dihapus) butuh status ini; dites dengan mengisi kolom langsung |
| 2026-11-28 | Hapus rekening/kategori juga mengecek `planning_item` (`ErrRekeningDipakaiPlanning`, `ErrKategoriDipakaiPlanning`), cek kategori item pakai `FOR SHARE` | Pesan alasan yang jelas, bukan error FK 1451; konsisten dengan transaksi |
| 2026-11-28 | Form item planning menampilkan select kategori & rekening tujuan sekaligus, disembunyikan CSS `:has()` sesuai jenis; handler hanya membaca field sesuai jenis | Tanpa JS tambahan; select tidak `required` karena field tersembunyi tetap divalidasi browser |
| 2026-11-28 | Tambah item: `HX-Retarget: #planning-grup-{grup}`; edit item pindah grup / ubah pemasukan: swap baris / kartu, pindah grup pakai `HX-Refresh` | Sama dengan pola kategori; ringkasan (F11) belum ada sehingga belum perlu `hx-swap-oob` |

| 2026-11-28 | Service transaksi: isi Create/Delete dipindah ke `buatTransaksi(ctx, q, in)` / `hapusTransaksi(ctx, q, id)` yang memakai `*repository.Queries` terikat tx pemanggil; `Transaksi.Create/Delete` = `inTx` + fungsi itu | Centang/uncheck F10 memakai alur saldo yang sama di dalam tx planning; perilaku F4-F6 tidak berubah (test lama lolos tanpa diubah) |
| 2026-11-28 | Realisasi item = `transaksi.jumlah` lewat LEFT JOIN di query item (tidak disimpan) | Edit/hapus transaksi lewat riwayat langsung tercermin; hapus -> `transaksi_id` NULL lewat FK |
| 2026-11-28 | Uncheck memakai modal konfirmasi generik (`data-hapus-*`, label tombol lewat `data-hapus-tombol`); respons sukses = baris item terbaru (bukan kosong) | Satu mekanisme konfirmasi untuk hapus & uncheck |
| 2026-11-28 | Urutan lock: centang/uncheck = item -> (transaksi) -> rekening; hapus transaksi dari riwayat = transaksi -> rekening -> item (FK SET NULL). Deadlock antar keduanya mungkin secara teori; InnoDB membatalkan salah satu (error 1213 -> 500) | Single user, jarang terjadi; tidak menambah kompleksitas penguncian |
| 2026-11-28 | Ganti jenis kategori yang dipakai item planning tetap dibolehkan (keputusan user) | Aturan F8 hanya melarang kalau dipakai transaksi; item dengan kategori yang jadi pemasukan akan ditolak validasi saat dicentang ("bukan kategori pengeluaran") dan bisa diedit |
| 2026-11-28 | Ringkasan F11: `TotalRencanaPerGrup` (SUM GROUP BY grup) + `hitungRingkasan` (fungsi murni, integer math, half-up 1 desimal, format "45,0%"); pemasukan 0 -> persen "-" | Bebas float; logika pembulatan bisa dites tanpa DB |
| 2026-11-28 | Over budget: persen tetap terhadap pemasukan, tapi stacked bar penuh dan segmen dibagi proporsional terhadap total rencana | Sesuai design.md "bar penuh"; lebar segmen diisi via `style="width: …"` (nilai data, bukan token) |
| 2026-11-28 | Kartu pemasukan diganti kartu ringkasan `#planning-ringkasan`; respons aksi item (tambah/edit/hapus/centang/uncheck) = baris + ringkasan `hx-swap-oob` + total grup (`hx-swap-oob="innerHTML:#planning-total-{grup}"`) lewat partial `planning_item_respons.html` | Satu respons memperbarui baris, ringkasan, dan header grup sekaligus |
| 2026-11-28 | ~~Salin template = `Planning.Salin` (hanya ke planning tanpa item)~~ | Diganti F17 (2026-11-29): terapkan template bulanan/event, boleh ke bulan yang sudah punya item |
| 2026-11-28 | Item template memakai `PlanningItemInput` + `cekReferensiItem` dan form `planning_item_form.html` yang sama dengan item planning (URL aksi/target/batal diisi handler, `bacaFormItem` dipakai bersama) | Field & validasi item template identik dengan item planning (PRD F12) tanpa duplikasi |
| 2026-11-28 | Cek pemakaian rekening/kategori saat hapus mencakup `planning_template_item` (pesan "dipakai di planning atau template planning") | FK RESTRICT juga ada di tabel template |
| 2026-11-28 | Kategori cepat (F13): field `kategori_nama`/`kategori_jenis` + `hx-params` (bukan `nama`/`jenis`); input nama tampil via CSS `:has(option[value="baru"]:checked)`; `<select>` kategori tidak `required` (validasi server "Kategori wajib dipilih."); form transaksi tidak lagi diblokir saat belum ada kategori | `nama`/`jenis` sudah dipakai form item planning & transaksi; respons 422 harus bisa me-render ulang dropdown yang sama tanpa tahu form pemanggil |
| 2026-11-28 | F14: Chart.js 4.6.1 (bukan 4.6.2 yang baru rilis 5 hari), dimuat hanya di halaman dashboard; `charts.js` memasang grafik lewat `htmx.onLoad` dan menghancurkan instance yang canvas-nya sudah lepas dari DOM | Rilis yang sudah >2 minggu; file 210 KB tidak perlu di halaman lain |
| 2026-11-28 | F14: ranking kategori dirender sebagai bar HTML/CSS (nominal + persen selalu tampil), bukan Chart.js; grafik harian & tren pakai Chart.js | Label kiri + nominal/persen kanan rapi di 375px tanpa plugin; tooltip tidak menambah info karena nilai sudah tertulis |
| 2026-11-28 | F14: ranking maksimal 10 baris + "Lainnya" (baris ke-11 dst digabung); "Biaya admin transfer" ikut diurutkan seperti kategori; default tren = baris ranking pertama yang kategori, kalau tidak ada = kategori pengeluaran pertama; empty state = bulan tanpa transaksi apa pun | Tafsiran PRD F14 |
| 2026-11-28 | Lockout login per IP + global tetap di `service.Auth` (`Login(ctx, ip, ...)`, menggantikan lockout global 5x yang lama); key IP dari `middleware.IPKlien` (hasil RateLimit, IPv6 /64). Map per IP tanpa batas entri (pertumbuhan dibatasi lockout global 100/jam); entri idle 1 jam dibuang tiap 5 menit, counter "berturut-turut" ikut reset | Bcrypt & kredensial tetap di service; satu sumber IP untuk rate limit & lockout |
| 2026-11-28 | Respons lockout: 429 + `Retry-After` (detik sampai buka) + pesan "Login dikunci sampai HH:MM"; non-htmx render halaman login. Respons rate limit non-htmx: teks biasa. `htmx-config` men-swap 429 | Pesan tetap tampil di form login; htmx 2 default tidak swap 4xx |
| 2026-11-28 | `POST /login` kena limit umum (10/detik) dan limit login (5/menit); `BatasBody` mem-parse form di middleware supaya body > 1 MB jadi 413, bukan field kosong (r.FormValue mengabaikan error) | Sesuai tabel 7a; 413 harus terdeteksi sebelum handler |
| 2026-11-28 | F15: excelize v2.11.1 (rilis 2 Nov 2026); unzip dibatasi 100 MB (zip bomb). Commit insert per baris lewat `CreateTransaksi` sqlc di satu tx (2.000 baris ±0,5 detik), bukan multi-row batch 500 | sqlc MySQL tidak menghasilkan bulk insert dinamis; raw SQL di luar sqlc dilarang |
| 2026-11-28 | F15: daftar rekening dropdown ditulis di sheet Petunjuk kolom D dan dirujuk validasi (`Petunjuk!$D$2:$D$n`), bukan daftar langsung | Label berkoma aman & tidak kena batas 255 karakter data validation |
| 2026-11-28 | F15: preview hanya disimpan kalau 0 error, dan dihapus saat Commit dipanggil (sukses atau gagal) | Klik ganda tidak mengimport dua kali; gagal (saldo berubah) memang wajib upload ulang |
| 2026-11-28 | F15: label rekening yang tidak unik (mis. dua "BCA" tanpa nama rekening) -> baris yang memakainya error; tanggal teks DD/MM/YYYY juga terima D/M/YYYY; upload dibaca via `MultipartReader` ke memori (bukan `ParseMultipartForm` yang bisa menulis file sementara ke disk) | Pencocokan label harus satu-satu; file tidak boleh menyentuh disk |
| 2026-11-28 | F16: aturan urut + "Lainnya" jadi satu helper generik `urutGabungLainnya` yang dipakai ranking F14 & heatmap F16; query heatmap memakai CASE pengeluaran/biaya admin yang sama dengan F14 (test membandingkan angka kedua fitur per bulan) | "Reuse definisi pengeluaran F14" tanpa query gabungan yang lebih rumit |
| 2026-11-28 | F16: "#1" dihitung sebelum baris digabung; kalau kategori terbesar suatu bulan masuk "Lainnya", sel Lainnya yang ditandai. Tingkat warna dihitung dari sel yang tampil (termasuk Lainnya) | Penanda tidak hilang/berpindah ke kategori yang bukan terbesar |
| 2026-11-28 | F16: bulan setelah bulan berjalan kosong hanya kalau belum ada data (transaksi bertanggal masa depan tetap tampil supaya Total tidak menyembunyikan angka); format sel `money.Ringkas` ("1,2jt", "850rb", "2,5M"); token `text-tiny` 10px untuk label "#1" | Total baris/kolom selalu sama dengan isi sel |
| 2026-11-29 | F18: hapus massal mengunci **semua** rekening (`FOR UPDATE`, urut id) sebelum DELETE, bukan hanya yang terdampak; modal dirender ulang server (htmx `change`) untuk menghitung jumlah; riwayat setelah hapus memakai filter dari `HX-Current-URL` | Daftar rekening terdampak (termasuk pasangan transfer) baru pasti setelah lock; single user jadi biaya lock kecil |

| 2026-11-29 | F17: `planning_section.bulanan_key` generated column **VIRTUAL** (bukan STORED) | MySQL menolak FK `ON DELETE CASCADE` pada kolom dasar generated column STORED; unique index di kolom VIRTUAL tetap menjamin 1 section bulanan per planning |
| 2026-11-29 | F17: lepas template lewat `DELETE /planning/section/{id}/template` (template diambil dari section) dan jadikan default lewat `POST /planning/template/{id}/default` | Pola `DELETE /planning/{bulan}/template/{template_id}` bentrok dengan `/planning/item/{id}/centang`, dan `PUT /planning/template/{id}/default` dengan `/planning/template/item/{id}` di ServeMux (panic saat start) |
| 2026-11-29 | F17: jejak template bulanan yang template-nya sudah dihapus (`planning_template_terapan.template_id` NULL) diganti saat menerapkan template lain; template default dilepas otomatis saat template lain ditandai default | Section tidak terkunci oleh template yang sudah tidak ada |
| 2026-11-29 | F17: test migration (up/down data lama) jalan di DB terpisah `keuangan_migrasi` (`TEST_MIGRASI_DSN`, dibuat oleh `make test`) | Down/up menghapus tabel, tidak boleh menyentuh DB dev |
| 2026-11-29 | F17: form "Buat planning", "Tambah event", dan aksi section (ubah nama/pemasukan, terapkan/lepas template) inline di halaman (`<details>`), bukan modal | Tidak perlu endpoint GET fragment tambahan; konfirmasi lepas/hapus tetap memakai modal konfirmasi |
