-- +goose Up
-- F17: planning dibagi per section (1 bulanan + n event); pemasukan pindah ke section.
CREATE TABLE planning_section (
    id          BIGINT                   NOT NULL AUTO_INCREMENT PRIMARY KEY,
    planning_id BIGINT                   NOT NULL,
    tipe        ENUM('bulanan', 'event') NOT NULL,
    nama        VARCHAR(100)             NOT NULL,
    pemasukan   BIGINT                   NOT NULL DEFAULT 0,
    template_id BIGINT                   NULL,
    -- VIRTUAL, bukan STORED: MySQL menolak FK CASCADE pada kolom dasar generated column STORED.
    bulanan_key BIGINT GENERATED ALWAYS AS (IF(tipe = 'bulanan', planning_id, NULL)) VIRTUAL,
    urutan      INT                      NOT NULL DEFAULT 0,
    created_at  DATETIME                 NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME                 NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_section_planning FOREIGN KEY (planning_id) REFERENCES planning (id) ON DELETE CASCADE,
    CONSTRAINT fk_section_template FOREIGN KEY (template_id) REFERENCES planning_template (id) ON DELETE SET NULL,
    CONSTRAINT uq_section_bulanan UNIQUE (bulanan_key),
    CONSTRAINT uq_section_nama UNIQUE (planning_id, nama),
    CONSTRAINT uq_section_template UNIQUE (planning_id, template_id),
    CONSTRAINT chk_section_pemasukan CHECK (pemasukan >= 0)
);

INSERT INTO planning_section (planning_id, tipe, nama, pemasukan)
SELECT id, 'bulanan', 'Bulanan', pemasukan FROM planning;

ALTER TABLE planning_item
    ADD COLUMN section_id BIGINT NULL AFTER id,
    ADD COLUMN template_id BIGINT NULL AFTER grup;

UPDATE planning_item pi
JOIN planning_section s ON s.planning_id = pi.planning_id
SET pi.section_id = s.id;

ALTER TABLE planning_item DROP FOREIGN KEY fk_planning_item_planning;
ALTER TABLE planning_item
    DROP INDEX idx_planning_item_planning,
    DROP COLUMN planning_id,
    MODIFY section_id BIGINT NOT NULL,
    MODIFY grup ENUM('living', 'playing', 'saving') NULL,
    ADD CONSTRAINT fk_planning_item_section FOREIGN KEY (section_id) REFERENCES planning_section (id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_planning_item_template FOREIGN KEY (template_id) REFERENCES planning_template (id) ON DELETE SET NULL,
    ADD INDEX idx_planning_item_section (section_id, grup, urutan);

ALTER TABLE planning DROP CHECK chk_planning_pemasukan;
ALTER TABLE planning DROP COLUMN pemasukan;

-- Template lama otomatis bertipe bulanan (DEFAULT).
ALTER TABLE planning_template
    ADD COLUMN tipe ENUM('bulanan', 'event') NOT NULL DEFAULT 'bulanan' AFTER nama,
    ADD COLUMN is_default BOOL NOT NULL DEFAULT FALSE AFTER pemasukan,
    ADD COLUMN default_key TINYINT GENERATED ALWAYS AS (IF(is_default, 1, NULL)) STORED AFTER is_default,
    ADD CONSTRAINT uq_template_default UNIQUE (default_key),
    ADD CONSTRAINT chk_template_default CHECK (NOT is_default OR tipe = 'bulanan');

ALTER TABLE planning_template_item MODIFY grup ENUM('living', 'playing', 'saving') NULL;

-- Template bulanan yang diterapkan ke section bulanan, supaya bisa dilepas.
CREATE TABLE planning_template_terapan (
    section_id            BIGINT NOT NULL PRIMARY KEY,
    template_id           BIGINT NULL,
    pemasukan_ditambahkan BIGINT NOT NULL,
    CONSTRAINT fk_terapan_section FOREIGN KEY (section_id) REFERENCES planning_section (id) ON DELETE CASCADE,
    CONSTRAINT fk_terapan_template FOREIGN KEY (template_id) REFERENCES planning_template (id) ON DELETE SET NULL
);

-- +goose Down
-- Section digabung lagi ke planning tanpa kehilangan data: pemasukan = jumlah semua section,
-- item event (tanpa grup) masuk grup Living.
DROP TABLE planning_template_terapan;

UPDATE planning_template_item SET grup = 'living' WHERE grup IS NULL;
ALTER TABLE planning_template_item MODIFY grup ENUM('living', 'playing', 'saving') NOT NULL;

ALTER TABLE planning_template DROP CHECK chk_template_default;
ALTER TABLE planning_template
    DROP INDEX uq_template_default,
    DROP COLUMN default_key,
    DROP COLUMN is_default,
    DROP COLUMN tipe;

ALTER TABLE planning ADD COLUMN pemasukan BIGINT NOT NULL DEFAULT 0 AFTER bulan;
UPDATE planning p
SET p.pemasukan = (SELECT COALESCE(SUM(s.pemasukan), 0) FROM planning_section s WHERE s.planning_id = p.id);
ALTER TABLE planning
    MODIFY pemasukan BIGINT NOT NULL,
    ADD CONSTRAINT chk_planning_pemasukan CHECK (pemasukan >= 0);

ALTER TABLE planning_item ADD COLUMN planning_id BIGINT NULL AFTER id;
UPDATE planning_item pi
JOIN planning_section s ON s.id = pi.section_id
SET pi.planning_id = s.planning_id, pi.grup = COALESCE(pi.grup, 'living');

ALTER TABLE planning_item DROP FOREIGN KEY fk_planning_item_section;
ALTER TABLE planning_item DROP FOREIGN KEY fk_planning_item_template;
ALTER TABLE planning_item
    DROP INDEX idx_planning_item_section,
    DROP COLUMN section_id,
    DROP COLUMN template_id,
    MODIFY planning_id BIGINT NOT NULL,
    MODIFY grup ENUM('living', 'playing', 'saving') NOT NULL,
    ADD CONSTRAINT fk_planning_item_planning FOREIGN KEY (planning_id) REFERENCES planning (id) ON DELETE CASCADE,
    ADD INDEX idx_planning_item_planning (planning_id, grup, urutan);

DROP TABLE planning_section;
