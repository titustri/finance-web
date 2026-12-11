# PRD: Keuangan

> Status: siap review | Update terakhir: 2026-11-27

## 1. Masalah
Saldo dan transaksi di beberapa rekening bank susah dipantau kalau dicatat manual
atau harus buka aplikasi bank satu per satu. Butuh satu tempat buat lihat saldo
semua rekening dan mencatat uang masuk, uang keluar, dan transfer antar rekening.

## 2. Target User
- Satu orang (pemilik aplikasi) yang punya lebih dari satu rekening bank dan
  ingin mencatat keuangan pribadi secara manual.

## 3. Bentuk Aplikasi
Web app, diakses lewat browser. Single user dengan login.

## 4. Fitur MVP
| # | Fitur | Prioritas | Keterangan |
|---|-------|-----------|------------|
| F1 | Login | must | Satu akun (awal dari env var, setelah itu disimpan di DB, lihat F28). Ada logout |
| F2 | CRUD rekening bank | must | Nama bank, nama/nomor rekening, saldo awal |
| F3 | Dashboard saldo | must | Saldo per rekening + total semua rekening |
| F4 | CRUD pemasukan | must | Rekening tujuan, jumlah, tanggal, kategori, catatan |
| F5 | CRUD pengeluaran | must | Rekening sumber, jumlah, tanggal, kategori, catatan |
| F6 | CRUD transfer antar rekening | must | Rekening asal, rekening tujuan, jumlah, biaya admin (opsional), tanggal, catatan |
| F7 | Riwayat transaksi | should | List semua transaksi, filter per rekening, jenis, kategori, dan rentang tanggal |
| F8 | CRUD kategori | must | Kategori dibuat user sendiri, terpisah untuk pemasukan dan pengeluaran |
| F9 | Planning bulanan | must | Rencana pengeluaran per bulan: pemasukan rencana + daftar item (grup, jenis, nominal). Tersimpan per bulan sebagai history |
| F10 | Centang realisasi | must | Centang item -> otomatis bikin pengeluaran/transfer; uncheck -> transaksinya dihapus |
| F11 | Ringkasan planning | must | Persen Living/Playing/Saving dari pemasukan rencana, sisa, peringatan kalau melebihi pemasukan |
| F12 | Template planning | should | Beberapa template bernama (mis. "Normal", "Lebaran"): item rutin + pemasukan default, bisa disalin ke planning bulan baru |
| F13 | Tambah kategori cepat | should | Tambah kategori baru langsung dari form yang punya pilihan kategori, tanpa pindah ke menu Kategori |
| F14 | Analitik di dashboard | should | Grafik pemasukan vs pengeluaran harian, ranking kategori pengeluaran, tren kategori 12 bulan (per bulan terpilih) |
| F15 | Import transaksi dari Excel | should | Upload .xlsx dari template aplikasi, preview + validasi, import pemasukan & pengeluaran sekaligus |
| F16 | Heatmap pengeluaran tahunan | should | Di dashboard: kategori × bulan (Jan–Des) untuk satu tahun, kategori terbesar tiap bulan ditandai |
| F17 | Planning multi-template & event | should | Satu bulan = 1 section bulanan (Living/Playing/Saving) + banyak section event (mis. Lebaran). Template bulanan/event, template default, duplikat template, duplikat dari bulan lalu, lepas template |
| F18 | Hapus transaksi massal | should | Hapus semua transaksi sekaligus atau satu bulan, untuk semua rekening atau satu rekening |
| F19 | Rincian pemasukan planning | should | Pemasukan section & template berupa daftar (mis. Gaji, Freelance), total = jumlah semua baris. Rencana saja, tidak bikin transaksi |
| F20 | Grafik planning | should | Di planning & detail template: donut Living/Playing/Saving/Sisa dari pemasukan, bar pemasukan vs total rencana |
| F21 | Surplus/minus bulanan | should | Di dashboard: grafik 12 bulan pemasukan - pengeluaran realisasi per bulan, kelihatan bulan mana minus |
| F24 | Shortcut transaksi di bubble | should | Menu bubble F22 ditambah Pemasukan, Pengeluaran, Transfer: buka form tambah transaksi dari halaman mana pun tanpa pindah halaman |
| F25 | Backup & restore | should | Download backup semua data (.sql.gz) dan restore dari file backup itu lewat aplikasi |
| F26 | Penyesuaian saldo | should | Input saldo asli rekening, aplikasi mencatat selisihnya sebagai pemasukan/pengeluaran kategori "Penyesuaian saldo" |
| F27 | Cari teks di riwayat | should | Kotak cari di riwayat transaksi (F7), mencari di catatan, bisa digabung filter lain |
| F28 | Profil: ganti username & password | should | Halaman Profil untuk ganti username dan password dari UI; reset lewat command di server kalau lupa |
| F23 | Planning belanja | should | Plan belanja bernama (mis. "Belanja rumah baru") lepas dari bulan: budget manual + daftar barang (nama, harga, jumlah, link, prioritas, catatan), tandai dibeli, ringkasan budget vs total |
| F22 | Bubble alat cepat + kalkulator | should | Tombol bubble melayang (bisa digeser, kayak AssistiveTouch iPhone) di semua halaman; isi menu sementara: kalkulator yang tetap terbuka sampai di-close dan bisa mengisi input nominal |

## 5. Out of Scope
- Koneksi/sinkron otomatis ke bank (API, scraping, import mutasi)
- Multi-user / registrasi akun
- Lupa password lewat email / pertanyaan keamanan (reset hanya lewat command di server, F28), 2FA
- Multi mata uang (hanya IDR)
- Laporan/grafik di luar F11 dan F14 (mis. export laporan, grafik per rekening, perbandingan antar tahun)
- Target rasio grup (mis. 50/30/20) dan notifikasi/pengingat jatuh tempo item planning
- Export data (CSV, Excel, PDF); backup F25 hanya untuk restore, bukan laporan
- Backup otomatis/terjadwal dan penyimpanan backup di server (F25 hanya download manual)
- Import selain F15: CSV, mutasi bank langsung, import transfer, dan batalkan satu batch import sekaligus
- Aplikasi mobile native (cukup web yang responsive)
- F23: ambil harga/gambar otomatis dari link toko, notifikasi harga, dan barang dibeli yang otomatis jadi transaksi (pengeluaran dicatat manual)
- Isi bubble F22/F24 selain kalkulator dan shortcut transaksi (fitur lain ditambah lewat PRD), riwayat hitungan kalkulator

