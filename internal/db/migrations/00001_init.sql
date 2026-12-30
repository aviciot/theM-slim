-- +goose Up
-- Baseline migration (REQ-061). It creates no tables: later migrations use
-- gen_random_uuid() as a column default (plan §4), which is a core function
-- from PostgreSQL 13. Fail here, with a clear message, rather than in 00003.

-- +goose StatementBegin
DO $$
BEGIN
    PERFORM gen_random_uuid();
EXCEPTION WHEN undefined_function THEN
    RAISE EXCEPTION 'gen_random_uuid() is not available; PostgreSQL 13 or newer is required';
END
$$;
-- +goose StatementEnd

-- +goose Down
-- Nothing to undo: this migration creates nothing.
SELECT 1;
