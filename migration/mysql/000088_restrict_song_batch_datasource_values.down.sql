ALTER TABLE song_batch_datasources
    DROP CHECK chk_song_batch_datasources_enabled,
    DROP CHECK chk_song_batch_datasources_source_type,
    ADD CONSTRAINT chk_song_batch_datasources_source_type
        CHECK (source_type IN ('official', 'additional_songs', 'st1027', 'mainframe', 'otoge_db'));
