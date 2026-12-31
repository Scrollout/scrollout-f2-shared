-- Functions in PL/pgSQL. Each comment "Complexity <n>" gives the calculation of the next module: 1, plus each decision.

-- Complexity 1.
CREATE FUNCTION straight() RETURNS integer
LANGUAGE plpgsql
AS $$
BEGIN
    RETURN 1;
END;
$$;

-- Complexity 5: IF, AND, ELSIF, OR. ELSE adds 0.
CREATE FUNCTION branches(a integer, b integer) RETURNS text
LANGUAGE plpgsql
AS $$
BEGIN
    IF a > 0 AND b > 0 THEN
        RETURN 'both';
    ELSIF a > 0 OR b > 0 THEN
        RETURN 'one';
    ELSE
        RETURN 'none';
    END IF;
END;
$$;

-- Complexity 3: a CASE statement with 2 branches and ELSE has 3 outcomes. Two values of one branch are one outcome.
CREATE FUNCTION case_with_default(a integer) RETURNS text
LANGUAGE plpgsql
AS $$
BEGIN
    CASE a
        WHEN 1, 2 THEN
            RETURN 'low';
        WHEN 3 THEN
            RETURN 'high';
        ELSE
            RETURN 'other';
    END CASE;
END;
$$;

-- Complexity 4: without ELSE, the implicit default is the third outcome. The OR adds 1.
CREATE FUNCTION case_without_default(a integer) RETURNS text
LANGUAGE plpgsql
AS $$
BEGIN
    CASE
        WHEN a < 0 OR a > 100 THEN
            RETURN 'outside';
        WHEN a > 50 THEN
            RETURN 'high';
    END CASE;
END;
$$;

-- Complexity 3: EXIT WHEN, CONTINUE WHEN. A LOOP without a condition adds 0.
CREATE FUNCTION loop_with_exit() RETURNS integer
LANGUAGE plpgsql
AS $$
DECLARE
    i integer := 0;
BEGIN
    LOOP
        i := i + 1;
        CONTINUE WHEN i < 5;
        EXIT WHEN i > 10;
    END LOOP;
    RETURN i;
END;
$$;

-- Complexity 2: IF. EXIT and CONTINUE without WHEN, and a label, add 0.
CREATE FUNCTION loop_with_label() RETURNS integer
LANGUAGE plpgsql
AS $$
DECLARE
    i integer := 0;
BEGIN
    <<outside>>
    LOOP
        i := i + 1;
        IF i > 10 THEN
            EXIT outside;
        END IF;
        CONTINUE outside;
    END LOOP;
    RETURN i;
END;
$$;

-- Complexity 7: WHILE, AND, FOR over numbers, FOR over a query, OR in this query, FOREACH.
CREATE FUNCTION loops(list integer []) RETURNS integer
LANGUAGE plpgsql
AS $$
DECLARE
    total integer := 0;
    element integer;
    found_row record;
BEGIN
    WHILE total < 10 AND total >= 0 LOOP
        total := total + 1;
    END LOOP;
    FOR i IN 1..10 LOOP
        total := total + i;
    END LOOP;
    FOR found_row IN SELECT t.n FROM generate_series(1, 9) AS t (n) WHERE t.n = 1 OR t.n = 5 LOOP
        total := total + found_row.n;
    END LOOP;
    FOREACH element IN ARRAY list LOOP
        total := total + element;
    END LOOP;
    RETURN total;
END;
$$;

-- Complexity 3: FOR over the text of a query, FOR over a cursor. A command in a text is not read.
CREATE FUNCTION more_loops() RETURNS integer
LANGUAGE plpgsql
AS $$
DECLARE
    total integer := 0;
    found_row record;
    list CURSOR FOR SELECT t.n FROM generate_series(1, 9) AS t (n);
BEGIN
    FOR found_row IN EXECUTE 'SELECT 1 AS n' LOOP
        total := total + found_row.n;
    END LOOP;
    FOR one_row IN list LOOP
        total := total + one_row.n;
    END LOOP;
    RETURN total;
END;
$$;

-- Complexity 3: two clauses WHEN, each one is entered or not. The OR joins two names of faults of one clause, so it adds 0.
CREATE FUNCTION handlers(a integer) RETURNS integer
LANGUAGE plpgsql
AS $$
BEGIN
    RETURN 100 / a;
EXCEPTION
    WHEN division_by_zero OR numeric_value_out_of_range THEN
        RETURN 0;
    WHEN OTHERS THEN
        RAISE;
END;
$$;

-- Complexity 7: coalesce in DECLARE, AND in SELECT INTO, OR in PERFORM, CASE in an assignment, coalesce in RAISE, AND in RETURN.
CREATE FUNCTION decisions_in_queries(a integer) RETURNS boolean
LANGUAGE plpgsql
AS $$
DECLARE
    low integer := coalesce(a, 0);
    total integer;
BEGIN
    SELECT count(*) INTO total FROM generate_series(1, 9) AS t (n) WHERE t.n > low AND t.n < 5;
    PERFORM t.n FROM generate_series(1, 9) AS t (n) WHERE t.n = 1 OR t.n = 2;
    total := CASE WHEN total > 5 THEN 5 ELSE total END;
    RAISE NOTICE 'this AND that: %', coalesce(total, 0);
    RETURN total > 0 AND low > 0;
END;
$$;

-- Complexity 3: OR in RETURN QUERY, IF. A block inside a block adds 0.
CREATE FUNCTION rows_of_query(a integer) RETURNS SETOF integer
LANGUAGE plpgsql
AS $$
BEGIN
    BEGIN
        RETURN QUERY SELECT t.n FROM generate_series(1, 9) AS t (n) WHERE t.n = a OR t.n = 1;
    END;
    IF NOT FOUND THEN
        RETURN NEXT 0;
    END IF;
END;
$$;

-- Complexity 2: IF. A procedure is a module too.
CREATE PROCEDURE stop_if_negative(a integer)
LANGUAGE plpgsql
AS $$
BEGIN
    IF a < 0 THEN
        RAISE EXCEPTION 'negative: %', a;
    END IF;
END;
$$;