## 6. User Flow
### F1: Login
1. User buka aplikasi, belum login, diarahkan ke halaman login
2. User isi username + password
3. Sistem cek kredensial. Benar: masuk ke dashboard. Salah: tampil pesan error

### F2: Tambah rekening
1. User buka menu Rekening, klik "Tambah"
2. User isi nama bank, nama/nomor rekening, saldo awal
3. Sistem simpan, rekening muncul di list dan dashboard

### F3: Lihat dashboard
1. Setelah login, user masuk ke dashboard
2. Sistem tampilkan kartu saldo per rekening + total saldo + 10 transaksi terakhir

### F4/F5: Catat pemasukan / pengeluaran
1. User klik "Pemasukan" atau "Pengeluaran"
2. User pilih rekening, isi jumlah, tanggal, kategori, catatan
3. Sistem simpan, saldo rekening terkait langsung berubah

### F6: Transfer antar rekening
1. User klik "Transfer"
2. User pilih rekening asal & tujuan, isi jumlah, biaya admin (opsional), tanggal, catatan
3. Sistem simpan. Saldo asal berkurang (jumlah + biaya admin), saldo tujuan bertambah (jumlah)

### F8: Kelola kategori
1. User buka menu Kategori, klik "Tambah"
2. User isi nama kategori dan pilih jenis (pemasukan / pengeluaran)
3. Sistem simpan, kategori muncul di pilihan form transaksi sesuai jenisnya

### Edit / hapus transaksi
1. User buka riwayat, pilih transaksi, klik Edit atau Hapus
2. Hapus: sistem minta konfirmasi dulu
3. Sistem simpan, saldo rekening terkait dihitung ulang

### F9: Bikin planning bulan
1. User buka menu Planning, pilih bulan (default bulan depan), klik "Buat planning"
2. User pilih sumber: template default, template bulanan lain, duplikat dari bulan lalu, atau kosong (detail di F17)
3. User sesuaikan pemasukan section bulanan
4. User tambah item: nama (mis. "Bayar kontrakan"), grup (Living/Playing/Saving), jenis realisasi
   (pengeluaran + kategori, atau transfer + rekening tujuan), nominal rencana, catatan
5. Sistem simpan; ringkasan F11 langsung ter-update

### F9: Lihat history
1. User buka menu Planning, pilih bulan lain dari daftar bulan yang sudah punya planning
2. Sistem tampilkan planning bulan itu lengkap dengan status centang dan ringkasannya

### F10: Centang item
1. User centang item di planning
2. Sistem buka modal: pilih rekening sumber, nominal (default = nominal rencana), tanggal (default hari ini),
   biaya admin (khusus transfer, default 0)
3. User simpan. Sistem bikin pengeluaran/transfer sesuai item, item jadi tercentang dan menampilkan nominal realisasi
4. Kalau saldo tidak cukup, sistem tolak (aturan saldo) dan item tetap belum tercentang

### F10: Uncheck item
1. User uncheck item yang sudah tercentang, sistem minta konfirmasi (modal)
2. Sistem hapus transaksi hasil centang (ikut aturan saldo), item kembali belum tercentang

### F12: Kelola template & salin
1. User buka Planning > Template, klik "Tambah template", isi nama (mis. "Lebaran")
2. User buka template, tambah/edit/hapus daftar pemasukan (F19) dan item rutin (field sama seperti item planning)
3. Template dipakai saat bikin planning atau ditambahkan ke bulan yang sudah ada (detail di F17)
4. Sistem salin daftar pemasukan + semua item template ke bulan itu, semua item belum tercentang

### F13: Tambah kategori dari form
1. Di form pemasukan, pengeluaran, item planning, atau item template, user pilih "+ Kategori baru" di dropdown kategori
2. Muncul input nama kategori di bawah dropdown (masih di form yang sama), user isi dan klik "Tambah"
3. Sistem simpan kategori dengan jenis sesuai form, dropdown ter-update dan kategori baru langsung terpilih
4. Isian form lain yang sudah diketik tidak hilang

### F14: Lihat analitik di dashboard
1. Di dashboard (F3), di bawah kartu saldo, user lihat section Analitik untuk bulan ini (pemilih bulan ‹ ›)
2. Grafik garis pemasukan vs pengeluaran per tanggal di bulan itu; hover tanggal untuk lihat nominal
3. Ranking kategori pengeluaran bulan itu, terurut dari terbesar
4. Grafik tren 12 bulan untuk satu kategori pengeluaran; user ganti kategori lewat dropdown
5. Ganti bulan meng-update ketiga grafik tanpa reload halaman

### F15: Import transaksi
1. Di halaman Transaksi, user klik "Import", lalu "Download template" untuk dapat file .xlsx
2. User isi template di Excel/Sheets (satu baris = satu transaksi), lalu upload file-nya
3. Sistem tampilkan preview: semua baris, error per baris, kategori yang akan dibuat baru, dan dampak ke saldo per rekening
4. Kalau ada error, user perbaiki file dan upload ulang. Kalau 0 error, tombol "Import N transaksi" aktif
5. User klik Import; sistem simpan semua baris sekaligus, lalu tampil ringkasan (jumlah baris, kategori baru)

### F16: Lihat heatmap pengeluaran tahunan
1. Di dashboard, di bawah section Analitik (F14), user lihat heatmap tahun ini (pemilih tahun ‹ ›)
2. Baris = kategori pengeluaran, kolom = Jan–Des; makin gelap sel, makin besar pengeluaran
3. Kategori dengan pengeluaran terbesar di tiap bulan ditandai "#1"
4. Hover/tap sel untuk lihat kategori, bulan, dan nominal

### F18: Hapus transaksi massal
1. Di halaman Transaksi, user klik "Hapus massal"
2. Muncul modal: pilih "Semua transaksi" atau "Per bulan" (pilih bulan), dan "Semua rekening" atau satu rekening
3. Sistem tampilkan jumlah transaksi yang akan dihapus dan dampaknya (transaksi hasil centang planning ikut terhapus)
4. User ketik "HAPUS" lalu klik tombol hapus; sistem hapus semuanya sekaligus dan tampil ringkasan jumlah yang terhapus

