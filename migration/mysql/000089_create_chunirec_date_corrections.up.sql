CREATE TABLE chunirec_date_corrections (
    player_id INT UNSIGNED NOT NULL,
    initial_sync_at TIMESTAMP NOT NULL,
    applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (player_id),
    CONSTRAINT fk_chunirec_date_corrections_player
        FOREIGN KEY (player_id) REFERENCES players (id) ON DELETE CASCADE
) ENGINE = InnoDB;
