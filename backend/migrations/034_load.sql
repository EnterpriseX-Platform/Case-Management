-- What every claim, answer and deadline looks up, found without reading the
-- whole table.
SELECT set_config('lock_timeout', '1500ms', true); -- see the locks below

-- All three tables or none. An older server at work writes them in either order
-- inside one transaction, so no order is safe. A wait is longer than
-- deadlock_timeout (1 s): a vacuum in the way is sent off and a deadlock is
-- found. When one fails, the block gives back what it had, lets the others
-- through, and tries again; in the end the new pod starts again.
DO $$
DECLARE n int := 0;
BEGIN
  LOOP
    BEGIN
      LOCK TABLE cm_notification IN ACCESS EXCLUSIVE MODE;
      LOCK TABLE cm_timer, cm_case IN SHARE MODE;
      EXIT;
    EXCEPTION WHEN lock_not_available OR deadlock_detected THEN
      n := n + 1;
      IF n >= 30 THEN RAISE; END IF;
    END;
    PERFORM pg_sleep(0.3);
  END LOOP;
END $$;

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

-- Exports and the monitor read the cases of every type a thousand at a time,
-- newest first. Without this index each thousand sorted every case again.
CREATE INDEX IF NOT EXISTS cm_case_created ON cm_case (tenant_id, created_at DESC, id DESC);
