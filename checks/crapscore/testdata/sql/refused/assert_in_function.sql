-- A function has the same rules as a block.
CREATE FUNCTION refused_assert(a integer) RETURNS integer
LANGUAGE plpgsql
AS $$
BEGIN
    ASSERT a > 0, 'not positive';
    RETURN a;
END;
$$;
