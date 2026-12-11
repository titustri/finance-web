// Grafik F14, F20 & F21: data grafik ada di <script type="application/json"> di dalam [data-chart] (dirender server).
// Grafik planning (donut, bar) dipasang ulang juga saat ringkasan diganti lewat hx-swap-oob.
// Dipasang ulang tiap konten baru dari htmx (ganti bulan / kategori tren); instance yang canvas-nya sudah
// tidak ada di DOM dihancurkan supaya tidak bocor.
(() => {
    const css = getComputedStyle(document.documentElement);
    const warna = (nama) => css.getPropertyValue("--color-" + nama).trim();
    const namaBulan = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
    // Tanggal dari Go berformat RFC 3339; ambil bagian tanggalnya saja supaya tidak tergeser zona waktu browser.
    const bagian = (iso) => iso.slice(0, 10).split("-").map(Number);
    const rupiah = (n) => "Rp " + n.toLocaleString("id-ID");
    const ringkas = (n) => {
        if (n >= 1e6) return (n / 1e6).toLocaleString("id-ID", { maximumFractionDigits: 1 }) + " jt";
        if (n >= 1e3) return (n / 1e3).toLocaleString("id-ID", { maximumFractionDigits: 1 }) + " rb";
        return String(n);
    };

    Chart.defaults.font.family = css.getPropertyValue("--font-sans");
    Chart.defaults.font.size = 12;
    Chart.defaults.color = warna("muted");
    Chart.defaults.animation = false;
    Chart.defaults.maintainAspectRatio = false;
    Chart.defaults.plugins.legend.display = false;
    Object.assign(Chart.defaults.plugins.tooltip, {
        backgroundColor: warna("inverse"),
        titleColor: warna("secondary"),
        bodyColor: warna("secondary"),
        titleFont: { size: 12, weight: "600" },
        bodyFont: { size: 12 },
        cornerRadius: 6,
        boxPadding: 4,
    });

    const crosshair = {
        id: "crosshair",
        afterDatasetsDraw(chart) {
            const aktif = chart.tooltip.getActiveElements();
            if (!aktif.length) return;
            const { ctx, chartArea } = chart;
            ctx.save();
            ctx.strokeStyle = warna("tertiary");
            ctx.lineWidth = 1;
            ctx.beginPath();
            ctx.moveTo(aktif[0].element.x, chartArea.top);
            ctx.lineTo(aktif[0].element.x, chartArea.bottom);
            ctx.stroke();
            ctx.restore();
        },
    };

    const garis = (judul, labels, datasets) => ({
        type: "line",
        data: { labels, datasets },
        plugins: [crosshair],
        options: {
            interaction: { mode: "index", intersect: false },
            elements: { line: { borderWidth: 2, tension: 0 }, point: { hoverRadius: 4 } },
            scales: {
                x: { grid: { display: false }, border: { display: false }, ticks: { maxRotation: 0, autoSkipPadding: 8 } },
                y: { beginAtZero: true, grid: { color: warna("base") }, border: { display: false }, ticks: { maxTicksLimit: 5, callback: ringkas } },
            },
            plugins: {
                tooltip: {
                    callbacks: {
                        title: (items) => judul(items[0].dataIndex),
                        label: (c) => " " + c.dataset.label + ": " + rupiah(c.parsed.y),
                    },
                },
            },
        },
    });

    const seri = (label, data, warnaGaris, tambahan) =>
        // clip false: titik di tanggal/bulan pertama & terakhir tidak terpotong tepi area plot.
        Object.assign({ label, data, borderColor: warnaGaris, backgroundColor: warnaGaris, pointRadius: 0, clip: false }, tambahan);

    // Warna segmen planning (F20) & bar Budget vs Belanja (F23) per kunci dari Go; sama dengan kelas .dot-* di legenda.
    const warnaSegmen = {
        living: "primary",
        playing: "subtle",
        saving: "success",
        sisa: "tertiary",
        pemasukan: "chart-pemasukan",
        rencana: "chart-pengeluaran",
        budget: "chart-pemasukan",
        belanja: "chart-pengeluaran",
    };
    const warnaDari = (data) => data.map((s) => warna(warnaSegmen[s.kunci]));
    const labelSegmen = (s) => " " + s.label + (s.persen ? " " + s.persen : "") + " · " + rupiah(s.rupiah);

    const buat = {
        // Nilai segmen = permil dari Go; cincin 24px dengan jarak 2px warna kartu antar segmen.
        donut: (data, el) => ({
            type: "doughnut",
            data: {
                labels: data.map((s) => s.label),
                datasets: [{ data: data.map((s) => s.nilai), backgroundColor: warnaDari(data), borderColor: warna("card"), borderWidth: 2 }],
            },
            options: {
                cutout: el.clientWidth / 2 - 24,
                plugins: { tooltip: { callbacks: { label: (c) => labelSegmen(data[c.dataIndex]) } } },
            },
        }),
        // Dua batang 16px (sumbu 0-1000 permil); label & nominal dirender HTML di kiri/kanan canvas.
        bar: (data) => ({
            type: "bar",
            data: {
                labels: data.map((s) => s.label),
                datasets: [{ data: data.map((s) => s.nilai), backgroundColor: warnaDari(data), barThickness: 16, borderRadius: 4, borderSkipped: false }],
            },
            options: {
                indexAxis: "y",
                layout: { padding: 0 },
                scales: {
                    x: { display: false, min: 0, max: 1000 },
                    y: { display: false },
                },
                plugins: { tooltip: { callbacks: { label: (c) => labelSegmen(data[c.dataIndex]) } } },
            },
        }),
        // F21: bar dari garis 0, surplus ke atas (biru) / minus ke bawah (merah); bulan berjalan opacity 50% + "*".
        surplus: (data) => {
            const bertanda = (n) => (n < 0 ? "−" + rupiah(-n) : (n > 0 ? "+" : "") + rupiah(n));
            const warnaBar = data.map((p) => warna(p.selisih < 0 ? "chart-pengeluaran" : "chart-pemasukan") + (p.berjalan ? "80" : ""));
            return {
                type: "bar",
                data: {
                    labels: data.map((p) => namaBulan[bagian(p.bulan)[1] - 1] + (p.berjalan ? "*" : "")),
                    datasets: [{ data: data.map((p) => p.selisih), backgroundColor: warnaBar, maxBarThickness: 24, borderRadius: 4, borderSkipped: "start" }],
                },
                options: {
                    scales: {
                        // Semua 12 label tampil (Des* penanda bulan berjalan); di layar sempit label diputar, bukan dilewati.
                        x: { grid: { display: false }, border: { display: false }, ticks: { autoSkip: false, maxRotation: 90 } },
                        y: {
                            beginAtZero: true,
                            border: { display: false },
                            grid: { color: (c) => (c.tick.value === 0 ? warna("subtle") : warna("base")) },
                            ticks: { maxTicksLimit: 5, callback: (n) => (n < 0 ? "−" + ringkas(-n) : ringkas(n)) },
                        },
                    },
                    plugins: {
                        tooltip: {
                            callbacks: {
                                title: (items) => {
                                    const p = data[items[0].dataIndex];
                                    const [y, m] = bagian(p.bulan);
                                    return `${namaBulan[m - 1]} ${y}` + (p.berjalan ? " (berjalan)" : "");
                                },
                                label: (c) => {
                                    const p = data[c.dataIndex];
                                    return [" Pemasukan: " + rupiah(p.pemasukan), " Pengeluaran: " + rupiah(p.pengeluaran), " Selisih: " + bertanda(p.selisih)];
                                },
                            },
                        },
                    },
                },
            };
        },
        harian: (data) =>
            garis(
                (i) => {
                    const [y, m, d] = bagian(data[i].tanggal);
                    return `${d} ${namaBulan[m - 1]} ${y}`;
                },
                data.map((p) => bagian(p.tanggal)[2]),
                [
                    seri("Pemasukan", data.map((p) => p.pemasukan), warna("chart-pemasukan")),
                    seri("Pengeluaran", data.map((p) => p.pengeluaran), warna("chart-pengeluaran"), { borderDash: [6, 4] }),
                ],
            ),
        tren: (data, el) =>
            garis(
                (i) => {
                    const [y, m] = bagian(data[i].bulan);
                    return `${namaBulan[m - 1]} ${y}`;
                },
                data.map((p) => namaBulan[bagian(p.bulan)[1] - 1]),
                [seri(el.dataset.label, data.map((p) => p.total), warna("primary"), { pointRadius: 4 })],
            ),
    };

    htmx.onLoad((elt) => {
        Object.values(Chart.instances).forEach((c) => c.canvas.isConnected || c.destroy());
        elt.querySelectorAll("[data-chart]").forEach((el) => {
            const data = JSON.parse(el.querySelector("script").textContent);
            new Chart(el.querySelector("canvas"), buat[el.dataset.chart](data, el));
        });
    });
})();