### F17: Bikin planning bulan baru
1. User buka bulan yang belum punya planning, klik "Buat planning"
2. Pilih sumber: **Template default** (terpilih otomatis kalau ada), template bulanan lain, **Duplikat dari <bulan lalu>**, atau Kosong
3. Sistem bikin planning dengan section bulanan berisi item + pemasukan dari sumber itu; user tinggal sesuaikan

### F17: Tambah event ke bulan
1. Di planning bulan itu, user klik "Tambah event"
2. Pilih template event (mis. "Lebaran") atau "Event baru" (isi nama, mis. "Servis motor"; pemasukan event diisi lewat daftar pemasukan F19)
3. Sistem tambah section event baru beserta item & pemasukannya; pemasukan bulan = pemasukan bulanan + semua event

### F17: Lepas template / hapus event
1. User klik "Lepas template" di section (atau "Hapus event" untuk event tanpa template), konfirmasi di modal
2. Sistem hapus item dan baris pemasukan yang berasal dari template itu; ditolak kalau ada item yang sudah dicentang

### F19: Isi rincian pemasukan
1. Di tiap section planning (dan di detail template), ada list "Pemasukan" dengan tombol "Tambah pemasukan"
2. User isi nama (mis. "Gaji", "Freelance", "THR") dan nominal; bisa edit/hapus kapan saja
3. Total pemasukan section = jumlah semua baris; ringkasan & grafik langsung ter-update

### F20: Lihat grafik planning
1. Di halaman planning bulan: kartu ringkasan bulan berisi bar "Pemasukan vs Rencana"; section bulanan berisi donut Living/Playing/Saving/Sisa
2. Di detail template: grafik yang sama dihitung dari pemasukan & item template (template event hanya bar)
3. Tambah/edit/hapus item atau pemasukan meng-update grafik tanpa reload

### F21: Lihat surplus/minus bulanan
1. Di section Analitik dashboard (F14), user lihat grafik 12 bulan yang berakhir di bulan terpilih
2. Tiap bulan satu bar: ke atas = sisa (surplus), ke bawah = minus; hover untuk lihat pemasukan, pengeluaran, selisih
3. Ganti bulan di pemilih F14 ikut meng-update grafik ini

### F25: Download backup
1. User buka menu Backup, klik "Download backup"
2. Browser mengunduh `keuangan-YYYYMMDD-HHMMSS.sql.gz` berisi semua data

### F25: Restore dari backup
1. Di menu Backup, user pilih file `.sql.gz` hasil F25, klik "Periksa"
2. Sistem validasi file dan tampilkan ringkasan: tanggal backup, jumlah rekening, transaksi, kategori, planning, plan belanja
3. User ketik "RESTORE" lalu klik "Restore"; semua data sekarang diganti isi backup, tampil pesan sukses

### F26: Sesuaikan saldo
1. Di halaman Rekening, user klik "Sesuaikan saldo" di satu rekening
2. Modal menampilkan saldo di aplikasi; user isi saldo sebenarnya (sesuai m-banking)
3. Sistem tampilkan selisih (mis. "−Rp 125.000, dicatat sebagai pengeluaran"); user klik "Simpan"
4. Transaksi penyesuaian tercatat, saldo rekening sama dengan saldo sebenarnya

### F28: Ganti username / password
1. User buka menu Profil
2. Ganti username: isi username baru + password sekarang, klik "Simpan username"
3. Ganti password: isi password baru dan ulangi password baru, klik "Simpan password"
4. Sukses: tampil toast, device lain otomatis logout, device ini tetap login

### F28: Lupa password
1. Admin masuk ke server, jalankan `docker compose exec app /keuangan reset-password`
2. Command mencetak password acak baru sekali; semua sesi logout
3. User login pakai password itu lalu ganti lewat Profil

### F27: Cari transaksi
1. Di halaman Transaksi, user ketik kata di kotak "Cari catatan" (mis. "bensin")
2. Daftar langsung terfilter tanpa reload; bisa digabung filter rekening/jenis/kategori/tanggal

### F24: Tambah transaksi dari bubble
1. Di halaman mana pun, user tap bubble; menu berisi Pemasukan, Pengeluaran, Transfer, Kalkulator
2. User pilih salah satu jenis transaksi; form tambah transaksi (sama dengan F4–F6) muncul di modal, menu tertutup
3. User isi dan simpan (boleh sambil pakai kalkulator + "Pakai"); modal tertutup, toast "Transaksi disimpan.", user tetap di halaman yang sama

### F23: Bikin plan belanja
1. User buka Planning > tab "Belanja", klik "Buat plan belanja", isi nama (mis. "Belanja rumah baru") dan budget
2. User tambah barang: nama, harga, jumlah, link toko (opsional), prioritas (Wajib/Opsional), catatan (opsional)
3. Ringkasan langsung ter-update: budget, total belanja, sisa, peringatan kalau melebihi budget

### F23: Belanja & tandai dibeli
1. User buka plan, klik link barang untuk ke toko (tab baru)
2. Setelah beli, user centang barang -> tertandai dibeli (tanpa bikin transaksi); uncheck untuk membatalkan
3. Plan yang sudah selesai diarsip; bisa dikembalikan atau dihapus

### F22: Pakai kalkulator dari bubble
1. Di halaman mana pun (setelah login), user tap bubble melayang; muncul menu kecil berisi daftar alat, termasuk "Kalkulator"
2. User tap "Kalkulator"; jendela kalkulator muncul, menu tertutup
3. User bisa klik/isi form di luar kalkulator; kalkulator tetap terbuka (termasuk saat pindah halaman)
4. Opsional: user klik input nominal di form (mis. pengeluaran), hitung di kalkulator, klik "Pakai" -> hasil masuk ke input itu
5. Kalkulator baru tertutup saat user klik tombol close (×)

### F17: Kelola template
1. Di Planning > Template, user bikin template dengan tipe **Bulanan** atau **Event**
2. User bisa tandai satu template bulanan sebagai default, dan duplikat template untuk bikin variasi

## 7. Acceptance Criteria
### Aturan saldo (berlaku untuk semua fitur)
- [ ] Saldo rekening tidak boleh kurang dari 0 setelah operasi apa pun
- [ ] Operasi yang membuat saldo < 0 ditolak dan data tidak berubah. Ini termasuk:
      tambah/edit pengeluaran, tambah/edit transfer (jumlah + biaya admin),
      edit/hapus pemasukan, edit/hapus transfer (sisi rekening tujuan),
      dan edit saldo awal rekening
