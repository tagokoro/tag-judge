use std::ffi::OsString;
use std::fs;
use std::path::{Path, PathBuf};

use crate::models::Language;
use crate::runner::rust::RustToolchain;
use crate::runner::{
    COMPILE_TIME_LIMIT_MS, CompileOutcome, ExecutionOutput, Program, RunRequest, Runner,
    python_program,
};

mod sandbox;

use sandbox::{Limits, Sandbox};

const MEMORY_LIMIT_KB: u32 = 262_144;
const COMPILE_MEMORY_LIMIT_KB: u32 = 1_048_576;
// rustc runs its own threads and then the cc and ld processes.
const COMPILE_PROCESSES: u32 = 64;
const COMPILE_OPEN_FILES: u32 = 512;

pub struct IsolateRunner {
    rust: RustToolchain,
}

impl IsolateRunner {
    pub fn new() -> Result<Self, String> {
        Ok(Self::with_rust_toolchain(RustToolchain::from_env()))
    }

    pub fn with_rust_toolchain(rust: RustToolchain) -> Self {
        Self { rust }
    }

    // Compilation is sandboxed too: a macro such as include_str! would
    // otherwise read any host file into the program or its error output.
    fn compile_rust(&self, source_code: &str) -> Result<CompileOutcome, String> {
        let rustc = self.rust.rustc();
        if !rustc.is_absolute() {
            return Err(format!(
                "JUDGE_RUSTC must be an absolute path for the isolate runner, got {}",
                rustc.display()
            ));
        }
        let mut dirs = vec![rust_sysroot(rustc)?];
        dirs.extend(self.rust.env_dir().map(Path::to_path_buf));
        dirs.retain(|dir| !dir.starts_with("/usr"));

        let sandbox = Sandbox::new()?;
        fs::write(sandbox.box_dir().join("main.rs"), source_code)
            .map_err(|error| format!("failed to copy source code into isolate box: {}", error))?;
        let mut command = vec![OsString::from(rustc)];
        // /usr/bin/cc is a symlink through /etc/alternatives, which the box
        // does not mount, so rustc gets the linker's real path instead.
        let mut linker = OsString::from("-Clinker=");
        linker.push(resolve_linker()?);
        command.push(linker);
        // Relative to isolate's working directory, /box, so errors say main.rs.
        command.extend(
            self.rust
                .compile_args(Path::new("main.rs"), Path::new("main"))?,
        );
        let limits = Limits {
            time_ms: COMPILE_TIME_LIMIT_MS,
            wall_time_ms: COMPILE_TIME_LIMIT_MS + 10_000,
            memory_kb: COMPILE_MEMORY_LIMIT_KB,
            processes: Some(COMPILE_PROCESSES),
            open_files: Some(COMPILE_OPEN_FILES),
            dirs,
            env: vec![String::from("PATH=/usr/bin:/bin")],
        };
        let output = sandbox.run(&limits, "", &command)?;
        if output.timed_out {
            return Ok(CompileOutcome::Failed(String::from(
                "Compilation timed out",
            )));
        }
        if !output.status_success {
            return Ok(CompileOutcome::Failed(output.stderr));
        }

        let dir = tempfile::tempdir().map_err(|error| error.to_string())?;
        let binary_path = dir.path().join("main");
        fs::copy(sandbox.box_dir().join("main"), &binary_path)
            .map_err(|error| format!("failed to copy binary out of isolate box: {}", error))?;
        Ok(CompileOutcome::Ready(Program {
            language: Language::Rust,
            path: binary_path,
            _dir: dir,
        }))
    }
}

impl Runner for IsolateRunner {
    fn compile(&self, language: Language, source_code: &str) -> Result<CompileOutcome, String> {
        match language {
            Language::Python => python_program(source_code),
            Language::Rust => self.compile_rust(source_code),
        }
    }

    fn run(&self, request: RunRequest<'_>) -> Result<ExecutionOutput, String> {
        let (file_name, command) = match request.program.language() {
            Language::Python => ("main.py", vec!["/usr/bin/python3", "/box/main.py"]),
            Language::Rust => ("main", vec!["/box/main"]),
        };
        let sandbox = Sandbox::new()?;
        fs::copy(request.program.path(), sandbox.box_dir().join(file_name))
            .map_err(|error| format!("failed to copy program into isolate box: {}", error))?;
        let limits = Limits {
            time_ms: request.time_limit_ms,
            wall_time_ms: request.time_limit_ms + 1_000,
            memory_kb: MEMORY_LIMIT_KB,
            processes: None,
            open_files: None,
            dirs: vec![],
            env: vec![],
        };
        let command: Vec<OsString> = command.into_iter().map(OsString::from).collect();
        sandbox.run(&limits, request.input, &command)
    }
}

fn resolve_linker() -> Result<PathBuf, String> {
    let linker = fs::canonicalize("/usr/bin/cc")
        .map_err(|error| format!("failed to resolve the C linker /usr/bin/cc: {}", error))?;
    if !linker.starts_with("/usr") {
        return Err(format!(
            "the C linker {} is outside /usr and not visible in the isolate box",
            linker.display()
        ));
    }
    Ok(linker)
}

/// The toolchain directory holding rustc's bin/ and lib/, which rustc needs
/// to find its standard library inside the sandbox.
fn rust_sysroot(rustc: &Path) -> Result<PathBuf, String> {
    let resolved = fs::canonicalize(rustc)
        .map_err(|error| format!("failed to resolve {}: {}", rustc.display(), error))?;
    resolved
        .parent()
        .and_then(Path::parent)
        .map(Path::to_path_buf)
        .ok_or_else(|| format!("{} is not inside a toolchain", resolved.display()))
}
