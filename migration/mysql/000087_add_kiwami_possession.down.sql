START TRANSACTION;

UPDATE players
SET possession_id = 5
WHERE possession_id = 6;

DELETE FROM possessions
WHERE id = 6 AND name = 'kiwami';

COMMIT;