- [ ] Pesan penolakan menyebut rekening dan saldo saat ini,
      mis. "Saldo BCA tidak cukup (saldo: Rp 150.000)"

### F1
- [ ] Akun awal dibuat dari env var saat start pertama (DB belum punya akun); aplikasi gagal start kalau saat itu env var kosong.
      Setelah akun ada di DB, env var tidak dipakai lagi (lihat F28)
- [ ] Tidak ada halaman registrasi
- [ ] Semua halaman selain login wajib login; tanpa sesi diarahkan ke /login
- [ ] Password disimpan dalam bentuk hash, bukan plain text
- [ ] Logout menghapus sesi
- [ ] Salah password 5x berturut-turut dari IP yang sama, login dari IP itu dikunci 1 jam (IP lain tetap bisa login)
- [ ] Jaring pengaman: total 100 login gagal dari semua IP dalam 1 jam -> semua login dikunci 1 jam

### F2
- [ ] Nama bank dan saldo awal wajib diisi; saldo awal boleh 0
- [ ] Rekening yang masih punya transaksi tidak bisa dihapus (tampil pesan alasan)

### F3
- [ ] Saldo rekening = saldo awal + pemasukan - pengeluaran - transfer keluar - biaya admin + transfer masuk
- [ ] Total = jumlah saldo semua rekening
- [ ] Angka tampil format Rupiah (Rp 1.250.000)

### F4 / F5
- [ ] Jumlah wajib > 0, bilangan bulat Rupiah (tanpa desimal)
- [ ] Tanggal default hari ini, bisa diubah
- [ ] Edit/hapus langsung memengaruhi saldo

### F6
- [ ] Rekening asal dan tujuan tidak boleh sama
- [ ] Biaya admin default 0, tercatat ke rekening asal
- [ ] Edit/hapus transfer memengaruhi saldo kedua rekening

### F7
- [ ] Urut dari tanggal terbaru
- [ ] Filter rekening, jenis (pemasukan/pengeluaran/transfer), kategori, rentang tanggal bisa dikombinasikan
- [ ] Filter kategori: satu dropdown berisi semua kategori, dikelompokkan Pemasukan / Pengeluaran; default "Semua kategori".
      Memilih kategori otomatis tidak menampilkan transfer (transfer tidak punya kategori)
- [ ] Paginasi 20 item per halaman

### F8
- [ ] Nama kategori wajib diisi dan unik per jenis
- [ ] Form pemasukan hanya menampilkan kategori pemasukan, form pengeluaran hanya kategori pengeluaran
- [ ] Kategori yang masih dipakai transaksi tidak bisa dihapus (tampil pesan alasan), tapi bisa di-rename
- [ ] Jenis kategori bisa diganti selama belum dipakai transaksi; kalau sudah dipakai, jenis tidak bisa diganti (tampil pesan alasan)
- [ ] Transfer tidak pakai kategori

### F9
- [ ] Satu planning per bulan (bulan + tahun unik)
- [ ] Pemasukan rencana diisi per section (lihat F17) sebagai daftar pemasukan (lihat F19)
- [ ] Item: nama, jenis, nominal rencana > 0 wajib; grup (Living/Playing/Saving) wajib khusus item section bulanan (lihat F17); catatan opsional
- [ ] Jenis pengeluaran wajib pilih kategori pengeluaran; jenis transfer wajib pilih rekening tujuan (tanpa kategori)
- [ ] Grup tetap 3 (Living, Playing, Saving), tidak bisa ditambah/diubah user
- [ ] Planning bulan mana pun (lalu/sekarang/depan) bisa dilihat dan diedit
- [ ] Item yang sudah tercentang tidak bisa diedit/dihapus; harus di-uncheck dulu
- [ ] Planning bulan hanya bisa dihapus kalau tidak ada item tercentang

### F10
- [ ] Centang membuat tepat satu transaksi: pengeluaran (kategori dari item) atau transfer (rekening tujuan dari item),
      catatan transaksi = nama item
- [ ] Nominal dan tanggal bisa diubah saat centang; rekening sumber wajib dipilih
- [ ] Transfer: rekening sumber tidak boleh sama dengan rekening tujuan item
- [ ] Centang tunduk pada aturan saldo; kalau ditolak, tidak ada transaksi dibuat dan item tetap belum tercentang
- [ ] Uncheck menghapus transaksi hasil centang (tunduk pada aturan saldo)
- [ ] Hapus transaksi hasil centang lewat riwayat (F7) otomatis membuat item kembali belum tercentang
- [ ] Edit transaksi hasil centang lewat riwayat langsung tercermin di nominal realisasi item
- [ ] Item tercentang menampilkan nominal rencana dan realisasi

### F11
- [ ] Berlaku untuk section **bulanan** saja (lihat F17): per grup tampil total nominal rencana dan persen =
      total rencana grup / pemasukan section bulanan x 100, dibulatkan 1 desimal. Item event tidak ikut persen grup
- [ ] Persen dihitung dari nominal **rencana** (bukan realisasi)
- [ ] Tampil total rencana semua grup dan sisa = pemasukan rencana - total rencana
- [ ] Kalau total rencana > pemasukan rencana: tampil peringatan "Rencana melebihi pemasukan Rp X"; planning tetap bisa disimpan
- [ ] Kalau pemasukan rencana 0: persen tampil "-" (tidak error bagi nol)

### F12
- [ ] Bisa ada banyak template; tiap template punya nama (wajib, unik), daftar pemasukan (F19), dan daftar item
      (field sama dengan item planning, tanpa status centang)
- [ ] CRUD template: buat, rename, hapus (hapus template tidak memengaruhi planning hasil salinan)
- [ ] Menerapkan template ke bulan diatur di F17 (bisa lebih dari satu template per bulan)
- [ ] Template boleh kosong (tanpa item); menerapkan template kosong hanya menambah daftar pemasukan template
- [ ] Hasil salin independen: ubah template tidak mengubah planning yang sudah dibuat, dan sebaliknya

### F13
- [ ] Tersedia di semua form yang punya pilihan kategori: pemasukan, pengeluaran, item planning (jenis pengeluaran),
      item template planning (jenis pengeluaran)
