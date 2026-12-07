-- keyset paging on (created_at, id); supersedes messages_user_folder
CREATE INDEX messages_page ON messages (user_id, folder, created_at DESC, id DESC);
DROP INDEX messages_user_folder;
