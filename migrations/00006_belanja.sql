-- +goose Up
CREATE TABLE belanja_plan (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    nama       VARCHAR(100) NOT NULL,
    budget     BIGINT       NOT NULL DEFAULT 0,
    diarsip    BOOL         NOT NULL DEFAULT FALSE,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT uq_belanja_plan_nama UNIQUE (nama),
    CONSTRAINT chk_belanja_plan_budget CHECK (budget >= 0)
);

CREATE TABLE belanja_item (
    id         BIGINT                     NOT NULL AUTO_INCREMENT PRIMARY KEY,
    plan_id    BIGINT                     NOT NULL,
    nama       VARCHAR(150)               NOT NULL,
    harga      BIGINT                     NOT NULL,
    jumlah     INT                        NOT NULL DEFAULT 1,
    url        VARCHAR(2048)              NULL,
    prioritas  ENUM('wajib', 'opsional')  NOT NULL DEFAULT 'wajib',
    catatan    VARCHAR(255)               NULL,
    dibeli     BOOL                       NOT NULL DEFAULT FALSE,
    created_at DATETIME                   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME                   NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_belanja_item_plan FOREIGN KEY (plan_id) REFERENCES belanja_plan (id) ON DELETE CASCADE,
    CONSTRAINT chk_belanja_item_harga CHECK (harga > 0),
    CONSTRAINT chk_belanja_item_jumlah CHECK (jumlah BETWEEN 1 AND 9999),
    INDEX idx_belanja_item_plan (plan_id, prioritas, id)
);

-- +goose Down
DROP TABLE belanja_item;
DROP TABLE belanja_plan;
