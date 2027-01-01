DO $$ BEGIN ASSERT to_regclass('half') IS NULL, 'a failed migration left a table'; END $$;
