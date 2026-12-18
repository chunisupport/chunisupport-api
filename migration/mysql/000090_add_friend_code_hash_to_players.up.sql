-- 登録元のCHUNITHMアカウントを識別するため、フレンドコード由来の譜面定数調査用IDを秘密鍵でHMAC-SHA256した値（16進数小文字64文字）を保持します。
-- フレンドコード自体は保存しません。NULLは未記録を表し、次に有効な調査用IDを含む登録があった時点で記録します。
-- 同じアカウントを複数のユーザーが登録する運用を妨げないよう、UNIQUE制約とインデックスは付けません。
ALTER TABLE players
    ADD COLUMN friend_code_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL;