- [ ] Jenis kategori otomatis mengikuti form (form pemasukan -> kategori pemasukan, lainnya -> pengeluaran), user tidak memilih jenis
- [ ] Aturan sama dengan F8: nama wajib dan unik per jenis; kalau duplikat, tampil pesan error di bawah input dan tidak ada yang tersimpan
- [ ] Setelah berhasil: kategori baru muncul di dropdown dan otomatis terpilih, input nama tertutup
- [ ] Isian lain di form (nominal, tanggal, rekening, catatan) tidak hilang
- [ ] Kategori baru juga langsung muncul di menu Kategori (F8)

### F14
- [ ] Section Analitik ada di dashboard (F3), di bawah kartu saldo; kartu saldo & transaksi terakhir tetap ada
- [ ] Pemilih bulan default bulan ini; ganti bulan meng-update semua grafik F14 (kartu saldo tidak ikut berubah)
- [ ] Grafik harian: dua garis (pemasukan, pengeluaran), satu titik per tanggal di bulan itu termasuk tanggal tanpa transaksi (nilai 0)
- [ ] Pengeluaran = transaksi pengeluaran + biaya admin transfer. Transfer (jumlah pokok) tidak dihitung sebagai pemasukan/pengeluaran
- [ ] Ranking kategori: semua kategori pengeluaran yang punya transaksi di bulan itu, urut nominal terbesar, tampil nominal + persen dari total pengeluaran bulan itu;
      biaya admin transfer tampil sebagai baris "Biaya admin transfer" kalau > 0; lebih dari 10 baris -> sisanya digabung "Lainnya"
- [ ] Tren kategori: total per bulan untuk 12 bulan yang berakhir di bulan terpilih; default kategori = peringkat 1 di ranking bulan itu
- [ ] Dropdown tren berisi semua kategori pengeluaran; bulan tanpa transaksi bernilai 0
- [ ] Setiap grafik punya tooltip saat hover/tap dan tombol "Lihat tabel" yang menampilkan data yang sama dalam tabel
- [ ] Empty state: bulan tanpa transaksi menampilkan "Belum ada transaksi di <bulan>" sebagai ganti grafik
- [ ] Nominal di tooltip, tabel, dan ranking pakai format Rupiah

### F15
- [ ] Template .xlsx di-generate aplikasi: sheet "Transaksi" (header kolom) + sheet "Petunjuk";
      kolom Jenis dan Rekening punya dropdown (data validation) berisi pilihan yang valid saat template diunduh
- [ ] Kolom: Tanggal, Jenis (Pemasukan/Pengeluaran), Rekening, Kategori, Jumlah, Catatan (opsional)
- [ ] Tanggal diterima sebagai sel tanggal Excel atau teks DD/MM/YYYY; Jumlah bilangan bulat > 0 (sel angka, atau teks dengan titik ribuan)
- [ ] Rekening harus sudah ada (dicocokkan dengan label rekening di aplikasi, tidak case-sensitive); rekening tidak dibuat otomatis
- [ ] Kategori yang belum ada dibuat otomatis dengan jenis sesuai baris, ditandai "baru" di preview; dibuat saat Import, bukan saat preview
- [ ] Hanya file .xlsx, maksimal 5 MB dan 2.000 baris; baris kosong diabaikan
- [ ] Preview menampilkan error per baris (nomor baris Excel + alasan); tombol Import hanya aktif kalau 0 error
- [ ] Preview menampilkan saldo akhir per rekening setelah import; baris yang membuat saldo akhir rekening < 0 jadi error (aturan saldo)
- [ ] Peringatan (bukan error) kalau baris persis sama dengan transaksi yang sudah ada (tanggal, jenis, rekening, kategori, jumlah, catatan)
- [ ] Import all-or-nothing: semua baris masuk dalam satu DB transaction; kalau gagal (mis. saldo berubah sejak preview), tidak ada yang tersimpan dan user diminta upload ulang
- [ ] Preview kedaluwarsa setelah 30 menit; Import dari preview kedaluwarsa ditolak dengan pesan minta upload ulang
- [ ] Transaksi hasil import sama seperti transaksi manual (bisa diedit/dihapus di riwayat F7)

### F16
- [ ] Pemilih tahun default tahun ini; ganti tahun hanya meng-update heatmap (section lain tidak berubah)
- [ ] Kolom Jan–Des tahun kalender; bulan yang belum lewat tampil kosong (bukan 0)
- [ ] Baris: kategori pengeluaran yang punya transaksi di tahun itu + "Biaya admin transfer" kalau > 0
      (definisi pengeluaran sama dengan F14), urut total setahun terbesar; lebih dari 15 baris -> sisanya digabung "Lainnya"
- [ ] Ada kolom Total per kategori (kanan) dan baris Total per bulan (bawah)
- [ ] Intensitas warna 5 tingkat relatif terhadap sel terbesar di tahun itu; sel 0 tampil paling terang
- [ ] Di tiap bulan yang ada pengeluaran, sel terbesar ditandai "#1"; kalau seri, semua yang seri ditandai
- [ ] Hover/tap sel menampilkan kategori, bulan, dan nominal Rupiah
- [ ] Nilai tetap bisa dibaca tanpa warna: heatmap berupa tabel HTML dengan nominal ringkas di tiap sel (mis. "1,2jt")
- [ ] Empty state: tahun tanpa pengeluaran tampil "Belum ada pengeluaran di <tahun>"

### F18
- [ ] Pilihan waktu: "Semua transaksi" atau "Per bulan" (satu bulan kalender, berdasarkan tanggal transaksi)
- [ ] Pilihan rekening: "Semua rekening" atau satu rekening; satu rekening mencakup transaksi di rekening itu
      termasuk transfer masuk & keluar (sama dengan filter rekening F7). Semua jenis ikut (pemasukan, pengeluaran, transfer)
- [ ] Sebelum hapus, modal menampilkan jumlah transaksi yang akan dihapus; kalau 0, tombol hapus tidak aktif
- [ ] Konfirmasi wajib mengetik "HAPUS"; tanpa itu request ditolak dan tidak ada yang terhapus
- [ ] All-or-nothing dalam satu DB transaction dan ikut aturan saldo: kalau setelah hapus ada rekening yang saldonya < 0
      (mis. hapus pemasukan di satu bulan padahal pengeluaran bulan lain bergantung padanya), semua dibatalkan dan tampil pesan rekening + saldo
- [ ] Hapus semua transaksi (semua waktu, semua rekening) tidak pernah ditolak karena saldo (saldo kembali ke saldo awal yang selalu >= 0).
      Hapus transfer satu rekening ikut mengubah saldo rekening pasangannya, jadi tetap dicek
