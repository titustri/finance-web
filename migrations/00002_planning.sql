-- +goose Up
CREATE TABLE planning (
    id         BIGINT   NOT NULL AUTO_INCREMENT PRIMARY KEY,
    bulan      DATE     NOT NULL,
    pemasukan  BIGINT   NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT uq_planning_bulan UNIQUE (bulan),
    CONSTRAINT chk_planning_bulan CHECK (DAY(bulan) = 1),
    CONSTRAINT chk_planning_pemasukan CHECK (pemasukan >= 0)
);

CREATE TABLE planning_item (
    id                 BIGINT                              NOT NULL AUTO_INCREMENT PRIMARY KEY,
    planning_id        BIGINT                              NOT NULL,
    nama               VARCHAR(100)                        NOT NULL,
    grup               ENUM('living', 'playing', 'saving') NOT NULL,
    jenis              ENUM('pengeluaran', 'transfer')     NOT NULL,
    kategori_id        BIGINT                              NULL,
    rekening_tujuan_id BIGINT                              NULL,
    nominal            BIGINT                              NOT NULL,
    catatan            VARCHAR(255)                        NULL,
    transaksi_id       BIGINT                              NULL,
    urutan             INT                                 NOT NULL DEFAULT 0,
    created_at         DATETIME                            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         DATETIME                            NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_planning_item_planning FOREIGN KEY (planning_id) REFERENCES planning (id) ON DELETE CASCADE,
    CONSTRAINT fk_planning_item_kategori FOREIGN KEY (kategori_id) REFERENCES kategori (id) ON DELETE RESTRICT,
    CONSTRAINT fk_planning_item_rekening_tujuan FOREIGN KEY (rekening_tujuan_id) REFERENCES rekening (id) ON DELETE RESTRICT,
    CONSTRAINT fk_planning_item_transaksi FOREIGN KEY (transaksi_id) REFERENCES transaksi (id) ON DELETE SET NULL,
    CONSTRAINT uq_planning_item_transaksi UNIQUE (transaksi_id),
    CONSTRAINT chk_planning_item_nominal CHECK (nominal > 0),
    CONSTRAINT chk_planning_item_jenis CHECK (
        (jenis = 'pengeluaran' AND kategori_id IS NOT NULL AND rekening_tujuan_id IS NULL)
        OR (jenis = 'transfer' AND rekening_tujuan_id IS NOT NULL AND kategori_id IS NULL)
    ),
    INDEX idx_planning_item_planning (planning_id, grup, urutan)
);

-- +goose Down
DROP TABLE planning_item;
DROP TABLE planning;
