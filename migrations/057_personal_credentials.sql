CREATE TABLE IF NOT EXISTS personal_credentials (
    user_id BIGINT NOT NULL,
    name VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    fields JSON NOT NULL,
    scopes JSON NOT NULL,
    ciphertext MEDIUMBLOB NOT NULL,
    PRIMARY KEY (user_id, name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
