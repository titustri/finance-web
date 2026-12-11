package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"keuangan/internal/middleware"
	"keuangan/internal/service"
	"keuangan/web"
)

type AuthService interface {
	Login(ctx context.Context, ip, username, password string) (service.Session, error)
	Logout(ctx context.Context, token string) error
	ValidateSession(ctx context.Context, token string) error
	Username(ctx context.Context) (string, error)
	GantiUsername(ctx context.Context, token, usernameBaru, passwordSekarang string) error
	GantiPassword(ctx context.Context, token, baru, ulang string) error
}

type Deps struct {
	DB           Pinger
	Auth         AuthService
	Rekening     RekeningService
	Kategori     KategoriService
	Transaksi    TransaksiService
	Planning     PlanningService
	Template     TemplateService
	Analitik     AnalitikService
	Import       ImportService
	Belanja      BelanjaService
	Backup       BackupService
	Render       *web.Renderer
	RateLimit    *middleware.RateLimit
	SecureCookie bool
}

func NewRouter(d Deps) http.Handler {
	a := &authHandler{svc: d.Auth, render: d.Render, secureCookie: d.SecureCookie}

	dash := &dashboardHandler{rekening: d.Rekening, transaksi: d.Transaksi, kategori: d.Kategori, analitik: d.Analitik, render: d.Render}
	rek := &rekeningHandler{svc: d.Rekening, transaksi: d.Transaksi, render: d.Render}
	kat := &kategoriHandler{svc: d.Kategori, render: d.Render}
	pln := &planningHandler{svc: d.Planning, template: d.Template, rekening: d.Rekening, kategori: d.Kategori, render: d.Render}
	tpl := &templateHandler{svc: d.Template, planning: pln, render: d.Render}
	imp := &importHandler{svc: d.Import, rekening: d.Rekening, render: d.Render}
	blj := &belanjaHandler{svc: d.Belanja, render: d.Render}
	bak := &backupHandler{svc: d.Backup, render: d.Render}
	prf := &profilHandler{svc: d.Auth, render: d.Render}
	trx := &transaksiHandler{svc: d.Transaksi, rekening: d.Rekening, kategori: d.Kategori, render: d.Render}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(web.FS))
	mux.HandleFunc("GET /healthz", Healthz(d.DB))
	mux.HandleFunc("GET /login", a.loginPage)
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("POST /logout", a.logout)
	mux.HandleFunc("GET /{$}", dash.show)
	mux.HandleFunc("GET /analitik", dash.analitikBulan)
	mux.HandleFunc("GET /analitik/tren", dash.tren)
	mux.HandleFunc("GET /analitik/tahunan", dash.tahunan)
	mux.HandleFunc("GET /rekening", rek.list)
	mux.HandleFunc("GET /rekening/new", rek.newForm)
	mux.HandleFunc("POST /rekening", rek.create)
	mux.HandleFunc("GET /rekening/{id}/edit", rek.editForm)
	mux.HandleFunc("PUT /rekening/{id}", rek.update)
	mux.HandleFunc("DELETE /rekening/{id}", rek.delete)
	mux.HandleFunc("GET /rekening/{id}/sesuaikan", rek.sesuaikanForm)
	mux.HandleFunc("GET /rekening/{id}/sesuaikan/selisih", rek.sesuaikanSelisih)
	mux.HandleFunc("POST /rekening/{id}/sesuaikan", rek.sesuaikan)
	mux.HandleFunc("GET /kategori", kat.list)
	mux.HandleFunc("GET /kategori/new", kat.newForm)
	mux.HandleFunc("POST /kategori", kat.create)
	mux.HandleFunc("POST /kategori/cepat", kat.createCepat)
	mux.HandleFunc("GET /kategori/{id}/edit", kat.editForm)
	mux.HandleFunc("PUT /kategori/{id}", kat.update)
	mux.HandleFunc("DELETE /kategori/{id}", kat.delete)
	mux.HandleFunc("GET /transaksi", trx.list)
	mux.HandleFunc("GET /transaksi/new", trx.newForm)
	mux.HandleFunc("GET /transaksi/hapus-massal", trx.hapusMassalModal)
	mux.HandleFunc("POST /transaksi/hapus-massal", trx.hapusMassal)
	mux.HandleFunc("GET /transaksi/import", imp.page)
	mux.HandleFunc("GET /transaksi/import/template", imp.template)
	mux.HandleFunc("POST /transaksi/import", imp.upload)
	mux.HandleFunc("POST /transaksi/import/{import_id}", imp.commit)
	mux.HandleFunc("GET /profil", prf.page)
	mux.HandleFunc("POST /profil/username", prf.gantiUsername)
	mux.HandleFunc("POST /profil/password", prf.gantiPassword)
	mux.HandleFunc("GET /backup", bak.page)
	mux.HandleFunc("GET /backup/download", bak.download)
	mux.HandleFunc("POST /backup/restore", bak.periksa)
	mux.HandleFunc("POST /backup/restore/{restore_id}", bak.restore)
	mux.HandleFunc("POST /transaksi", trx.create)
	mux.HandleFunc("GET /transaksi/{id}/edit", trx.editForm)
	mux.HandleFunc("PUT /transaksi/{id}", trx.update)
	mux.HandleFunc("DELETE /transaksi/{id}", trx.delete)
	mux.HandleFunc("GET /planning", pln.index)
	mux.HandleFunc("GET /planning/{bulan}", pln.show)
	mux.HandleFunc("POST /planning/{bulan}", pln.create)
	mux.HandleFunc("DELETE /planning/{bulan}", pln.delete)
	mux.HandleFunc("POST /planning/{bulan}/event", pln.tambahEvent)
	mux.HandleFunc("POST /planning/{bulan}/template", pln.terapkan)
	mux.HandleFunc("PUT /planning/section/{id}", pln.updateSection)
	mux.HandleFunc("DELETE /planning/section/{id}", pln.hapusSection)
	mux.HandleFunc("DELETE /planning/section/{id}/template", pln.lepas)
	mux.HandleFunc("GET /planning/section/{id}/item/new", pln.newItemForm)
	mux.HandleFunc("POST /planning/section/{id}/item", pln.createItem)
	mux.HandleFunc("GET /planning/section/{id}/pemasukan/new", pln.newPemasukanForm)
	mux.HandleFunc("POST /planning/section/{id}/pemasukan", pln.createPemasukan)
	mux.HandleFunc("GET /planning/pemasukan/{id}/edit", pln.editPemasukanForm)
	mux.HandleFunc("PUT /planning/pemasukan/{id}", pln.updatePemasukan)
	mux.HandleFunc("DELETE /planning/pemasukan/{id}", pln.deletePemasukan)
	mux.HandleFunc("GET /planning/item/{id}/edit", pln.editItemForm)
	mux.HandleFunc("PUT /planning/item/{id}", pln.updateItem)
	mux.HandleFunc("DELETE /planning/item/{id}", pln.deleteItem)
	mux.HandleFunc("GET /planning/item/{id}/centang", pln.centangForm)
	mux.HandleFunc("POST /planning/item/{id}/centang", pln.centang)
	mux.HandleFunc("DELETE /planning/item/{id}/centang", pln.uncheck)
	mux.HandleFunc("GET /planning/template", tpl.list)
	mux.HandleFunc("GET /planning/template/new", tpl.newForm)
	mux.HandleFunc("POST /planning/template", tpl.create)
	mux.HandleFunc("GET /planning/template/{id}", tpl.detail)
	mux.HandleFunc("GET /planning/template/{id}/edit", tpl.editForm)
	mux.HandleFunc("PUT /planning/template/{id}", tpl.update)
	mux.HandleFunc("DELETE /planning/template/{id}", tpl.delete)
	mux.HandleFunc("POST /planning/template/{id}/duplikat", tpl.duplikat)
	mux.HandleFunc("POST /planning/template/{id}/default", tpl.setDefault)
	mux.HandleFunc("GET /planning/template/{id}/pemasukan/new", tpl.newPemasukanForm)
	mux.HandleFunc("POST /planning/template/{id}/pemasukan", tpl.createPemasukan)
	mux.HandleFunc("GET /planning/template/pemasukan/{id}/edit", tpl.editPemasukanForm)
	mux.HandleFunc("PUT /planning/template/pemasukan/{id}", tpl.updatePemasukan)
	mux.HandleFunc("DELETE /planning/template/pemasukan/{id}", tpl.deletePemasukan)
	mux.HandleFunc("GET /planning/template/{id}/item/new", tpl.newItemForm)
	mux.HandleFunc("POST /planning/template/{id}/item", tpl.createItem)
	mux.HandleFunc("GET /planning/template/item/{id}/edit", tpl.editItemForm)
	mux.HandleFunc("PUT /planning/template/item/{id}", tpl.updateItem)
	mux.HandleFunc("DELETE /planning/template/item/{id}", tpl.deleteItem)
	mux.HandleFunc("GET /belanja", blj.list)
	mux.HandleFunc("GET /belanja/new", blj.newForm)
	mux.HandleFunc("POST /belanja", blj.create)
	mux.HandleFunc("GET /belanja/{id}", blj.detail)
	mux.HandleFunc("GET /belanja/{id}/edit", blj.editForm)
	mux.HandleFunc("PUT /belanja/{id}", blj.update)
	mux.HandleFunc("DELETE /belanja/{id}", blj.delete)
	mux.HandleFunc("POST /belanja/{id}/arsip", blj.arsipkan)
	mux.HandleFunc("POST /belanja/{id}/kembalikan", blj.kembalikan)
	mux.HandleFunc("GET /belanja/{id}/item/new", blj.newItemForm)
	mux.HandleFunc("POST /belanja/{id}/item", blj.createItem)
	mux.HandleFunc("GET /belanja/item/{id}/edit", blj.editItemForm)
	mux.HandleFunc("PUT /belanja/item/{id}", blj.updateItem)
	mux.HandleFunc("DELETE /belanja/item/{id}", blj.deleteItem)
	mux.HandleFunc("POST /belanja/item/{id}/dibeli", blj.tandaiDibeli)
	mux.HandleFunc("DELETE /belanja/item/{id}/dibeli", blj.batalDibeli)

	return d.RateLimit.Handler(middleware.BatasBody(http.NewCrossOriginProtection().Handler(middleware.RequireAuth(d.Auth, mux))))
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// redirect: htmx pakai header HX-Redirect, navigasi biasa pakai 303.
func redirect(w http.ResponseWriter, r *http.Request, url string) {
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", url)
		return
	}
	http.Redirect(w, r, url, http.StatusSeeOther)
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request gagal", "method", r.Method, "path", r.URL.Path, "err", err)
	http.Error(w, "Terjadi kesalahan internal", http.StatusInternalServerError)
}

// suksesModal: simpan/hapus via htmx sukses -> JS di layout menutup modal dan menampilkan toast.
func suksesModal(w http.ResponseWriter, pesan string) {
	trigger, _ := json.Marshal(map[string]any{"tutupModal": true, "toast": map[string]string{"pesan": pesan}})
	w.Header().Set("HX-Trigger", string(trigger))
}
