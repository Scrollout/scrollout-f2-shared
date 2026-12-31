-- SQLFluff does not read the text between the signs. The word THEN is absent.
DO $$ BEGIN IF 1 = 1 RAISE NOTICE 'one'; END IF; END; $$;
