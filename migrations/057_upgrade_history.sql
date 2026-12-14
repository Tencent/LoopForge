-- Deployment metadata only. A running row survives MySQL's implicit DDL commits.
CREATE TABLE IF NOT EXISTS loopforge_upgrade_history (
  script VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
  sha256 CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  state ENUM('running','applied') NOT NULL,
  attempts INT UNSIGNED NOT NULL DEFAULT 1,
  started_at DATETIME(6) NOT NULL,
  applied_at DATETIME(6) NULL
) ENGINE=InnoDB;

-- The startup barrier is cleared before changes, published after readback.
CREATE TABLE IF NOT EXISTS loopforge_upgrade_release (
  id TINYINT NOT NULL PRIMARY KEY,
  manifest_sha256 CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  verified_at DATETIME(6) NOT NULL
) ENGINE=InnoDB;
