# Keuangan

Web app pencatatan keuangan pribadi (single user): saldo per rekening bank, pemasukan, pengeluaran, transfer antar rekening.

## Referensi
- Baca `PRD.md` sebelum ngerjain fitur baru. Fitur dirujuk pakai ID (F1–F28).
- Ikuti `docs/architecture.md`. Jangan ubah arsitektur, stack, atau struktur folder tanpa tanya.
- Untuk kerjaan UI, ikuti `docs/design.md` (warna, tipografi, spacing, komponen). Jangan pakai nilai di luar token tanpa tanya.
- Styling pakai Tailwind v4 (token di `web/styles/input.css`). Pico sudah tidak dipakai. `web/static/app.css` adalah hasil build: jangan diedit manual, commit setelah `make css`.

## Command
- Dev: `make dev` (MySQL via docker compose + `go run` di host)
- Run full stack: `make up` (`docker compose up --build`)
- Test: `make test`
- Lint: `make lint`
- Build: `make build`
- Generate sqlc: `make sqlc`
- Build CSS: `make css` (Tailwind standalone CLI; `make css-watch` saat dev). Jalankan setelah ubah template/class.
- Migration baru: `make migration name=<nama>`

## Aturan
- Kalau user minta fitur/aturan baru, update PRD.md (dan docs/architecture.md kalau
  ada dampak teknis, CLAUDE.md kalau ada aturan baru) dulu, minta review, baru koding.
  Perubahan kecil (bug fix, label, styling) boleh langsung koding.
- Kerjakan per fitur kecil (satu ID PRD atau sebagian). Setiap fitur wajib ada test.
- Sebelum bilang selesai: `make test` dan `make lint` harus lolos.
- Jangan nambah dependency baru tanpa tanya. Dependency yang disetujui ada di docs/architecture.md bagian Stack.
- Query DB lewat sqlc di `internal/repository/`, jangan raw SQL di handler.
- Error di-wrap pakai `fmt.Errorf("...: %w", err)`, logging pakai `log/slog`.
- Jangan commit secrets; config lewat env var (lihat docs/architecture.md bagian Config).
- Kalau ada keputusan teknis baru, catat di docs/architecture.md bagian Keputusan.

## Aturan khusus project
- Uang selalu `int64` Rupiah. Jangan pernah pakai float untuk uang.
- Semua perubahan yang memengaruhi saldo lewat service dan wajib ikut alur di
  docs/architecture.md bagian "Perhitungan & Aturan Saldo" (lock `FOR UPDATE`, cek saldo >= 0, rollback).
  Setiap kasus di PRD "Aturan saldo" wajib punya test.
- Setiap template baru (page/partial) wajib ditambahkan ke template render test.
- Handler cek header `HX-Request`: htmx -> render partial, selain itu -> full page.
- Pakai htmx 2.x. Atribut/API htmx 4 jangan dipakai.
- Teks UI dalam bahasa Indonesia.

## Anti slop (kode & respons)
- Tulis hanya yang diminta. Jangan nambah fitur, opsi, abstraksi, atau file yang tidak dibutuhkan.
- Tidak ada kode mati, TODO kosong, placeholder, atau helper yang cuma dipakai sekali.
- Komentar hanya untuk "kenapa" yang tidak jelas dari kode, bukan menjelaskan ulang kodenya.
- Ikuti pola dan gaya kode yang sudah ada di project.
- Respons ke user: langsung ke hasil (apa yang berubah, hasil test). Tanpa intro, pujian, atau rangkuman ulang.
- Jangan bilang selesai/berhasil sebelum diverifikasi (test/lint/run).

## Efisiensi token
- Cari dulu pakai grep/glob, lalu baca bagian yang relevan saja. Jangan baca seluruh file besar kalau tidak perlu.
- PRD.md dan docs/architecture.md dibaca bagian yang relevan dengan tugas saja, bukan seluruhnya tiap kali.
- Jangan baca ulang file yang baru diedit.
- Ubah file pakai edit kecil, jangan tulis ulang seluruh file untuk perubahan sedikit.
- Jalankan test yang relevan dulu (`go test ./internal/<pkg>/...`), test penuh di akhir.
- Output command yang panjang dipotong/difilter (tail, grep), jangan dump semuanya.
