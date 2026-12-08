-- C++ rows cannot satisfy the Python and Rust checks, so they go first.
DELETE FROM code_runs WHERE language = 'cpp';
DELETE FROM submissions WHERE language = 'cpp';

ALTER TABLE submissions
    DROP CONSTRAINT submissions_language_check,
    ADD CONSTRAINT submissions_language_check CHECK (language IN ('python', 'rust'));

ALTER TABLE code_runs
    DROP CONSTRAINT code_runs_language_check,
    ADD CONSTRAINT code_runs_language_check CHECK (language IN ('python', 'rust'));
