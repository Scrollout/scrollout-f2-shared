-- A line that starts with "\" is a command of psql, and not SQL. It counts as an empty line, so the lines after it keep their numbers.
\set ON_ERROR_STOP on

\connect postgres
-- Complexity 2: coalesce.
CREATE FUNCTION after_command(a integer) RETURNS integer
LANGUAGE sql IMMUTABLE
RETURN coalesce(a, 0);

\echo this AND that
-- <script 1>, complexity 2: IF.
DO $$
BEGIN
    IF current_database() = 'postgres' THEN
        RAISE NOTICE 'right database';
    END IF;
END;
$$;
\connect template1
-- A file can end with such a line.
\connect postgres