- [ ] Rekening, kategori, planning, dan template tidak ikut terhapus; item planning yang transaksinya terhapus kembali belum tercentang (sama dengan F10)
- [ ] Setelah berhasil: tampil "N transaksi dihapus" dan daftar riwayat ter-update; tidak ada undo

### F17
Struktur planning
- [ ] Planning satu bulan terdiri dari tepat 1 section **bulanan** dan 0..n section **event**
- [ ] Section bulanan: item wajib punya grup (Living/Playing/Saving), jenis pengeluaran atau transfer
- [ ] Section event: item tanpa grup, jenis pengeluaran (wajib kategori) atau transfer (wajib rekening tujuan), sama seperti bulanan
- [ ] Tiap section punya nama dan daftar pemasukan sendiri (F19); nama section unik dalam satu bulan
- [ ] Tampilan per section (bulanan dulu, lalu event urut dibuat); di section bulanan item dikelompokkan per grup,
      di section event item tampil sebagai satu list
- [ ] Tiap section punya tombol tambah item sendiri

Template
- [ ] Template punya tipe Bulanan atau Event (dipilih saat buat, tidak bisa diubah setelah punya item);
      item template event mengikuti aturan item event (tanpa grup, jenis pengeluaran atau transfer)
- [ ] Maksimal satu template bulanan ditandai **default**; menandai yang lain otomatis melepas default sebelumnya
- [ ] Duplikat template: membuat template baru "<nama> (salinan)" dengan tipe, semua baris pemasukan, dan semua item yang sama
- [ ] Template bisa dipakai berulang tanpa batas; perubahan di planning tidak mengubah template, dan sebaliknya

Membuat planning bulan
- [ ] Sumber: template default (terpilih otomatis kalau ada) / template bulanan lain / duplikat dari bulan sebelumnya / kosong
- [ ] Duplikat dari bulan sebelumnya: menyalin section bulanan (semua baris pemasukan + semua item, dengan nominal terakhir yang sudah disesuaikan),
      semua item belum tercentang; section event **tidak** ikut disalin. Opsi tidak tampil kalau bulan sebelumnya tidak punya planning

Menerapkan & melepas template
- [ ] Template bulanan diterapkan ke section bulanan: item dan baris pemasukan template ditambahkan ke section;
      dalam satu bulan hanya satu template bulanan yang bisa diterapkan (harus dilepas dulu untuk ganti)
- [ ] Template event diterapkan sebagai section event baru (nama, pemasukan, dan item dari template); template event yang sama tidak bisa diterapkan dua kali di bulan yang sama
- [ ] Event ad-hoc (tanpa template) bisa dibuat langsung di bulan itu
- [ ] Lepas template / hapus event ditolak kalau ada item dari template/event itu yang sudah dicentang
- [ ] Lepas template bulanan: hapus item dan baris pemasukan yang berasal dari template itu (item & pemasukan tambahan manual tetap ada)
- [ ] Hapus template dari menu Template tidak memengaruhi planning; section/item tetap ada dengan nama terakhir

Ringkasan (memperluas F11)
- [ ] Section bulanan: ringkasan F11 (persen grup dari pemasukan section bulanan, sisa, peringatan)
- [ ] Tiap section event: total rencana, pemasukan event, sisa, dan peringatan kalau total > pemasukan event; tanpa persen grup
- [ ] Ringkasan bulan: total pemasukan semua section, total rencana semua section, sisa, peringatan kalau over
- [ ] Centang/uncheck item event sama seperti F10 (bikin/hapus pengeluaran atau transfer sesuai jenis item)

### F19
- [ ] Baris pemasukan: nama wajib (maks 100 karakter), nominal bilangan bulat Rupiah > 0; nama boleh sama dalam satu section
- [ ] Berlaku di semua section (bulanan & event) dan semua template (bulanan & event)
- [ ] Pemasukan section/template = jumlah semua barisnya; tanpa baris = 0. Dipakai oleh semua ringkasan F11/F17 dan grafik F20
- [ ] Hanya rencana: tidak bisa dicentang dan tidak membuat transaksi; bisa diedit/dihapus kapan saja (tidak terkunci oleh item tercentang)
- [ ] Terapkan template menyalin semua baris pemasukannya (ditandai asal template); lepas template menghapus baris itu saja, baris manual tetap
- [ ] Duplikat template & duplikat dari bulan lalu ikut menyalin semua baris pemasukan
- [ ] Data lama: pemasukan section/template yang > 0 jadi satu baris bernama "Pemasukan" dengan nominal yang sama
- [ ] Form ubah section/template dan form event ad-hoc tidak lagi punya input pemasukan (cukup nama)

### F20
- [ ] Section bulanan: donut 4 segmen Living, Playing, Saving, Sisa, dari pemasukan section bulanan; persen sama dengan F11
- [ ] Kalau total rencana > pemasukan: segmen Sisa hilang, segmen grup dibagi proporsional terhadap total rencana, tengah donut menampilkan "Lebih Rp X" dan peringatan F11 tetap tampil
- [ ] Kalau pemasukan 0 dan belum ada item: donut diganti teks "Isi pemasukan dan item untuk melihat grafik"
- [ ] Kartu ringkasan bulan: bar horizontal dua batang "Pemasukan" dan "Rencana" (total semua section) dengan nominal; sisa/lebih tampil di bawahnya
- [ ] Section event tidak punya donut (tanpa grup); tetap teks ringkasan F17
- [ ] Detail template bulanan: donut + bar dari pemasukan & item template; template event: bar saja
- [ ] Grafik ter-update setelah tambah/edit/hapus/centang/uncheck item dan tambah/edit/hapus pemasukan, tanpa reload halaman
- [ ] Tiap grafik punya legenda (nama + persen + nominal), tooltip, dan "Lihat tabel"; identitas tidak bergantung warna saja

### F21
- [ ] Ada di section Analitik dashboard, ikut pemilih bulan F14: 12 bulan yang berakhir di bulan terpilih
- [ ] Per bulan: pemasukan, pengeluaran (definisi sama dengan F14: pengeluaran + biaya admin transfer; transfer pokok tidak dihitung), selisih = pemasukan - pengeluaran
- [ ] Bar dari garis 0: selisih >= 0 ke atas (surplus), < 0 ke bawah (minus); bulan tanpa transaksi bernilai 0
- [ ] Bulan berjalan diberi label "(berjalan)" karena datanya belum lengkap
- [ ] Di atas grafik: "N dari 12 bulan minus" dan total selisih 12 bulan
- [ ] Tooltip & "Lihat tabel": bulan, pemasukan, pengeluaran, selisih (format Rupiah, minus pakai tanda "−")
- [ ] Data dari transaksi realisasi, bukan planning

