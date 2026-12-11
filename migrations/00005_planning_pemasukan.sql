-- +goose Up
-- F19: pemasukan section & template jadi daftar baris (nama + nominal).
CREATE TABLE planning_pemasukan (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    section_id  BIGINT       NOT NULL,
    nama        VARCHAR(100) NOT NULL,
    nominal     BIGINT       NOT NULL,
    template_id BIGINT       NULL,
    urutan      INT          NOT NULL DEFAULT 0,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_pemasukan_section FOREIGN KEY (section_id) REFERENCES planning_section (id) ON DELETE CASCADE,
    CONSTRAINT fk_pemasukan_template FOREIGN KEY (template_id) REFERENCES planning_template (id) ON DELETE SET NULL,
    CONSTRAINT chk_pemasukan_nominal CHECK (nominal > 0),
    INDEX idx_pemasukan_section (section_id)
);

CREATE TABLE planning_template_pemasukan (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    template_id BIGINT       NOT NULL,
    nama        VARCHAR(100) NOT NULL,
    nominal     BIGINT       NOT NULL,
    urutan      INT          NOT NULL DEFAULT 0,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_template_pemasukan_template FOREIGN KEY (template_id) REFERENCES planning_template (id) ON DELETE CASCADE,
    CONSTRAINT chk_template_pemasukan_nominal CHECK (nominal > 0)
);

-- Data lama jadi baris manual (template_id NULL).
INSERT INTO planning_pemasukan (section_id, nama, nominal)
SELECT id, 'Pemasukan', pemasukan FROM planning_section WHERE pemasukan > 0;

INSERT INTO planning_template_pemasukan (template_id, nama, nominal)
SELECT id, 'Pemasukan', pemasukan FROM planning_template WHERE pemasukan > 0;

ALTER TABLE planning_section DROP CHECK chk_section_pemasukan;
ALTER TABLE planning_section DROP COLUMN pemasukan;
ALTER TABLE planning_template DROP CHECK chk_planning_template_pemasukan;
ALTER TABLE planning_template DROP COLUMN pemasukan;
ALTER TABLE planning_template_terapan DROP COLUMN pemasukan_ditambahkan;

-- +goose Down
-- Kolom dikembalikan = jumlah baris; pemasukan_ditambahkan = baris asal template yang diterapkan.
ALTER TABLE planning_template_terapan ADD COLUMN pemasukan_ditambahkan BIGINT NOT NULL DEFAULT 0;
UPDATE planning_template_terapan tt
SET tt.pemasukan_ditambahkan = (SELECT COALESCE(SUM(pp.nominal), 0) FROM planning_pemasukan pp
                                WHERE pp.section_id = tt.section_id AND pp.template_id = tt.template_id);
ALTER TABLE planning_template_terapan ALTER COLUMN pemasukan_ditambahkan DROP DEFAULT;

ALTER TABLE planning_template ADD COLUMN pemasukan BIGINT NOT NULL DEFAULT 0 AFTER tipe;
UPDATE planning_template t
SET t.pemasukan = (SELECT COALESCE(SUM(tp.nominal), 0) FROM planning_template_pemasukan tp WHERE tp.template_id = t.id);
ALTER TABLE planning_template ADD CONSTRAINT chk_planning_template_pemasukan CHECK (pemasukan >= 0);

ALTER TABLE planning_section ADD COLUMN pemasukan BIGINT NOT NULL DEFAULT 0 AFTER nama;
UPDATE planning_section s
SET s.pemasukan = (SELECT COALESCE(SUM(pp.nominal), 0) FROM planning_pemasukan pp WHERE pp.section_id = s.id);
ALTER TABLE planning_section ADD CONSTRAINT chk_section_pemasukan CHECK (pemasukan >= 0);

DROP TABLE planning_template_pemasukan;
DROP TABLE planning_pemasukan;
