pub mod cpp;
pub mod direct;
pub mod isolate;
pub mod rust;

use std::fs;
use std::path::{Path, PathBuf};

use tempfile::TempDir;

use crate::models::Language;

/// Wall-clock budget for compiling one submission.
pub const COMPILE_TIME_LIMIT_MS: u32 = 20_000;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum RunnerKind {
    Direct,
    Isolate,
}

impl RunnerKind {
    pub fn default_for_current_os() -> Self {
        if cfg!(target_os = "linux") {
            Self::Isolate
        } else {
            Self::Direct
        }
    }
}

#[derive(Debug)]
pub struct ExecutionOutput {
    pub stdout: String,
    pub stderr: String,
    pub status_success: bool,
    pub runtime_ms: u128,
    pub timed_out: bool,
}

/// A submission made ready to run: the Python source written out, or the
/// binary compiled from Rust or C++ source. The file is removed with the program.
pub struct Program {
    language: Language,
    path: PathBuf,
    _dir: TempDir,
}

impl Program {
    pub fn language(&self) -> Language {
        self.language
    }

    pub fn path(&self) -> &Path {
        &self.path
    }
}

pub enum CompileOutcome {
    Ready(Program),
    /// The submission does not compile. The message is the compiler output
    /// shown to the submitter.
    Failed(String),
}

pub struct RunRequest<'a> {
    pub program: &'a Program,
    pub input: &'a str,
    pub time_limit_ms: u32,
}

pub trait Runner {
    /// Prepares the submission once; the result is then run for every case.
    fn compile(&self, language: Language, source_code: &str) -> Result<CompileOutcome, String>;
    fn run(&self, request: RunRequest<'_>) -> Result<ExecutionOutput, String>;
}

pub fn default_runner() -> Result<Box<dyn Runner>, String> {
    runner_for_kind(RunnerKind::default_for_current_os())
}

pub fn runner_for_kind(kind: RunnerKind) -> Result<Box<dyn Runner>, String> {
    match kind {
        RunnerKind::Direct => Ok(Box::new(direct::DirectRunner::new())),
        RunnerKind::Isolate => {
            isolate::IsolateRunner::new().map(|runner| Box::new(runner) as Box<dyn Runner>)
        }
    }
}

fn source_file_name(language: Language) -> &'static str {
    match language {
        Language::Python => "main.py",
        Language::Rust => "main.rs",
        Language::Cpp => "main.cpp",
    }
}

/// Writes the source into a fresh directory and returns both.
fn write_source(language: Language, source_code: &str) -> Result<(TempDir, PathBuf), String> {
    let dir = tempfile::tempdir().map_err(|error| error.to_string())?;
    let path = dir.path().join(source_file_name(language));
    fs::write(&path, source_code).map_err(|error| error.to_string())?;
    Ok((dir, path))
}

/// A Python program needs no compilation: it runs from its source file.
fn python_program(source_code: &str) -> Result<CompileOutcome, String> {
    let (dir, path) = write_source(Language::Python, source_code)?;
    Ok(CompileOutcome::Ready(Program {
        language: Language::Python,
        path,
        _dir: dir,
    }))
}

#[cfg(test)]
mod tests {
    use super::{RunnerKind, runner_for_kind};

    #[test]
    fn default_runner_kind_matches_target_os() {
        #[cfg(target_os = "linux")]
        assert_eq!(RunnerKind::default_for_current_os(), RunnerKind::Isolate);

        #[cfg(not(target_os = "linux"))]
        assert_eq!(RunnerKind::default_for_current_os(), RunnerKind::Direct);
    }

    #[test]
    fn runner_factory_creates_requested_runner() {
        assert!(runner_for_kind(RunnerKind::Direct).is_ok());
    }
}
