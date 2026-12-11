# Keuangan Design System

> Update terakhir: 2026-11-27 | Framework CSS: Tailwind CSS v4 (standalone CLI), mode light.
> Token di bawah didefinisikan di `@theme` pada `web/styles/input.css` (mis. `--color-primary`, `--radius-lg`),
> dipakai sebagai utility class (`bg-primary`, `rounded-lg`). Komponen berulang dibuat dengan `@layer components`
> di file yang sama. Output build: `web/static/app.css`.

## Overview

Keuangan memakai gaya clean fintech monokrom: latar terang, teks hitam pekat, dan satu-satunya
"warna" adalah status uang (hijau masuk, merah keluar). Angka adalah konten utama: saldo tampil besar,
tegas, dan rata kanan di tabel. Layout dashboard dengan sidebar kiri di desktop dan bottom navigation
di HP, seperti aplikasi bank modern. Sudut membulat halus, shadow sangat tipis, tanpa dekorasi.

---

## Colors

- **Color Primary** (#0A0A0A): Teks utama, tombol utama, menu aktif, kartu total saldo
- **Color Secondary** (#FFFFFF): Teks di atas Primary, surface kartu & input
- **Color Tertiary** (#E4E4E7): Border, divider
- **Text Muted** (#71717A): Label, caption, placeholder, teks sekunder
- **Surface Base** (#F4F4F5): Latar halaman
- **Surface Card** (#FFFFFF): Kartu, tabel, form, sidebar
- **Surface Inverse** (#0A0A0A): Kartu total saldo, tooltip
- **Surface Hover** (#FAFAFA): Hover baris tabel & list
- **Color Success / Pemasukan** (#16A34A): Nominal pemasukan, transfer masuk, pesan sukses
- **Color Error / Pengeluaran** (#DC2626): Nominal pengeluaran, transfer keluar, biaya admin, error validasi, tombol hapus
- **Color Warning** (#CA8A04): Peringatan (mis. lockout login)
- **Color Info / Transfer** (#52525B): Badge transfer, catatan informasi

Mode: light saja.

## Typography

- **Headline Font**: Inter (self-hosted woff2 di `web/static/fonts/`, fallback `system-ui, sans-serif`)
- **Body Font**: Inter
- **Mono Font**: tidak dipakai. Angka uang pakai Inter dengan `font-variant-numeric: tabular-nums`

- **text-hero**: Inter 36px bold, 1.1 line height — total saldo (HP: 28px)
- **text-h1**: Inter 24px semibold, 1.25 line height — judul halaman
- **text-h2**: Inter 18px semibold, 1.3 line height — judul kartu/section
- **text-amount**: Inter 22px semibold, 1.2 line height, tabular-nums — saldo per rekening
- **text-body**: Inter 15px regular, 1.5 line height
- **text-body-sm**: Inter 14px regular, 1.5 line height — isi tabel, form
- **text-caption**: Inter 12px medium, 1.4 line height, uppercase tracking 0.04em — label kolom, label kartu

---

## Spacing

Base unit: **8px**. Spacing sedang: cukup lega supaya angka mudah dibaca, tapi tetap padat untuk tabel.
- **space-1**: 4px — Jarak ikon ke teks, chip
- **space-2**: 8px — Jarak label ke input
- **space-3**: 16px — Padding sel tabel, jarak antar field form
- **space-4**: 24px — Padding kartu, gap grid kartu
- **space-5**: 32px — Jarak antar section
- **space-6**: 48px — Padding konten utama (desktop)

## Border Radius

- **radius-sm** (6px): Chip/badge, checkbox
- **radius-md** (8px): Button, input, select
- **radius-lg** (12px): Kartu, tabel, modal
- **radius-full** (9999px): Avatar/inisial, dot status
Tidak ada sudut tajam 0px kecuali divider.

## Elevation

Hampir flat. Kedalaman ditunjukkan lewat beda surface (#F4F4F5 vs #FFFFFF) dan border tipis.
- **shadow-none**: Button, input, tabel
- **shadow-sm**: `0 1px 2px rgba(10,10,10,0.05)` — Kartu, sidebar
- **shadow-md**: `0 8px 24px rgba(10,10,10,0.12)` — Modal, toast
Focus state: outline 2px #0A0A0A, offset 2px (`focus-visible:outline-2 outline-offset-2`).

## Components

### Layout
- **Desktop (≥ 1024px)**: sidebar kiri 240px fixed (Surface Card, border kanan 1px Tertiary), konten max-width 1100px, padding space-6.
- **Sidebar**: nama app di atas (text-h2), menu Dashboard, Rekening, Transaksi, Planning, Kategori (urutan sama di bottom nav HP); tombol Keluar di paling bawah (Ghost).
  Di atas Keluar: menu "Profil" (F28) lalu "Backup" (F25), item menu biasa. HP: ikon Profil dan Backup di header atas, kiri tombol Keluar (bottom nav tetap 5).
  Item menu 40px, radius-md; aktif = Primary fill + teks putih; hover = Surface Hover.
- **HP (< 1024px)**: sidebar hilang, diganti header atas (nama app + tombol Keluar) dan bottom navigation fixed 64px
  berisi 5 menu (ikon + label 11px), plus `padding-bottom: env(safe-area-inset-bottom)`. Konten padding space-3.

### Buttons
Rectangle radius-md, tanpa shadow. Hover: warna sedikit lebih terang/gelap, transisi 150ms.
#### Variants
- **Primary**: #0A0A0A fill, #FFFFFF text, no border. Hover #27272A.
- **Secondary**: #FFFFFF fill, #0A0A0A text, 1px #E4E4E7 border. Hover border #0A0A0A.
- **Ghost**: transparent fill, #71717A text, no border. Hover #0A0A0A text, #F4F4F5 fill.
- **Destructive**: #FFFFFF fill, #DC2626 text, 1px #FECACA border. Hover #DC2626 fill, #FFFFFF text.
#### Sizes
Sizes (height, padding-x, font-size): Small (32px, 12px, 13px), Medium (40px, 16px, 14px), Large (48px, 20px, 15px).
Default Medium. Tombol aksi di baris tabel pakai Small.
#### Disabled State
0.4 opacity, `cursor: not-allowed`.

### Cards
#FFFFFF fill, 1px #E4E4E7 border, radius-lg, padding space-4, shadow-sm.
- **Kartu total saldo**: Surface Inverse (#0A0A0A), teks putih. Label "TOTAL SALDO" text-caption #A1A1AA, nominal text-hero.
- **Kartu saldo rekening**: label nama bank text-caption Muted, nama/nomor rekening text-body-sm Muted, saldo text-amount.
  Grid: 3 kolom desktop, 2 kolom tablet, 1 kolom HP, gap space-4.

### Inputs
- **Default**: #E4E4E7 border color, #FFFFFF fill.
- **Hover**: #A1A1AA border color, #FFFFFF fill.
- **Focus**: #0A0A0A border color, #FFFFFF fill, outline 2px offset 2px.
- **Error**: #DC2626 border color, #FFFFFF fill.
- **Disabled**: #E4E4E7 border color, #F4F4F5 fill.
1px border, radius-md. 40px tall, 14px Inter regular. Label di atas input, text-body-sm medium, jarak space-2.
Pesan error di bawah input, 13px #DC2626. Input nominal: rata kanan, tabular-nums, prefix "Rp" Muted di dalam input.

### Tables
#FFFFFF fill, 1px #E4E4E7 border, radius-lg (overflow hidden). Header: text-caption Muted, fill #FAFAFA, 40px.
Baris 52px, padding space-3, divider 1px #F4F4F5, hover Surface Hover.
Kolom nominal rata kanan, tabular-nums: pemasukan "+Rp 1.250.000" Success, pengeluaran "−Rp 50.000" Error,
transfer tampil "Rp 500.000" teks Primary dengan badge Transfer. Tanggal format "27 Nov 2026".
Aksi Edit/Hapus di kolom paling kanan, Small Ghost/Destructive.
HP: tabel berubah jadi list kartu per baris (tanggal + kategori di kiri, nominal di kanan, catatan di bawah Muted).

### Chips / Badges
#### Filter Chips
- **Default**: #FFFFFF fill, #71717A text, 1px #E4E4E7 border.
- **Selected**: #0A0A0A fill, #FFFFFF text, 1px #0A0A0A border.
- **Hover**: #F4F4F5 fill, #0A0A0A text, 1px #A1A1AA border.
#### Status Chips (jenis transaksi)
- **Pemasukan**: #F0FDF4 fill, #16A34A text, no border.
- **Pengeluaran**: #FEF2F2 fill, #DC2626 text, no border.
- **Transfer**: #F4F4F5 fill, #52525B text, no border.
#### Group Chips (grup planning)
- **Living**: #0A0A0A fill, #FFFFFF text, no border.
- **Playing**: #FFFFFF fill, #0A0A0A text, 1px #0A0A0A border.
- **Saving**: #F0FDF4 fill, #16A34A text, no border.
radius-sm. 12px Inter medium. 24px tall, padding-x 8px.

### Lists
Dipakai untuk "10 transaksi terakhir" di dashboard dan tabel versi HP.
56px row height, space-3 horizontal padding, 1px #F4F4F5 divider, hover Surface Hover, radius-lg pada container.
Kiri: kategori/keterangan (text-body-sm) + tanggal (text-caption Muted, tanpa uppercase). Kanan: nominal berwarna sesuai jenis.

### Checkboxes
- **Unchecked**: #FFFFFF fill, 1px #A1A1AA border.
- **Checked**: #0A0A0A fill, 1px #0A0A0A border, #FFFFFF checkmark.
- **Disabled**: #F4F4F5 fill, 1px #E4E4E7 border, #A1A1AA checkmark.
18px, radius-sm. Focus: outline 2px #0A0A0A offset 2px.

### Planning Checklist
- Halaman dibagi per **section** (F17), masing-masing satu Card: section bulanan paling atas, lalu event urut dibuat.
  Header section: nama (text-h2) + badge tipe ("Bulanan" Primary fill / "Event" Secondary outline) + total rencana (kanan)
  + menu aksi Ghost (Ubah pemasukan, Lepas template / Hapus event). Footer section: tombol Small Secondary "+ Tambah item".
- Section bulanan: item dikelompokkan per grup (Living, Playing, Saving), tiap grup punya header: Group Chip + total rencana grup (kanan).
- Section event: item tampil sebagai satu List tanpa Group Chip; ringkasan mini di bawah header:
  "Pemasukan Rp X · Rencana Rp Y · Sisa Rp Z" (Sisa merah + Alert Error kecil kalau minus).
- Tombol Secondary "+ Tambah event" di bawah section terakhir: modal berisi pilihan template event atau "Event baru" (nama + pemasukan).
- Modal "Buat planning" (bulan belum ada): radio list sumber — Template default (terpilih), template bulanan lain (select),
  "Duplikat dari <Bulan lalu>", "Kosong"; tombol Primary "Buat".
- Baris item (List 56px): checkbox kiri, nama + kategori/rekening tujuan (caption Muted) tengah, nominal kanan.
- Tercentang: nama dicoret tipis (`line-through`, Muted), di bawah nominal rencana tampil "Realisasi Rp X" (caption);
  kalau realisasi beda dari rencana, selisih ditulis Muted (mis. "−Rp 50.000 dari rencana").
- Klik checkbox belum tercentang membuka Modal centang; klik yang tercentang membuka Modal konfirmasi uncheck.
- Pemilih bulan di atas: tombol ‹ › + label "Desember 2026", plus dropdown history bulan.

### Planning Belanja (F23)
- Navigasi: di header halaman Planning ada tab "Bulanan" / "Belanja" (pola Filter Chips); menu Planning tetap aktif di `/belanja`. Bottom nav HP tidak bertambah.
- List plan: grid Cards (desktop 2 kolom, HP 1 kolom). Isi kartu: nama (text-h2), "Budget Rp X" caption Muted, total belanja (text-amount),
  sisa (merah + "Lebih Rp X" kalau minus), progres "3/10 dibeli" + progress bar tipis 4px #0A0A0A di track #F4F4F5. Tab "Aktif" / "Arsip" di atas grid.
- Detail plan: kartu ringkasan di atas (budget, total, sisa, bar Budget vs Belanja, total Wajib/Opsional, sudah/belum dibeli), lalu daftar barang.
- Daftar barang dikelompokkan "Wajib" lalu "Opsional" (header caption Muted + subtotal kanan). Baris (List 56px):
  checkbox kiri; nama + "Rp 150.000 × 2" dan link domain (teks #257DE0, ikon panah keluar 12px) caption di bawahnya; subtotal kanan tabular-nums;
  menu aksi edit/hapus. Catatan tampil caption Muted baris ketiga kalau ada.
- Dibeli: nama `line-through` Muted, subtotal Muted; tetap di grupnya.
- Bar Budget vs Belanja: seri "Budget" #257DE0 dan "Belanja" #DC2626 (pasangan tervalidasi di Charts F14).
- Plan diarsip: badge "Arsip" (Secondary outline) di header, checkbox & tombol aksi disembunyikan, tombol "Kembalikan" Secondary.

### Ringkasan & Grafik Planning (F11, F17, F20)
- Kartu ringkasan bulan di atas semua section: total pemasukan semua section (text-amount), total rencana, sisa,
  lalu bar horizontal "Pemasukan" (#257DE0) vs "Rencana" (#DC2626): 2 batang 16px, ujung rounded 4px, gap 8px,
  label kiri, nominal kanan (text-body-sm, tabular-nums). Total rencana > pemasukan: Alert Error "Rencana melebihi pemasukan Rp X".
- Donut L/P/S hanya untuk section bulanan (dari pemasukan section bulanan), di header section bulanan; event tanpa donut.
  - Diameter 160px (HP 140px), ketebalan cincin 24px, gap 2px #FFFFFF antar segmen.
  - Segmen Living #0A0A0A, Playing #A1A1AA, Saving #16A34A, Sisa #E4E4E7 (selalu terakhir).
    Validator: CVD terburuk Saving↔Playing ΔE 12,2 PASS; Playing kontras 2,56:1 (WARN) -> legenda berlabel wajib.
  - Tengah donut: persen terpakai "82,0%" (text-h2) + caption "dari pemasukan"; over: "Lebih Rp X" warna #DC2626, segmen Sisa hilang.
  - Legenda di samping (desktop) / bawah (HP): dot + "Living 45,0% · Rp 4.500.000", sama dengan format F11.
- Tooltip & "Lihat tabel" ikut aturan Charts (F14). Desktop: donut + legenda berdampingan; HP bertumpuk.

### Daftar Pemasukan (F19)
- Di tiap section & detail template, di atas daftar item: header "Pemasukan" (text-caption Muted) + total (kanan) + tombol Small Ghost "Tambah pemasukan".
- Baris: nama (kiri), nominal #257DE0 tabular-nums (kanan), aksi edit/hapus ikon seperti List item. Tanpa checkbox.
- Form tambah/edit di Modal (field nama + nominal), sama pola form item.

### Kategori Select + Tambah Cepat (F13)
- Dropdown kategori punya opsi terakhir "+ Kategori baru" (teks Primary, dipisah divider).
- Memilih opsi itu menampilkan baris inline di bawah dropdown: input nama (flex-1) + tombol Small Primary "Tambah"
  + tombol Small Ghost "Batal". Tidak membuka modal baru (form sudah di dalam modal).
- Error duplikat tampil seperti error input biasa (border Error + pesan 13px di bawah).
- Sukses: baris inline tertutup, dropdown kembali dengan kategori baru terpilih, toast tidak perlu.

### Charts (F14)
Warna seri tervalidasi (validator dataviz, light, surface #FFFFFF):
- **Seri Pemasukan** (#257DE0) dan **Seri Pengeluaran** (#DC2626): CVD ΔE 28 (protan), kontras >= 3:1, PASS.
  Catatan: hijau #16A34A vs merah #DC2626 GAGAL uji buta warna (ΔE 5.0), jadi di grafik pemasukan pakai biru.
- **Seri tunggal** (ranking & tren): #0A0A0A (Primary). Satu seri tidak butuh legenda; judul grafik yang menamai.
- Teks di grafik (label sumbu, legenda, tooltip) selalu pakai token teks (Primary/Muted), tidak pakai warna seri.

Anatomi:
- Kartu chart (Cards) dengan judul text-h2 + subjudul caption Muted (mis. "Desember 2026"), tinggi area plot 240px (HP 200px).
- **Grafik harian**: line 2px, tanpa fill area, titik 8px hanya saat hover; legenda di atas kiri
  (dot + "Pemasukan", dot + "Pengeluaran"); pengeluaran garis putus-putus (dash 6 4) sebagai encoding kedua selain warna.
- **Ranking kategori**: horizontal bar, satu baris per kategori, bar 16px, ujung data rounded 4px, gap 2px;
  label kategori kiri, nominal + persen kanan (text-body-sm, tabular-nums). Bukan pie/donut.
- **Tren 12 bulan**: line 2px + titik 8px per bulan, label sumbu X "Jan", "Feb", ...; dropdown kategori di kanan judul.
- Grid horizontal tipis #F4F4F5, tanpa grid vertikal; sumbu Y diformat ringkas ("1,5 jt"), mulai dari 0; satu sumbu Y saja.
- Tooltip: Surface Inverse, teks putih 12px, isi tanggal/bulan + nominal Rupiah per seri; crosshair vertikal tipis di grafik garis.
- "Lihat tabel": `<details>` di bawah tiap grafik, tabel sesuai komponen Tables.
- Layout: grafik harian full width; ranking + tren berdampingan 2 kolom di desktop, bertumpuk di HP.
- Animasi Chart.js dimatikan atau <= 200ms.

### Surplus/Minus Bulanan (F21)
- Kartu chart di section Analitik, setelah grafik harian. Judul "Surplus/minus 12 bulan", subjudul caption "Jan 2026 – Des 2026".
- Ringkasan di bawah judul: "3 dari 12 bulan minus" + total selisih (minus #DC2626, surplus #257DE0, teks pakai tanda +/−).
- Bar vertikal per bulan dari garis 0 (garis 0 1px #A1A1AA, grid lain #F4F4F5): surplus #257DE0 ke atas, minus #DC2626 ke bawah;
  lebar bar maks 24px, ujung data rounded 4px (ujung jauh dari 0). Arah bar + tanda di tooltip = encoding kedua selain warna.
- Bulan berjalan: bar dengan opacity 50% + label sumbu "Des*", keterangan "* bulan berjalan" di bawah grafik.
- Tooltip: bulan, Pemasukan, Pengeluaran, Selisih. "Lihat tabel" dengan kolom yang sama.

### Bubble Alat Cepat (F22)
- Bubble 52px, radius-full, fill #0A0A0A opacity 0.8, ring dalam 2px #FFFFFF opacity 0.6 (inset 10px) seperti AssistiveTouch; shadow-md.
  Saat digeser opacity 1; dilepas animasi menempel ke tepi (≤ 200ms), jarak tepi space-3.
- Default: kanan bawah, di atas toast area (HP: di atas bottom nav 64px + safe area). Selalu di atas konten, di bawah jendela kalkulator.
- Menu: kartu kecil (Cards, shadow-md) muncul di sisi dalam bubble, grid ikon 64px: ikon 24px + label 11px ("Kalkulator"). Item hover Surface Hover.
- `aria-label="Alat cepat"`, `aria-expanded` mengikuti menu; focus state standar.

### Menu Bubble (F24)
- Grid 2×2 ikon 64px (urutan: Pemasukan, Pengeluaran, Transfer, Kalkulator), ikon 24px + label 11px.
- Warna ikon: Pemasukan #257DE0, Pengeluaran #DC2626, Transfer & Kalkulator #0A0A0A; label tetap teks Primary.
- Item nonaktif (ada modal lain terbuka): Disabled State, tanpa hover.

### Profil (F28)
- Halaman satu kolom max 640px. Header: "Profil" (text-h1) + caption Muted "Login sebagai <username>".
- Card "Ganti username": input username baru, input password sekarang, tombol Primary "Simpan username".
- Card "Ganti password": password baru (caption Muted "Minimal 12 karakter"), ulangi password baru, tombol Primary "Simpan password".
- Error 422 inline di atas tombol card itu (Alerts Error). Input password dikosongkan setelah respons.

### Backup (F25)
- Halaman satu kolom max 640px, dua Card:
  - "Download backup": teks caption Muted "Berisi semua data. Simpan di tempat aman, file ini berisi data keuangan lu." + tombol Primary "Download backup".
  - "Restore": Alert Warning "Restore mengganti SEMUA data sekarang dengan isi backup." + input file (.sql.gz) + tombol Secondary "Periksa".
- Hasil periksa: tabel ringkas (tanggal backup, jumlah per data) + tombol Destructive "Restore" yang membuka Modal konfirmasi
  (input ketik "RESTORE", tombol Secondary "Download backup dulu", tombol Destructive "Restore", nonaktif sampai teks cocok).
- Proses restore: tombol "Memulihkan..." disabled (Loading state).

### Sesuaikan Saldo (F26)
- Aksi "Sesuaikan saldo" di menu aksi baris rekening. Modal: "Saldo di aplikasi Rp X" (text-amount Muted), input nominal "Saldo sebenarnya",
  baris selisih di bawah input: "+Rp X · dicatat sebagai pemasukan" (#257DE0) / "−Rp X · dicatat sebagai pengeluaran" (#DC2626) / "Saldo sudah sesuai" Muted.
  Input catatan (default "Penyesuaian saldo"). Tombol Primary "Simpan" nonaktif kalau selisih 0.

### Cari Riwayat (F27)
- Input search (Inputs, ikon kaca pembesar 16px Muted di kiri, tombol × hapus di kanan saat ada isi), full width di atas baris filter,
  placeholder "Cari catatan...". Empty state hasil cari pakai Empty State tanpa tombol aksi.

### Kalkulator (F22)
- Jendela 288px (Cards, padding space-3, shadow-md, radius-lg). HP: lebar penuh minus space-3, menempel di atas bottom nav.
- Header: judul "Kalkulator" (text-body-sm semibold) + tombol ikon close × (Ghost Small, 32px) kanan; header jadi pegangan drag (cursor move, desktop).
- Display: fill #F4F4F5, radius-md, padding space-3, rata kanan, tabular-nums: ekspresi text-small Muted (1 baris, terpotong di kiri) + hasil text-amount #0A0A0A.
- Keypad grid 4 kolom, gap 6px, tombol 48px radius-md:
  angka & koma Secondary; operator (+ − × ÷ %) fill #F4F4F5 teks #0A0A0A semibold; C dan ⌫ Ghost; "=" Primary.
  Urutan: C ⌫ % ÷ / 7 8 9 × / 4 5 6 − / 1 2 3 + / 000 0 , =
- Tombol "Pakai" Primary full width di bawah keypad; nonaktif = Disabled State + caption Muted "Klik input nominal dulu".
- Input uang yang jadi target "Pakai" diberi outline 2px #257DE0 selama kalkulator terbuka, supaya kelihatan tujuan isinya.

### Heatmap Tahunan (F16)
Encoding sekuensial satu hue (netral, sesuai identitas monokrom), terang -> gelap = kecil -> besar:
| Tingkat | Fill | Teks sel |
|---------|------|----------|
| 0 (nilai 0) | #F4F4F5 | Muted #A1A1AA, tampil "–" |
| 1 | #E4E4E7 | Primary |
| 2 | #A1A1AA | Primary |
| 3 | #71717A | #FFFFFF |
| 4 | #3F3F46 | #FFFFFF |
| 5 | #0A0A0A | #FFFFFF |
- Bulan yang belum lewat: sel tanpa fill (Surface Card), tanpa teks.
- Sel 44px tinggi, min 56px lebar, gap 2px warna Surface Card antar sel, radius-sm; nominal ringkas 12px tabular-nums ("1,2jt", "850rb").
- Penanda #1: label "#1" 10px semibold di pojok kanan atas sel + outline 2px #DC2626 inset — tidak bergantung warna fill saja.
  (Merah dipakai sebagai penanda "paling boros", bukan sebagai skala.)
- Kolom pertama: nama kategori (text-body-sm, sticky kiri saat scroll horizontal). Kolom Total & baris Total: teks semibold, tanpa fill.
- Header: pemilih tahun ‹ 2026 › di kanan judul "Pengeluaran per kategori"; legenda skala 5 kotak kecil
  "Kecil ▢▢▢▢▢ Besar" di bawah judul.
- HP: tabel scroll horizontal di dalam kartu (kolom kategori tetap sticky).
- Tooltip (title): "Makan · Mar 2026 · Rp 1.250.000".

### Import (F15)
- Tombol Secondary "Import" di header halaman Transaksi, di samping tombol tambah transaksi.
- Halaman import 3 langkah, stepper teks di atas ("1 Upload · 2 Preview · 3 Selesai", langkah aktif Primary, lainnya Muted):
  1. **Upload**: kartu berisi tombol Secondary "Download template", area pilih file (border 1px dashed Tertiary, radius-lg,
     teks "Pilih file .xlsx (maks 5 MB)"), tombol Primary "Upload & cek".
  2. **Preview**: kartu ringkasan (jumlah baris, error, peringatan, kategori baru) + tabel saldo per rekening (sekarang → setelah import).
     Tabel baris: No. baris Excel, Tanggal, Jenis (Status Chip), Rekening, Kategori (badge "baru" kalau dibuat),
     Jumlah (+/− berwarna), Status. Baris error: fill #FEF2F2 + pesan 13px Error; baris peringatan: fill #FEFCE8 + pesan Warning.
     Filter chip di atas tabel: Semua / Error / Peringatan.
     Tombol Primary "Import N transaksi" (disabled kalau ada error) + Ghost "Upload ulang".
  3. **Selesai**: Alert Success "N transaksi berhasil diimport, M kategori baru dibuat" + tombol "Lihat riwayat".
- Loading: tombol disabled + teks "Mengecek..." / "Mengimport...".

### Radio Buttons
Dipakai untuk pilih jenis kategori (pemasukan/pengeluaran). Lebih disarankan sebagai segmented control:
dua tombol bersebelahan, terpilih = Primary, tidak terpilih = Secondary.

### Alerts / Toasts
- **Success**: #F0FDF4 fill, #166534 text, border-left 3px #16A34A.
- **Warning**: #FEFCE8 fill, #854D0E text, border-left 3px #CA8A04.
- **Error**: #FEF2F2 fill, #991B1B text, border-left 3px #DC2626.
- **Info**: #F4F4F5 fill, #3F3F46 text, border-left 3px #52525B.
radius-md, padding space-3. Error validasi (respons 422): inline di atas tombol submit form.
Sukses simpan: toast pojok kanan bawah (HP: atas bottom nav), shadow-md, hilang setelah 3 detik.

### Modals / Dialogs
Pakai elemen `<dialog>` native (`showModal()`). Lebar max 480px (HP: full width minus space-3), overlay rgba(10,10,10,0.4), radius-lg, padding space-4, shadow-md.
Form tambah/edit rekening, kategori, transaksi tampil di modal. Tombol aksi rata kanan: Secondary "Batal", lalu Primary/Destructive.
Konfirmasi hapus juga pakai modal (bukan `confirm()` browser): judul "Hapus <item>?", penjelasan singkat, tombol Destructive "Hapus".

### Tooltips
Tidak dipakai. Info tambahan ditulis langsung sebagai caption Muted.

### Empty / Loading States
- **Empty**: di dalam kartu/tabel, teks text-body Muted di tengah (mis. "Belum ada rekening") + tombol Primary aksi pertama (mis. "Tambah rekening").
- **Loading**: tombol submit disabled + teks "Menyimpan..." selama request htmx (`hx-disabled-elt`); tanpa spinner halaman penuh.

---

## Do's and Don'ts

1. **Do** jadikan angka pusat perhatian: besar, tabular-nums, rata kanan, selalu format "Rp 1.250.000".
2. **Don't** pakai warna di luar palet. Hijau/merah hanya untuk arti uang masuk/keluar dan status, bukan dekorasi.
3. **Do** beri tanda +/− di depan nominal transaksi selain warna, supaya tetap terbaca oleh pengguna buta warna.
4. **Don't** pakai gradient, ilustrasi, ikon dekoratif, atau shadow tebal.
5. **Do** pastikan semua halaman nyaman di HP 375px: bottom nav, tabel jadi list, modal full width.
6. **Don't** pakai animasi lebih dari 200ms. Cukup transisi hover dan fade modal/toast.
7. **Do** pakai teks UI bahasa Indonesia yang konsisten: "Pemasukan", "Pengeluaran", "Transfer", "Rekening", "Kategori", "Simpan", "Batal", "Hapus".
8. **Don't** pakai nilai arbitrary Tailwind (`bg-[#123456]`, `p-[13px]`) atau CSS per halaman. Semua nilai lewat token `@theme`;
   pola yang berulang (button, card, input, chip) jadi class komponen di `web/styles/input.css`.
