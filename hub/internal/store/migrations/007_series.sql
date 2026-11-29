-- A message can belong to a series (a sender-chosen id, per user and channel). A newer message of a series ends the
-- retries of an earlier page of it that is still unacknowledged.
ALTER TABLE messages ADD COLUMN series_id TEXT NOT NULL DEFAULT '';
CREATE INDEX messages_series ON messages(external_user_id, channel_id, series_id) WHERE series_id != '';
