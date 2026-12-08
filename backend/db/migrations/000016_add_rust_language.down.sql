-- Rust rows cannot satisfy the Python-only checks, so they go first.
DELETE FROM code_runs WHERE language = 'rust';
DELETE FROM submissions WHERE language = 'rust';

ALTER TABLE code_runs
    DROP CONSTRAINT code_runs_language_check,
    ADD CONSTRAINT code_runs_language_check CHECK (language IN ('python'));

ALTER TABLE submissions
    DROP COLUMN compile_error,
    DROP CONSTRAINT submissions_language_check,
    ADD CONSTRAINT submissions_language_check CHECK (language IN ('python'));
