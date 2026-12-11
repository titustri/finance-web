-- +goose Up
CREATE TABLE rekening (
    id            BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    nama_bank     VARCHAR(100) NOT NULL,
    nama_rekening VARCHAR(100) NULL,
    saldo_awal    BIGINT       NOT NULL DEFAULT 0,
    created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT chk_rekening_saldo_awal CHECK (saldo_awal >= 0)
);

CREATE TABLE kategori (
    id         BIGINT                              NOT NULL AUTO_INCREMENT PRIMARY KEY,
    nama       VARCHAR(100)                        NOT NULL,
    jenis      ENUM('pemasukan', 'pengeluaran')    NOT NULL,
    created_at DATETIME                            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME                            NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT uq_kategori_jenis_nama UNIQUE (jenis, nama)
);

CREATE TABLE transaksi (
    id                 BIGINT                                       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    jenis              ENUM('pemasukan', 'pengeluaran', 'transfer') NOT NULL,
    rekening_id        BIGINT                                       NOT NULL,
    rekening_tujuan_id BIGINT                                       NULL,
    kategori_id        BIGINT                                       NULL,
    jumlah             BIGINT                                       NOT NULL,
    biaya_admin        BIGINT                                       NOT NULL DEFAULT 0,
    tanggal            DATE                                         NOT NULL,
    catatan            VARCHAR(255)                                 NULL,
    created_at         DATETIME                                     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         DATETIME                                     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_transaksi_rekening FOREIGN KEY (rekening_id) REFERENCES rekening (id) ON DELETE RESTRICT,
    CONSTRAINT fk_transaksi_rekening_tujuan FOREIGN KEY (rekening_tujuan_id) REFERENCES rekening (id) ON DELETE RESTRICT,
    CONSTRAINT fk_transaksi_kategori FOREIGN KEY (kategori_id) REFERENCES kategori (id) ON DELETE RESTRICT,
    CONSTRAINT chk_transaksi_jumlah CHECK (jumlah > 0),
    CONSTRAINT chk_transaksi_biaya_admin CHECK (biaya_admin >= 0),
    CONSTRAINT chk_transaksi_transfer CHECK (
        jenis <> 'transfer' OR (rekening_tujuan_id IS NOT NULL AND rekening_tujuan_id <> rekening_id)
    ),
    INDEX idx_transaksi_rekening_tanggal (rekening_id, tanggal),
    INDEX idx_transaksi_rekening_tujuan_tanggal (rekening_tujuan_id, tanggal),
    INDEX idx_transaksi_jenis_tanggal (jenis, tanggal),
    INDEX idx_transaksi_tanggal (tanggal)
);

CREATE TABLE sessions (
    token_hash CHAR(64) NOT NULL PRIMARY KEY,
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE sessions;
DROP TABLE transaksi;
DROP TABLE kategori;
DROP TABLE rekening;
