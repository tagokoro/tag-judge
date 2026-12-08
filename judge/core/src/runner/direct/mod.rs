use std::path::Path;
use std::process::Command;

use crate::models::Language;
use crate::runner::rust::RustToolchain;
use crate::runner::{
    COMPILE_TIME_LIMIT_MS, CompileOutcome, ExecutionOutput, Program, RunRequest, Runner,
    python_program, write_source,
};

mod process;

pub struct DirectRunner {
    rust: RustToolchain,
}

impl DirectRunner {
    pub fn new() -> Self {
        Self::with_rust_toolchain(RustToolchain::from_env())
    }

    pub fn with_rust_toolchain(rust: RustToolchain) -> Self {
        Self { rust }
    }

    fn compile_rust(&self, source_code: &str) -> Result<CompileOutcome, String> {
        let (dir, _) = write_source(Language::Rust, source_code)?;
        // Relative paths keep the temporary directory out of compiler errors.
        let mut command = Command::new(self.rust.rustc());
        command
            .args(
                self.rust
                    .compile_args(Path::new("main.rs"), Path::new("main"))?,
            )
            .current_dir(dir.path());

        let output = process::exec(command, "", COMPILE_TIME_LIMIT_MS)
            .map_err(|error| format!("failed to run rustc: {}", error))?;
        if output.timed_out {
            return Ok(CompileOutcome::Failed(String::from(
                "Compilation timed out",
            )));
        }
        if !output.status_success {
            return Ok(CompileOutcome::Failed(output.stderr));
        }
        Ok(CompileOutcome::Ready(Program {
            language: Language::Rust,
            path: dir.path().join("main"),
            _dir: dir,
        }))
    }
}

impl Runner for DirectRunner {
    fn compile(&self, language: Language, source_code: &str) -> Result<CompileOutcome, String> {
        match language {
            Language::Python => python_program(source_code),
            Language::Rust => self.compile_rust(source_code),
        }
    }

    fn run(&self, request: RunRequest<'_>) -> Result<ExecutionOutput, String> {
        let command = match request.program.language() {
            Language::Python => {
                let mut command = Command::new("python3");
                command.arg(request.program.path());
                command
            }
            Language::Rust => Command::new(request.program.path()),
        };
        process::exec(command, request.input, request.time_limit_ms)
    }
}
