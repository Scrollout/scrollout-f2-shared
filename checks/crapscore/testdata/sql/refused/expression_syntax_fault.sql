-- The statements have a correct syntax, but not the expression of the condition.
DO $$ BEGIN IF 1 = = 1 THEN RAISE NOTICE 'one'; END IF; END; $$;
