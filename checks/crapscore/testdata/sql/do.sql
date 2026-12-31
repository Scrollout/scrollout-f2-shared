-- DO blocks and queries. A block has no name, so its name is "<script N>". N counts only the DO blocks of the file, from 1.
-- A function between two blocks does not change N.

CREATE TABLE item (number integer PRIMARY KEY, name text);

-- <script 1>, complexity 1.
DO $$
BEGIN
    RAISE NOTICE 'started';
END;
$$;

-- Complexity 2: coalesce.
CREATE FUNCTION item_name(name text) RETURNS text
LANGUAGE sql IMMUTABLE
RETURN coalesce(name, 'none');

-- <script 2>, complexity 4: FOR, IF, AND. The line is the one of DO.
DO LANGUAGE plpgsql $block$
DECLARE
    found_row record;
BEGIN
    FOR found_row IN SELECT i.number FROM item AS i LOOP
        IF found_row.number > 5 AND found_row.number < 10 THEN
            RAISE NOTICE 'found: %', found_row.number;
        END IF;
    END LOOP;
END;
$block$;

-- A query outside a function and outside a block is not a module, also with decisions in it.
SELECT
    i.number,
    CASE WHEN i.number > 5 OR i.name IS NULL THEN 'x' ELSE coalesce(i.name, 'y') END AS result
FROM item AS i
WHERE i.number > 0 AND i.number < 100;

CREATE VIEW small_item AS
SELECT i.number FROM item AS i WHERE i.number > 0 AND i.number < 10;

-- <script 3>, complexity 1. It has only one line.
DO $$ BEGIN RAISE NOTICE 'ended'; END; $$;
