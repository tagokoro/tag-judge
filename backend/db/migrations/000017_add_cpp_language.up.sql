-- C++ joins Python and Rust. Like Rust, a C++ submission that does not
-- compile ends as 'ce' with the compiler output in compile_error.
ALTER TABLE submissions
    DROP CONSTRAINT submissions_language_check,
    ADD CONSTRAINT submissions_language_check CHECK (language IN ('python', 'rust', 'cpp'));

ALTER TABLE code_runs
    DROP CONSTRAINT code_runs_language_check,
    ADD CONSTRAINT code_runs_language_check CHECK (language IN ('python', 'rust', 'cpp'));
