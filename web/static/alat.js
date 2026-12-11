// Bubble alat cepat + kalkulator (F22). Hitungan tanpa eval: daftar token angka/operator, × ÷ dihitung sebelum + −.
// Saat ada modal (showModal) terbuka, elemen di luar dialog jadi inert, jadi #alat dipindah ke dalam dialog itu.
(() => {
    const alat = document.getElementById("alat");
    if (!alat) return;
    const bubble = document.getElementById("alat-bubble");
    const menu = document.getElementById("alat-menu");
    const kal = document.getElementById("kalkulator");
    const header = kal.querySelector(".kalkulator-header");
    const elEkspresi = kal.querySelector("[data-ekspresi]");
    const elHasil = kal.querySelector("[data-hasil]");
    const tombolPakai = kal.querySelector("[data-pakai]");
    const ketPakai = kal.querySelector("[data-pakai-ket]");
    const desktop = matchMedia("(min-width: 1024px)");
    const MAKS_DIGIT = 15;
    const JARAK = 16; // space-3
    const AMBANG_GESER = 5;

    // Storage bisa tidak tersedia (mode privat/diblokir): tetap jalan, hanya tidak diingat.
    const penyimpanan = (jenis) => {
        try {
            return window[jenis];
        } catch {
            return null;
        }
    };
    const sesi = penyimpanan("sessionStorage");
    const lokal = penyimpanan("localStorage");
    const baca = (s, kunci) => {
        try {
            return JSON.parse(s.getItem(kunci));
        } catch {
            return null;
        }
    };
    const tulis = (s, kunci, nilai) => {
        try {
            s.setItem(kunci, JSON.stringify(nilai));
        } catch {
            // tidak diingat
        }
    };
    const batas = (n, min, maks) => Math.min(Math.max(n, min), Math.max(min, maks));
    const lebarLayar = () => document.documentElement.clientWidth;

    // ---- Hitungan ----
    // Token: {angka: "1234,5"} (koma desimal, tanpa titik ribuan) atau {op: "+"}. Angka hasil persen menyimpan
    // teks asli di `tampil` ("10%") dan ketikan asal di `asal` supaya ⌫ bisa mengembalikannya.
    let token = [];
    let riwayat = ""; // ekspresi yang baru dihitung "=", tampil di baris atas
    let selesai = false;
    let error = false;

    const nilaiAngka = (s) => Number(s.replace(",", "."));
    const jumlahDigit = (s) => s.replace(/\D/g, "").length;
    const valid = (n) => Number.isFinite(n) && Math.abs(n) < 10 ** MAKS_DIGIT;
    // Buang sisa galat floating point (0,1 + 0,2) dengan membatasi ke 15 digit signifikan.
    const rapikan = (n) => Number(n.toPrecision(MAKS_DIGIT)) + 0;
    const pecahanMaks = (n) => Math.max(0, MAKS_DIGIT - String(Math.trunc(Math.abs(n))).length);
    const keString = (n) => n.toLocaleString("id-ID", { useGrouping: false, maximumFractionDigits: pecahanMaks(n) });
    const formatKetik = (s) => {
        const [bulat, pecahan] = s.split(",");
        const b = (bulat || "0").replace(/\B(?=(\d{3})+(?!\d))/g, ".");
        return (pecahan === undefined ? b : b + "," + pecahan).replace("-", "−");
    };

    const hitung = (daftar) => {
        let total = 0;
        let tanda = 1;
        let suku = null;
        let opKali = null;
        for (const t of daftar) {
            if (t.op === "+" || t.op === "−") {
                if (suku !== null) total += tanda * suku;
                tanda = t.op === "+" ? 1 : -1;
                suku = null;
            } else if (t.op) {
                opKali = t.op;
            } else {
                const v = nilaiAngka(t.angka);
                suku = suku === null ? v : opKali === "×" ? suku * v : suku / v;
            }
        }
        if (suku !== null) total += tanda * suku;
        return rapikan(total);
    };

    const reset = () => {
        token = [];
        riwayat = "";
        selesai = false;
        error = false;
    };
    const lanjutDariHasil = () => {
        selesai = false;
        riwayat = "";
    };

    const ketikAngka = (k) => {
        if (selesai) reset();
        const akhir = token.at(-1);
        const t = akhir && !akhir.op ? akhir : null;
        if (t?.tampil) return;
        let s = t ? t.angka : "";
        if (k === ",") {
            if (s.includes(",")) return;
            s = (s || "0") + ",";
        } else {
            if (k === "000" && /^-?0?$/.test(s)) return;
            if (jumlahDigit(s) + k.length > MAKS_DIGIT) return;
            s = s === "0" ? k : s + k;
        }
        if (t) t.angka = s;
        else token.push({ angka: s });
    };

    const operator = (k) => {
        if (selesai) lanjutDariHasil();
        const akhir = token.at(-1);
        if (akhir?.op) {
            akhir.op = k;
            return;
        }
        if (!akhir) token.push({ angka: "0" });
        token.push({ op: k });
    };

    // Persen ala kalkulator iPhone: setelah + / − = persen dari nilai di kirinya (200.000 + 10% = 220.000), selain itu /100.
    const persen = () => {
        if (selesai) lanjutDariHasil();
        const t = token.at(-1);
        if (!t || t.op || t.tampil) return;
        const op = token.at(-2)?.op;
        let v = nilaiAngka(t.angka) / 100;
        if (op === "+" || op === "−") v *= hitung(token.slice(0, -2));
        v = rapikan(v);
        if (!valid(v)) {
            error = true;
            return;
        }
        t.tampil = formatKetik(t.angka) + "%";
        t.asal = t.angka;
        t.angka = keString(v);
    };

    const hapusSatu = () => {
        if (selesai) lanjutDariHasil();
        const t = token.at(-1);
        if (!t) return;
        if (t.op) {
            token.pop();
        } else if (t.tampil) {
            t.angka = t.asal;
            delete t.tampil;
            delete t.asal;
        } else {
            t.angka = t.angka.slice(0, -1);
            if (t.angka === "" || t.angka === "-") token.pop();
        }
    };

    const teksEkspresi = () => token.map((t) => (t.op ? ` ${t.op} ` : (t.tampil ?? formatKetik(t.angka)))).join("");

    const samaDengan = () => {
        if (!token.length || selesai) return;
        if (token.at(-1).op) token.pop();
        const n = hitung(token);
        riwayat = teksEkspresi() + " =";
        if (!valid(n)) {
            token = [];
            error = true;
            return;
        }
        token = [{ angka: keString(n) }];
        selesai = true;
    };

    const tekan = (k) => {
        if (error) {
            reset();
            if (k === "C" || k === "⌫") return;
        }
        if (k === "C") reset();
        else if (k === "⌫") hapusSatu();
        else if (k === "=") samaDengan();
        else if (k === "%") persen();
        else if ("+−×÷".includes(k)) operator(k);
        else ketikAngka(k);
    };

    // ---- Target "Pakai" ----
    let target = null;
    const targetAda = () => target && target.isConnected && target.getClientRects().length > 0;
    const nilaiPakai = () => (error ? NaN : hitung(token));

    // ---- Tampilan & state ----
    let posKal = null; // {x, y} px, hanya desktop
    const simpanKalkulator = () =>
        tulis(sesi, "alat.kalkulator", { terbuka: !kal.hidden, token, riwayat, selesai, error, pos: posKal });

    const render = () => {
        elEkspresi.textContent = selesai || error ? riwayat : teksEkspresi();
        const angka = token.findLast((t) => !t.op);
        elHasil.textContent = error ? "Error" : angka ? formatKetik(angka.angka) : "0";
        const ada = targetAda();
        const n = nilaiPakai();
        tombolPakai.disabled = !ada || !valid(n) || Math.round(n) <= 0;
        ketPakai.hidden = ada;
        document.querySelectorAll(".alat-target").forEach((el) => el !== target && el.classList.remove("alat-target"));
        target?.classList.toggle("alat-target", ada && !kal.hidden);
        simpanKalkulator();
    };

    const taruhKalkulator = () => {
        if (kal.hidden) return;
        if (!desktop.matches) {
            kal.style.left = kal.style.top = "";
            return;
        }
        const w = kal.offsetWidth;
        const h = kal.offsetHeight;
        const pos = posKal ?? { x: lebarLayar() - w - bubble.offsetWidth - 2 * JARAK, y: innerHeight - h - JARAK };
        kal.style.left = batas(pos.x, 0, lebarLayar() - w) + "px";
        kal.style.top = batas(pos.y, 0, innerHeight - h) + "px";
    };

    const bukaKalkulator = () => {
        tutupMenu();
        kal.hidden = false;
        taruhKalkulator();
        render();
        kal.querySelector("[data-kal='=']").focus();
    };
    const tutupKalkulator = () => {
        kal.hidden = true;
        reset();
        render();
    };

    kal.addEventListener("click", (e) => {
        const tombol = e.target.closest("[data-kal]");
        if (tombol) {
            tekan(tombol.dataset.kal);
            render();
        } else if (e.target.closest("[data-tutup-kalkulator]")) {
            tutupKalkulator();
        } else if (e.target.closest("[data-pakai]")) {
            if (!selesai) samaDengan();
            const n = nilaiPakai();
            if (targetAda() && valid(n) && Math.round(n) > 0) {
                target.value = Math.round(n);
                target.dispatchEvent(new Event("input", { bubbles: true }));
            }
            render();
        }
    });

    // Keyboard hanya saat fokus di dalam kalkulator; dihentikan di sini supaya Esc tidak menutup modal form.
    const tombolKeyboard = { "+": "+", "-": "−", "*": "×", "/": "÷", "%": "%", ",": ",", ".": ",", "=": "=", Enter: "=", Backspace: "⌫", Escape: "C" };
    kal.addEventListener("keydown", (e) => {
        if (e.ctrlKey || e.metaKey || e.altKey) return;
        const k = /^[0-9]$/.test(e.key) ? e.key : tombolKeyboard[e.key];
        if (!k) return;
        e.preventDefault();
        e.stopPropagation();
        tekan(k);
        render();
    });
    document.addEventListener(
        "cancel",
        (e) => {
            if (kal.contains(document.activeElement)) e.preventDefault();
        },
        true,
    );

    document.addEventListener("focusin", (e) => {
        if (e.target.matches("input[data-uang]")) {
            target = e.target;
            render();
        }
    });
    // Konten modal diganti / ditutup: input target bisa hilang.
    document.body.addEventListener("htmx:afterSettle", render);

    // Drag jendela lewat header (desktop saja).
    let geserKal = null;
    header.addEventListener("pointerdown", (e) => {
        if (!desktop.matches || e.button !== 0 || e.target.closest("button")) return;
        const r = kal.getBoundingClientRect();
        geserKal = { dx: e.clientX - r.left, dy: e.clientY - r.top };
        header.setPointerCapture(e.pointerId);
    });
    header.addEventListener("pointermove", (e) => {
        if (!geserKal) return;
        posKal = {
            x: batas(e.clientX - geserKal.dx, 0, lebarLayar() - kal.offsetWidth),
            y: batas(e.clientY - geserKal.dy, 0, innerHeight - kal.offsetHeight),
        };
        taruhKalkulator();
    });
    const selesaiGeserKal = () => {
        if (!geserKal) return;
        geserKal = null;
        simpanKalkulator();
    };
    header.addEventListener("pointerup", selesaiGeserKal);
    header.addEventListener("pointercancel", selesaiGeserKal);

    // ---- Bubble & menu ----
    // Posisi: sisi kiri/kanan + y dalam persen tinggi viewport; y null = default (di atas area toast).
    let posBubble = { sisi: "kanan", y: null };
    const tinggiBottomNav = () => {
        const nav = document.querySelector(".bottom-nav");
        return nav && nav.getClientRects().length ? nav.offsetHeight : 0;
    };
    const batasY = (y) => batas(y, JARAK, innerHeight - bubble.offsetHeight - JARAK - tinggiBottomNav());
    const taruhBubble = (x, y) => {
        bubble.style.left = batas(x, 0, lebarLayar() - bubble.offsetWidth) + "px";
        bubble.style.top = batasY(y) + "px";
    };
    const terapkanBubble = () => {
        const ukuran = bubble.offsetWidth;
        const x = posBubble.sisi === "kiri" ? JARAK : lebarLayar() - ukuran - JARAK;
        // Default: satu toast (64px) di atas area toast, supaya toast tidak tertutup bubble.
        const bawahToast = parseFloat(getComputedStyle(document.getElementById("toast-area")).bottom) || 0;
        const y = posBubble.y === null ? innerHeight - bawahToast - ukuran - 64 : (posBubble.y / 100) * innerHeight;
        taruhBubble(x, y);
        if (!menu.hidden) taruhMenu();
    };

    const taruhMenu = () => {
        const r = bubble.getBoundingClientRect();
        const x = posBubble.sisi === "kanan" ? r.left - menu.offsetWidth - 8 : r.right + 8;
        menu.style.left = batas(x, 0, lebarLayar() - menu.offsetWidth) + "px";
        menu.style.top = batas(r.top, 0, innerHeight - menu.offsetHeight - tinggiBottomNav()) + "px";
    };
    const shortcut = menu.querySelectorAll("[data-transaksi]");
    const bukaMenu = () => {
        // F24: form transaksi memakai #modal; selama modal lain terbuka, shortcut transaksi nonaktif.
        const adaModal = document.querySelector("dialog:modal") !== null;
        for (const b of shortcut) b.disabled = adaModal;
        menu.hidden = false;
        bubble.setAttribute("aria-expanded", "true");
        taruhMenu();
    };
    function tutupMenu() {
        menu.hidden = true;
        bubble.setAttribute("aria-expanded", "false");
    }

    let geserBubble = null;
    let abaikanKlik = false;
    bubble.addEventListener("pointerdown", (e) => {
        if (e.button !== 0) return;
        const r = bubble.getBoundingClientRect();
        geserBubble = { x: e.clientX, y: e.clientY, dx: e.clientX - r.left, dy: e.clientY - r.top, aktif: false };
        abaikanKlik = false;
        bubble.setPointerCapture(e.pointerId);
    });
    bubble.addEventListener("pointermove", (e) => {
        const g = geserBubble;
        if (!g) return;
        if (!g.aktif) {
            if (Math.hypot(e.clientX - g.x, e.clientY - g.y) <= AMBANG_GESER) return;
            g.aktif = true;
            bubble.classList.add("digeser");
            bubble.classList.remove("menempel");
            tutupMenu();
        }
        taruhBubble(e.clientX - g.dx, e.clientY - g.dy);
    });
    const lepasBubble = () => {
        const aktif = geserBubble?.aktif;
        geserBubble = null;
        if (!aktif) return;
        abaikanKlik = true;
        bubble.classList.remove("digeser");
        const r = bubble.getBoundingClientRect();
        posBubble = { sisi: r.left + r.width / 2 < lebarLayar() / 2 ? "kiri" : "kanan", y: (r.top / innerHeight) * 100 };
        bubble.classList.add("menempel");
        terapkanBubble();
        tulis(lokal, "alat.bubble", posBubble);
    };
    bubble.addEventListener("pointerup", lepasBubble);
    bubble.addEventListener("pointercancel", lepasBubble);
    bubble.addEventListener("click", () => {
        if (abaikanKlik) {
            abaikanKlik = false;
            return;
        }
        if (menu.hidden) bukaMenu();
        else tutupMenu();
    });
    menu.querySelector("[data-buka-kalkulator]").addEventListener("click", bukaKalkulator);
    for (const b of shortcut) {
        b.addEventListener("click", () => {
            tutupMenu();
            htmx.ajax("GET", "/transaksi/new?jenis=" + b.dataset.transaksi + "&asal=alat", { target: "#modal-isi" });
        });
    }
    document.addEventListener("click", (e) => {
        if (!menu.hidden && !menu.contains(e.target) && !bubble.contains(e.target)) tutupMenu();
    });
    document.addEventListener("keydown", (e) => {
        if (e.key === "Escape" && !menu.hidden) tutupMenu();
    });

    // ---- Modal: ikut masuk ke dialog modal teratas, kembali ke body saat ditutup ----
    const pindahKeModal = () => {
        const modal = [...document.querySelectorAll("dialog")].filter((d) => d.matches(":modal")).at(-1);
        const tujuan = modal ?? document.body;
        if (alat.parentElement !== tujuan) tujuan.append(alat);
        render();
    };
    new MutationObserver((daftar) => {
        if (daftar.some((m) => m.target.tagName === "DIALOG")) pindahKeModal();
    }).observe(document.body, { attributes: true, attributeFilter: ["open"], subtree: true });

    const ukurUlang = () => {
        terapkanBubble();
        taruhKalkulator();
    };
    addEventListener("resize", ukurUlang);
    desktop.addEventListener("change", ukurUlang);

    // ---- Pulihkan state ----
    const simpananBubble = baca(lokal, "alat.bubble");
    if (simpananBubble && (simpananBubble.sisi === "kiri" || simpananBubble.sisi === "kanan")) posBubble = simpananBubble;
    terapkanBubble();
    const simpananKal = baca(sesi, "alat.kalkulator");
    if (simpananKal) {
        posKal = simpananKal.pos ?? null;
        if (simpananKal.terbuka && Array.isArray(simpananKal.token)) {
            ({ token, riwayat, selesai, error } = simpananKal);
            kal.hidden = false;
            taruhKalkulator();
        }
    }
    render();
})();
