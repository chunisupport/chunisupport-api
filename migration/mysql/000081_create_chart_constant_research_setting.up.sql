CREATE TABLE chart_constant_research_setting (
    id TINYINT UNSIGNED NOT NULL,
    enabled BOOLEAN NOT NULL,
    updated_by_user_id INT UNSIGNED NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_chart_constant_research_setting_updated_by_user
        FOREIGN KEY (updated_by_user_id)
        REFERENCES users (id)
        ON DELETE SET NULL,
    CONSTRAINT chk_chart_constant_research_setting_singleton
        CHECK (id = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO chart_constant_research_setting (id, enabled, updated_by_user_id, updated_at)
VALUES (1, FALSE, NULL, UTC_TIMESTAMP(6));
