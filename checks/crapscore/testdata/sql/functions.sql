-- Functions in SQL. Each comment "Complexity <n>" gives the calculation of the next module: 1, plus each decision.
-- The line of a module is the one of its word CREATE or DO. A comment before it is not part of the module.
-- The name is the one after CREATE FUNCTION, with its schema if it has one. A second function with this name gets #2.

-- Complexity 1.
CREATE FUNCTION one() RETURNS integer
LANGUAGE sql IMMUTABLE
RETURN 1;

-- Complexity 3: CASE with 2 branches and ELSE has 3 outcomes.
CREATE FUNCTION size_name(size integer) RETURNS text
LANGUAGE sql IMMUTABLE
RETURN CASE WHEN size > 100 THEN 'large' WHEN size > 10 THEN 'medium' ELSE 'small' END;

-- Complexity 3: without ELSE, the implicit default is the third outcome. This CASE compares one value.
CREATE FUNCTION color_name(color integer) RETURNS text
LANGUAGE sql IMMUTABLE
RETURN CASE color WHEN 1 THEN 'red' WHEN 2 THEN 'green' END;

-- Complexity 4: AND, OR, AND. NOT adds 0.
CREATE FUNCTION is_valid(low integer, high integer) RETURNS boolean
LANGUAGE sql IMMUTABLE
RETURN (low > 0 AND high > low) OR (low = 0 AND NOT high = 0);

-- Complexity 3: AND two times. The parser joins both into one list with 3 parts.
CREATE FUNCTION are_positive(a integer, b integer, c integer) RETURNS boolean
LANGUAGE sql IMMUTABLE
RETURN a > 0 AND b > 0 AND c > 0;

-- Complexity 3: coalesce with 3 arguments. Each one after the first is a decision.
CREATE FUNCTION first_text(a text, b text) RETURNS text
LANGUAGE sql IMMUTABLE
RETURN coalesce(a, b, 'none');

-- Complexity 5: coalesce, CASE with one branch, OR, and the coalesce inside.
CREATE FUNCTION nested(a integer, b integer) RETURNS integer
LANGUAGE sql IMMUTABLE
RETURN coalesce(a, CASE WHEN b > 0 OR b < -10 THEN coalesce(b, 0) ELSE 1 END);

-- Complexity 1: AND and OR in a text and in a comment are no decisions.
CREATE FUNCTION only_text() RETURNS text
LANGUAGE sql IMMUTABLE
RETURN 'this AND that OR nothing'; -- this AND that

CREATE TABLE entry (
    number integer PRIMARY KEY,
    name text,
    size integer NOT NULL
);

-- Complexity 4: AND in WHERE, AND in ON, coalesce. The queries of one function belong to one module.
CREATE FUNCTION entry_name() RETURNS text
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT count(*) AS total FROM entry WHERE entry.size > 0 AND entry.number = 7;
    SELECT coalesce(first_entry.name, 'none') AS name
    FROM entry AS first_entry
    INNER JOIN entry AS second_entry ON first_entry.number = second_entry.number AND second_entry.size > 0
    WHERE first_entry.number = 7;
END;

-- Complexity 3: OR, CASE with one branch. The body is a text between $$.
CREATE FUNCTION body_between_signs(a integer) RETURNS integer
LANGUAGE sql IMMUTABLE
AS $$
    SELECT CASE WHEN a < 0 OR a > 10 THEN 0 ELSE a END;
$$;

-- Complexity 2: AND. The body is a text in quotes. OR REPLACE is not an OR.
CREATE OR REPLACE FUNCTION body_in_quotes(a integer) RETURNS boolean
LANGUAGE sql IMMUTABLE
AS 'SELECT a > 0 AND a < 10';

CREATE SCHEMA app;

-- Complexity 2: coalesce. Its name is app.one.
CREATE FUNCTION app.one(a integer) RETURNS integer
LANGUAGE sql IMMUTABLE
RETURN coalesce(a, 1);

-- Complexity 2: AND. Its name is one#2, because its arguments are different.
CREATE FUNCTION one(a integer) RETURNS boolean
LANGUAGE sql IMMUTABLE
RETURN a = 1 AND a IS NOT NULL;

-- Complexity 3: OR, coalesce. A procedure is a module too.
CREATE PROCEDURE remove_entries(wanted integer)
LANGUAGE sql
AS $$
    DELETE FROM entry WHERE entry.number = wanted OR entry.size < coalesce(wanted, 0);
$$;
