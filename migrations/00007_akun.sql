-- +goose Up
CREATE TABLE akun (
    id            TINYINT      NOT NULL PRIMARY KEY,
    username      VARCHAR(50)  NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    updated_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT chk_akun_satu CHECK (id = 1)
);

-- +goose Down
DROP TABLE akun;
