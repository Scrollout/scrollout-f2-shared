-- The same step as for each database in deploy/chart/files/postgresql/10-databases.sql. The migrations give all rights.
DO $$
BEGIN
    EXECUTE format('REVOKE ALL ON DATABASE %I FROM PUBLIC', current_database());
END
$$;
