-- What every claim, answer and deadline looks up, found without reading the
-- whole table.
SELECT set_config('lock_timeout', '20s', true); -- rather start again than hold everybody up

-- The timers of a step are taken away with every step a case leaves.
CREATE INDEX IF NOT EXISTS cm_timer_token ON cm_timer (tenant_id, instance_id, token_id);

-- What people were told about a piece of work is looked up by its link. The
-- index over (data->>'link') was never used: under row-level security the
-- database compares nothing taken out of a document before the policy has seen
-- the row (->> is not "leakproof"), so it read every unread notice of the
-- organisation. A column of its own is compared like the tenant is.
ALTER TABLE cm_notification ADD COLUMN IF NOT EXISTS link text GENERATED ALWAYS AS (data->>'link') STORED;
CREATE INDEX IF NOT EXISTS cm_notification_about ON cm_notification (tenant_id, link) WHERE NOT read;
DROP INDEX IF EXISTS cm_notification_link;
