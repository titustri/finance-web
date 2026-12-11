-- +goose Up
CREATE TABLE planning_template (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    nama       VARCHAR(100) NOT NULL,
    pemasukan  BIGINT       NOT NULL DEFAULT 0,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT uq_planning_template_nama UNIQUE (nama),
    CONSTRAINT chk_planning_template_pemasukan CHECK (pemasukan >= 0)
);

CREATE TABLE planning_template_item (
    id                 BIGINT                              NOT NULL AUTO_INCREMENT PRIMARY KEY,
    template_id        BIGINT                              NOT NULL,
    nama               VARCHAR(100)                        NOT NULL,
    grup               ENUM('living', 'playing', 'saving') NOT NULL,
    jenis              ENUM('pengeluaran', 'transfer')     NOT NULL,
    kategori_id        BIGINT                              NULL,
    rekening_tujuan_id BIGINT                              NULL,
    nominal            BIGINT                              NOT NULL,
    catatan            VARCHAR(255)                        NULL,
    urutan             INT                                 NOT NULL DEFAULT 0,
    created_at         DATETIME                            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         DATETIME                            NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_template_item_template FOREIGN KEY (template_id) REFERENCES planning_template (id) ON DELETE CASCADE,
    CONSTRAINT fk_template_item_kategori FOREIGN KEY (kategori_id) REFERENCES kategori (id) ON DELETE RESTRICT,
    CONSTRAINT fk_template_item_rekening_tujuan FOREIGN KEY (rekening_tujuan_id) REFERENCES rekening (id) ON DELETE RESTRICT,
    CONSTRAINT chk_template_item_nominal CHECK (nominal > 0),
    CONSTRAINT chk_template_item_jenis CHECK (
        (jenis = 'pengeluaran' AND kategori_id IS NOT NULL AND rekening_tujuan_id IS NULL)
        OR (jenis = 'transfer' AND rekening_tujuan_id IS NOT NULL AND kategori_id IS NULL)
    ),
    INDEX idx_template_item_template (template_id, grup, urutan)
);

-- +goose Down
DROP TABLE planning_template_item;
DROP TABLE planning_template;
