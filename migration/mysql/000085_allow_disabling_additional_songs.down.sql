UPDATE song_batch_datasources
SET enabled = TRUE
WHERE source_type = 'additional_songs' AND NOT enabled;

ALTER TABLE song_batch_datasources
    DROP CHECK chk_song_batch_datasources_official_enabled,
    ADD CONSTRAINT chk_song_batch_datasources_required_enabled
        CHECK (enabled OR source_type NOT IN ('official', 'additional_songs'));
