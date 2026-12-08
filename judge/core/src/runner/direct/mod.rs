use std::ffi::OsString;
use std::path::Path;
use std::process::Command;

use crate::models::Language;
use crate::runner::cpp::CppToolchain;
use crate::runner::rust::RustToolchain;
use crate::runner::{
    COMPILE_TIME_LIMIT_MS, CompileOutcome, ExecutionOutput, Program, RunRequest, Runner,
    python_program, write_source,
};

mod process;

pub struct DirectRunner {
    rust: RustToolchain,
    cpp: CppToolchain,
}

impl DirectRunner {
    pub fn new() -> Self {
        Self::with_rust_toolchain(RustToolchain::from_env())
    }

    pub fn with_rust_toolchain(rust: RustToolchain) -> Self {
        Self {
            rust,
            cpp: CppToolchain::from_env(),
        }
    }

    pub fn with_cpp_toolchain(cpp: CppToolchain) -> Self {
        Self {
            rust: RustToolchain::from_env(),
            cpp,
        }
    }

    fn compile_rust(&self, source_code: &str) -> Result<CompileOutcome, String> {
        // Relative paths keep the temporary directory out of compiler errors.
        let args = self
            .rust
            .compile_args(Path::new("main.rs"), Path::new("main"))?;
        compile(Language::Rust, source_code, self.rust.rustc(), args)
    }

    fn compile_cpp(&self, source_code: &str) -> Result<CompileOutcome, String> {
        let args = self
            .cpp
            .compile_args(Path::new("main.cpp"), Path::new("main"));
        compile(Language::Cpp, source_code, self.cpp.cxx(), args)
    }
}

/// Compiles the source written out as the language's file into `main` in the
/// same directory, which the compiler runs in.
fn compile(
    language: Language,
    source_code: &str,
    compiler: &Path,
    args: Vec<OsString>,
) -> Result<CompileOutcome, String> {
    let (dir, _) = write_source(language, source_code)?;
    let mut command = Command::new(compiler);
    command.args(args).current_dir(dir.path());

    let output = process::exec(command, "", COMPILE_TIME_LIMIT_MS)
        .map_err(|error| format!("failed to run {}: {}", compiler.display(), error))?;
    if output.timed_out {
        return Ok(CompileOutcome::Failed(String::from(
            "Compilation timed out",
        )));
    }
    if !output.status_success {
        return Ok(CompileOutcome::Failed(output.stderr));
    }
    Ok(CompileOutcome::Ready(Program {
        language,
        path: dir.path().join("main"),
        _dir: dir,
    }))
}

impl Runner for DirectRunner {
    fn compile(&self, language: Language, source_code: &str) -> Result<CompileOutcome, String> {
        match language {
            Language::Python => python_program(source_code),
            Language::Rust => self.compile_rust(source_code),
            Language::Cpp => self.compile_cpp(source_code),
        }
    }

    fn run(&self, request: RunRequest<'_>) -> Result<ExecutionOutput, String> {
        let command = match request.program.language() {
            Language::Python => {
                let mut command = Command::new("python3");
                command.arg(request.program.path());
                command
            }
            Language::Rust | Language::Cpp => Command::new(request.program.path()),
        };
        process::exec(command, request.input, request.time_limit_ms)
    }
}