### F22
Bubble
- [ ] Tampil di semua halaman setelah login (tidak di halaman login), di atas konten; tidak menutupi bottom nav di HP
- [ ] Bisa digeser (mouse & sentuh); dilepas -> menempel ke tepi kiri/kanan terdekat; posisi diingat di browser itu (tetap setelah reload)
- [ ] Geser tidak dianggap klik (ambang ±5px); tap/klik membuka/menutup menu
- [ ] Menu berisi daftar alat (isi & urutan: lihat F24); tertutup kalau klik di luar menu, Esc, atau tap bubble lagi

Kalkulator
- [ ] Tidak tertutup saat klik di luar, Esc, submit form, atau modal lain ditutup; hanya tertutup lewat tombol close (×)
- [ ] Halaman di luar kalkulator tetap bisa diklik/diketik selama kalkulator terbuka, termasuk saat modal form (mis. tambah pengeluaran) terbuka
- [ ] Tetap terbuka dengan angka yang sama setelah pindah halaman/reload di tab yang sama; tertutup -> isinya di-reset
- [ ] Bisa digeser lewat header di desktop; posisi diingat. HP (< 1024px): tampil sebagai panel bawah di atas bottom nav, tidak digeser
- [ ] Tombol: 0–9, 000, koma, + − × ÷, %, C (hapus semua), ⌫ (hapus 1 karakter), =
- [ ] × dan ÷ dihitung sebelum + dan − ; % mengikuti kalkulator iPhone (50% = 0,5; 200.000 + 10% = 220.000)
- [ ] Tampilan: ekspresi (kecil, di atas) + hasil (besar), format Indonesia (titik ribuan, koma desimal), maksimal 15 digit
- [ ] Bagi nol / hasil tidak valid tampil "Error"; tombol apa pun setelahnya mulai hitungan baru
- [ ] Keyboard (angka, + - * /, Enter, Backspace, Esc = C) hanya berlaku saat fokus di dalam kalkulator, tidak mengganggu ketikan di form
- [ ] "Pakai": mengisi input nominal terakhir yang difokus user (input uang mana pun: jumlah, nominal, biaya admin, saldo awal) dengan hasil dibulatkan ke Rupiah;
      nonaktif dengan keterangan "Klik input nominal dulu" kalau belum ada input terpilih atau input itu sudah hilang, dan nonaktif kalau hasil <= 0 atau "Error"
- [ ] Setelah "Pakai", isi form lain tidak berubah dan validasi form tetap jalan seperti diketik manual

### F23
Plan
- [ ] Plan belanja berdiri sendiri (tidak terikat bulan); bisa banyak plan sekaligus
- [ ] Plan: nama wajib, unik, maks 100 karakter; budget bilangan bulat Rupiah >= 0
- [ ] CRUD plan: buat, ubah nama/budget, hapus (konfirmasi modal; barang ikut terhapus)
- [ ] Arsip / kembalikan dari arsip; list default menampilkan plan aktif (urut terakhir diubah), tab "Arsip" untuk yang diarsip.
      Plan arsip tetap bisa dibuka, tapi read-only (tidak bisa tambah/edit/centang barang) sampai dikembalikan
- [ ] Kartu plan di list: nama, budget, total belanja, sisa, progres "3/10 dibeli"

Barang
- [ ] Field: nama (wajib, maks 150), harga satuan (bilangan bulat Rupiah > 0, maks 1 triliun), jumlah (bilangan bulat 1–9.999, default 1),
      link (opsional), prioritas Wajib/Opsional (default Wajib), catatan (opsional, maks 255)
- [ ] Subtotal = harga × jumlah
- [ ] Link: hanya `http://` atau `https://`, maks 2.048 karakter; selain itu ditolak "Link harus diawali http:// atau https://".
      Tampil sebagai nama domain (mis. "tokopedia.com"), buka di tab baru. Aplikasi tidak pernah mengakses link itu
- [ ] Urutan tampil: Wajib dulu lalu Opsional, dalam grup urut dibuat
- [ ] Centang = tandai dibeli; uncheck = batal. Tidak membuat/menghapus transaksi apa pun
- [ ] Barang dibeli tetap bisa diedit/dihapus

Ringkasan
- [ ] Budget, total belanja (semua barang), sisa = budget - total; kalau total > budget: peringatan "Belanja melebihi budget Rp X" (plan tetap bisa disimpan)
- [ ] Total Wajib dan total Opsional; kalau total > budget tapi total Wajib <= budget: info "Budget cukup untuk barang Wajib, sisa Rp X untuk Opsional"
- [ ] Sudah dibeli: total subtotal barang dibeli + "N dari M barang"; belum dibeli: total sisanya
- [ ] Bar "Budget vs Belanja" (pola bar F20); ringkasan & bar ter-update tanpa reload setelah tambah/edit/hapus/centang barang dan ubah budget
- [ ] Empty state plan tanpa barang: "Belum ada barang" + tombol "Tambah barang"

### F24
- [ ] Menu bubble berisi 4 item berurutan: Pemasukan, Pengeluaran, Transfer, Kalkulator
- [ ] Tiap shortcut membuka form tambah transaksi jenis itu dalam modal di halaman saat ini (tanpa pindah halaman); menu tertutup
- [ ] Form, validasi, aturan saldo, dan tambah kategori cepat (F13) sama persis dengan form di halaman Transaksi (satu form yang sama)
- [ ] Sukses: modal tertutup + toast "Transaksi disimpan."; kalau halaman yang terbuka Dashboard, Transaksi, Rekening, atau Kategori,
      halaman di-refresh supaya saldo/daftar ter-update. Halaman lain tidak di-refresh
- [ ] Gagal validasi / saldo tidak cukup: pesan error di form, modal tetap terbuka, isian tidak hilang
- [ ] Kalau ada modal lain yang sedang terbuka, shortcut transaksi nonaktif (Kalkulator tetap bisa dibuka)
- [ ] Belum ada rekening: shortcut tetap membuka form dengan perilaku yang sama seperti di halaman Transaksi
- [ ] Kalkulator yang sedang terbuka tetap terbuka dan bisa mengisi input jumlah/biaya admin lewat "Pakai"

