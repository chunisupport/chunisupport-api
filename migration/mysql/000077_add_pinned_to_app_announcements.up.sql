-- 利用者が閉じられないお知らせ（年末アンケートなど）を登録できるようにする。
ALTER TABLE app_announcements ADD COLUMN pinned BOOLEAN NOT NULL DEFAULT FALSE;
