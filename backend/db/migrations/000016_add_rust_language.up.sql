-- Rust joins Python as a submission and code run language. A Rust submission
-- that does not compile ends as 'ce'; the worker keeps the compiler output in
-- compile_error (NULL for every other result) so the submitter can see why.
ALTER TABLE submissions
    DROP CONSTRAINT submissions_language_check,
    ADD CONSTRAINT submissions_language_check CHECK (language IN ('python', 'rust')),
    ADD COLUMN compile_error text;

ALTER TABLE code_runs
    DROP CONSTRAINT code_runs_language_check,
    ADD CONSTRAINT code_runs_language_check CHECK (language IN ('python', 'rust'));
