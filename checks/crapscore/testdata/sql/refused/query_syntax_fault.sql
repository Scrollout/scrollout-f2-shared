-- The same applies to a function in SQL whose body is a text.
CREATE FUNCTION refused_query() RETURNS integer LANGUAGE sql AS $$ SELECT 1 + + FROM; $$;
