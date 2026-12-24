-- Everything a person or a program can point at has an id of its own: 24
-- letters and digits, given once, never changed. The key stays as its name.
-- The column is the truth; an "id" inside data is whatever an older version
-- wrote there.
--
-- Safe to run twice (only rows without an id are touched) and safe beside an
-- older server: that one writes INSERT ... ON CONFLICT (tenant_id, key), which
-- needs a unique index on the key, and knows nothing of ids: triggers give them.

SELECT set_config('lock_timeout', '200ms', true); -- see the locks below

CREATE OR REPLACE FUNCTION cm_is_cuid(t text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
  SELECT coalesce(t ~ '^[a-z][a-z0-9]{23}$', false);
$$;

-- the shape of backend/internal/id: a letter and 23 letters or digits
CREATE OR REPLACE FUNCTION cm_cuid() RETURNS text LANGUAGE sql VOLATILE AS $$
  WITH s AS MATERIALIZED (
    SELECT sha512(convert_to(gen_random_uuid()::text || gen_random_uuid()::text || clock_timestamp()::text, 'UTF8')) AS h)
  SELECT chr(97 + get_byte(h, 0) % 26) || (
           SELECT string_agg(substr('0123456789abcdefghijklmnopqrstuvwxyz', get_byte(h, i) % 36 + 1, 1), '' ORDER BY i)
             FROM generate_series(1, 23) AS i)
    FROM s;
$$;

-- An id is given once. What a writer brings counts only for a new row.
CREATE OR REPLACE FUNCTION cm_give_id() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'UPDATE' AND cm_is_cuid(OLD.id) THEN
    NEW.id := OLD.id;
  ELSIF NOT cm_is_cuid(NEW.id) THEN
    NEW.id := cm_cuid();
  END IF;
  RETURN NEW;
END $$;

-- The same for documents. Of some kinds the key was the id all along.
CREATE OR REPLACE FUNCTION cm_give_doc_id() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'UPDATE' AND cm_is_cuid(OLD.id) THEN
    NEW.id := OLD.id;
  ELSIF NOT cm_is_cuid(NEW.id) THEN
    NEW.id := CASE WHEN NEW.kind IN ('dashboard', 'report_template', 'view', 'webhook', 'assignrule') AND cm_is_cuid(NEW.key)
                   THEN NEW.key ELSE cm_cuid() END;
  END IF;
  RETURN NEW;
END $$;

DO $$
DECLARE f text;
BEGIN
  FOREACH f IN ARRAY ARRAY['cm_is_cuid(text)', 'cm_cuid()', 'cm_give_id()', 'cm_give_doc_id()'] LOOP
    EXECUTE format('ALTER FUNCTION %s SET search_path = %I, pg_temp', f, current_schema());
  END LOOP;
END $$;

-- All four tables or none. The older server saves a page or brings a form back
-- in one transaction that holds cm_screen or cm_form and then writes cm_doc, so
-- no order is safe. Each wait is shorter than deadlock_timeout (1 s); when one
-- fails, the block gives back what it had, lets the others through, and tries
-- again. After 20 to 40 s it gives up: the new pod starts again.
DO $$
DECLARE n int := 0;
BEGIN
  LOOP
    BEGIN
      LOCK TABLE cm_doc, cm_process, cm_form, cm_screen IN ACCESS EXCLUSIVE MODE;
      EXIT;
    EXCEPTION WHEN lock_not_available THEN
      n := n + 1;
      IF n >= 40 THEN RAISE; END IF;
    END;
    PERFORM pg_sleep(0.3);
  END LOOP;
END $$;

ALTER TABLE cm_doc ADD COLUMN IF NOT EXISTS id text;
UPDATE cm_doc SET id = CASE WHEN kind IN ('dashboard', 'report_template', 'view', 'webhook', 'assignrule') AND cm_is_cuid(key)
                            THEN key ELSE cm_cuid() END
 WHERE id IS NULL
   AND kind IN ('user', 'queue', 'app', 'org', 'access', 'registration', 'dashboard', 'report_template', 'view', 'webhook', 'assignrule',
                'x.list', 'x.formpart', 'x.purpose')
   AND NOT (kind = 'queue' AND key LIKE '\_rr-%');
CREATE UNIQUE INDEX IF NOT EXISTS cm_doc_id ON cm_doc (tenant_id, kind, id) WHERE id IS NOT NULL;
CREATE OR REPLACE TRIGGER cm_doc_id BEFORE INSERT OR UPDATE ON cm_doc FOR EACH ROW
  WHEN (NEW.kind IN ('user', 'queue', 'app', 'org', 'access', 'registration', 'dashboard', 'report_template', 'view', 'webhook', 'assignrule',
                     'x.list', 'x.formpart', 'x.purpose') AND NOT (NEW.kind = 'queue' AND NEW.key LIKE '\_rr-%'))
  EXECUTE FUNCTION cm_give_doc_id();

-- Case types, forms, pages: the id in the data where it is one, belongs to no
-- other row of the organisation and to no frozen copy (key@rev). One pass and
-- one join: asked row by row it would read every form again for each of them.
DO $$
DECLARE t text; pk record;
BEGIN
  FOREACH t IN ARRAY ARRAY['cm_process', 'cm_form', 'cm_screen'] LOOP
    EXECUTE format('ALTER TABLE %I ADD COLUMN IF NOT EXISTS id text', t);
    EXECUTE format($q$
      UPDATE %1$I r
         SET id = coalesce(p.cuid, cm_cuid())
        FROM (SELECT x.tenant_id, x.key, CASE WHEN x.n = 1 AND y.id IS NULL THEN x.cuid END AS cuid
                FROM (SELECT w.tenant_id, w.key, w.cuid,
                             row_number() OVER (PARTITION BY w.tenant_id, w.cuid ORDER BY w.key) AS n
                        FROM (SELECT tenant_id, key,
                                     CASE WHEN strpos(key, '@') = 0 AND cm_is_cuid(data->>'id') THEN data->>'id' END AS cuid
                                FROM %1$I WHERE id IS NULL) w) x
                LEFT JOIN %1$I y ON y.tenant_id = x.tenant_id AND y.id = x.cuid) p
       WHERE p.tenant_id = r.tenant_id AND p.key = r.key AND r.id IS NULL$q$, t);
    EXECUTE format('ALTER TABLE %I ALTER COLUMN id SET NOT NULL', t);
    EXECUTE format('CREATE UNIQUE INDEX IF NOT EXISTS %I ON %I (tenant_id, key)', t || '_by_key', t); -- before the old primary key goes
    SELECT conname, pg_get_constraintdef(oid) AS def INTO pk
      FROM pg_constraint WHERE conrelid = t::regclass AND contype = 'p';
    IF pk.def IS DISTINCT FROM 'PRIMARY KEY (tenant_id, id)' THEN
      IF pk.conname IS NOT NULL THEN EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I', t, pk.conname); END IF;
      EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I PRIMARY KEY (tenant_id, id)', t, t || '_pkey');
    END IF;
    EXECUTE format('CREATE OR REPLACE TRIGGER %I BEFORE INSERT OR UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION cm_give_id()', t || '_id', t);
  END LOOP;
END $$;
