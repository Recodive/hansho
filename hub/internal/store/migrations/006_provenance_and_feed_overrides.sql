-- Who last wrote a catalog object through the sender API: the X-Hansho-Managed-By header of that write ('terraform'),
-- or '' when the write had none or came from the admin. The admin treats a marked object as read-only until taken over.
-- Advisory provenance, not access control: any API key holder can send the header.
ALTER TABLE channels  ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE groups    ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE templates ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE sounds    ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';

-- Admin overrides of a feed. NULL = no override, the publisher's value (title, template_id, audience_json) applies;
-- a non-NULL value wins over it, '' included ('' title: unnamed; '' template: automatic layout). A publish never writes
-- these columns, so it cannot undo an admin edit.
ALTER TABLE feeds ADD COLUMN admin_title         TEXT;
ALTER TABLE feeds ADD COLUMN admin_template_id   TEXT;
ALTER TABLE feeds ADD COLUMN admin_audience_json TEXT;
