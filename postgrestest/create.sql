-- The test replaces test_name and test_owner with names of two fixed lists, because PostgreSQL accepts no parameter there.
-- The name of an owner can have "-", so it needs the quotes.
CREATE DATABASE test_name OWNER "test_owner"; -- noqa: RF06