### F25
Download
- [ ] Menu "Backup" di sidebar (di atas Keluar) dan di header HP
- [ ] File `.sql.gz` berisi struktur + data semua tabel aplikasi dan versi migration; data sesi login dan akun (F28) tidak ikut,
      jadi restore tidak mengubah username/password dan tidak me-logout user
- [ ] File bisa di-restore manual lewat `mysql` (cara di README) maupun lewat aplikasi
- [ ] Data konsisten walaupun ada transaksi baru saat backup berjalan (snapshot)
- [ ] Respons tidak di-cache browser/proxy

Restore
- [ ] Hanya menerima file `.sql.gz` hasil F25 (header backup keuangan dikenali); file lain ditolak "File bukan backup keuangan"
- [ ] Maks 20 MB terkompresi (dan maks 200 MB setelah diekstrak); lebih -> ditolak dengan pesan
- [ ] Versi migration backup harus sama dengan versi aplikasi sekarang; beda -> ditolak dengan pesan
      "Backup dari versi aplikasi berbeda, restore manual lewat mysql (lihat README)"
- [ ] Isi file tidak dijalankan sebagai SQL bebas: hanya data untuk tabel & kolom aplikasi yang dikenali; selain itu file ditolak
- [ ] Periksa dulu (tanpa mengubah data): ringkasan jumlah data + tanggal backup; tombol Restore aktif setelah periksa sukses
- [ ] Konfirmasi wajib ketik "RESTORE"; modal menyarankan "Download backup data sekarang dulu" (tombol download)
- [ ] All-or-nothing: gagal di tengah -> data lama utuh
- [ ] Setelah restore: user tetap login, tampil "Restore selesai: N transaksi, M rekening"; halaman lain menampilkan data hasil restore
- [ ] Hasil periksa kedaluwarsa setelah 30 menit (sama dengan F15), restore dari periksa kedaluwarsa ditolak

### F26
- [ ] Tombol "Sesuaikan saldo" di tiap rekening (halaman Rekening)
- [ ] Input saldo sebenarnya: bilangan bulat Rupiah >= 0; tanggal transaksi = hari ini (bisa diubah lewat edit di riwayat)
- [ ] Selisih = saldo sebenarnya - saldo di aplikasi; tampil live saat mengetik beserta jenis yang akan dicatat
- [ ] Selisih > 0 -> pemasukan, < 0 -> pengeluaran (nilai absolut); selisih 0 -> ditolak "Saldo sudah sesuai"
- [ ] Kategori "Penyesuaian saldo" sesuai jenis; dibuat otomatis kalau belum ada (dicari per nama + jenis)
- [ ] Catatan default "Penyesuaian saldo", boleh diubah
- [ ] Selisih dihitung ulang di server dari saldo terkunci saat simpan (bukan angka dari browser), jadi saldo akhir selalu = saldo sebenarnya
- [ ] Transaksi penyesuaian = transaksi biasa: tampil di riwayat, bisa diedit/dihapus, ikut analitik F14/F16/F21

### F27
- [ ] Kotak "Cari catatan" di atas filter riwayat; mencari di catatan transaksi saja
- [ ] Tidak case-sensitive, cocok sebagian (mis. "bens" menemukan "Bensin motor"); karakter `%` dan `_` dianggap huruf biasa
- [ ] Maks 100 karakter; spasi di awal/akhir diabaikan; kosong = tanpa filter cari
- [ ] Bisa digabung dengan semua filter F7; paginasi & URL (`?q=`) ikut, jadi bisa di-bookmark / reload
- [ ] Hasil ter-update saat mengetik (jeda ±300ms) tanpa reload halaman
- [ ] Tidak ada hasil: "Tidak ada transaksi dengan catatan “<kata>”"

### F28
- [ ] Username & password hash disimpan di DB (satu akun); login membaca dari DB
- [ ] Start pertama (belum ada akun): akun dibuat dari `APP_USERNAME` + `APP_PASSWORD_HASH`. Akun sudah ada: env var diabaikan
      (kalau masih diisi, log info "APP_USERNAME/APP_PASSWORD_HASH diabaikan, akun sudah ada di DB")
- [ ] Menu "Profil" di sidebar (di atas Backup) dan ikon di header HP; halaman menampilkan username sekarang
- [ ] Ganti username: 3–50 karakter, hanya huruf, angka, titik, minus, underscore; wajib password sekarang; sama dengan username lama -> ditolak
- [ ] Ganti password: cukup password baru + ulangi (tanpa password sekarang, keputusan user); password baru 12–72 karakter (batas bcrypt 72 byte, dihitung byte);
      ulangi harus sama; sama dengan password lama -> ditolak "Password baru harus beda dari password lama"
- [ ] Ganti username: password sekarang salah -> 422 "Password sekarang salah", tidak ada yang berubah
- [ ] POST ganti username/password kena rate limit yang sama dengan POST /login (5/menit per IP)
- [ ] Sukses ganti username atau password: semua sesi lain dihapus, sesi saat ini tetap; toast "Username diganti" / "Password diganti"
- [ ] Input password pakai `type="password"` + `autocomplete` yang benar (`current-password` di form username, `new-password` di form password); form tidak mengisi ulang password setelah error
- [ ] Command `reset-password`: buat password acak 20 karakter (crypto/rand), simpan hash-nya, cetak password sekali ke stdout,
      hapus semua sesi. Opsi `--username <baru>` sekalian ganti username. Tidak butuh login
- [ ] Password dan hash tidak pernah ditulis ke log

## 8. Non-Functional
- Performa: halaman tampil < 500ms untuk data sampai 10.000 transaksi
- Performa import (F15): commit 2.000 baris (maksimal per file) < 3 detik
- Keamanan: password di-hash, sesi pakai cookie HttpOnly, proteksi CSRF di semua form
- Ketahanan: rate limit per IP di semua request (selain static & healthz), lebih ketat di POST /login;
  kelebihan request dibalas 429 + `Retry-After`. Timeout server & batas ukuran body request
- Akurasi: uang disimpan sebagai integer (Rupiah), tidak pakai float
- Platform: browser modern desktop & HP (responsive)
- Deploy: jalan di localhost / jaringan lokal

## 9. Pertanyaan Terbuka
- Tidak ada.
