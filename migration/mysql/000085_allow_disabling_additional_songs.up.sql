ALTER TABLE song_batch_datasources
    DROP CHECK chk_song_batch_datasources_required_enabled,
    ADD CONSTRAINT chk_song_batch_datasources_official_enabled
        CHECK (enabled OR source_type <> 'official');
