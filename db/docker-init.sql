-- Runs once, the first time the Postgres container starts with an empty volume.
-- Creates a separate database for the automated tests, so running the tests
-- (which wipe their database) can never touch the app's data.
CREATE DATABASE school_test;
