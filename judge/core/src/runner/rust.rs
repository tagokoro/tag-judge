use std::env;
use std::ffi::OsString;
use std::fs;
use std::path::{Path, PathBuf};

const RUSTC_ENV: &str = "JUDGE_RUSTC";
const RUST_ENV_DIR_ENV: &str = "JUDGE_RUST_ENV_DIR";

/// Where rustc and the bundled crates (built by judge/rust-env/build.sh) live.
/// JUDGE_RUSTC defaults to `rustc` on PATH; without JUDGE_RUST_ENV_DIR,
/// submissions compile against the standard library only.
#[derive(Debug, Clone)]
pub struct RustToolchain {
    rustc: PathBuf,
    env_dir: Option<PathBuf>,
}

impl RustToolchain {
    pub fn new(rustc: PathBuf, env_dir: Option<PathBuf>) -> Self {
        Self { rustc, env_dir }
    }

    pub fn from_env() -> Self {
        let rustc = env::var_os(RUSTC_ENV)
            .filter(|value| !value.is_empty())
            .map(PathBuf::from)
            .unwrap_or_else(|| PathBuf::from("rustc"));
        let env_dir = env::var_os(RUST_ENV_DIR_ENV)
            .filter(|value| !value.is_empty())
            .map(PathBuf::from);
        Self::new(rustc, env_dir)
    }

    pub fn rustc(&self) -> &Path {
        &self.rustc
    }

    pub fn env_dir(&self) -> Option<&Path> {
        self.env_dir.as_deref()
    }

    /// The rustc arguments that compile `source` into the binary `output`.
    pub fn compile_args(&self, source: &Path, output: &Path) -> Result<Vec<OsString>, String> {
        let mut args: Vec<OsString> = [
            "--edition=2021",
            "--crate-type=bin",
            "--crate-name=main",
            "-Copt-level=3",
            "-Cdebuginfo=0",
        ]
        .into_iter()
        .map(OsString::from)
        .collect();
        args.push("-o".into());
        args.push(output.into());

        if let Some(env_dir) = &self.env_dir {
            let mut dependency = OsString::from("dependency=");
            dependency.push(env_dir.join("deps"));
            args.push("-L".into());
            args.push(dependency);

            let externs_path = env_dir.join("externs.txt");
            let externs = fs::read_to_string(&externs_path).map_err(|error| {
                format!(
                    "failed to read Rust crate list {}: {}",
                    externs_path.display(),
                    error
                )
            })?;
            for line in externs.lines().filter(|line| !line.trim().is_empty()) {
                args.push("--extern".into());
                args.push(line.trim().into());
            }
        }

        args.push(source.into());
        Ok(args)
    }
}

#[cfg(test)]
mod tests {
    use std::path::{Path, PathBuf};

    use super::RustToolchain;

    #[test]
    fn compile_args_without_env_dir_use_std_only() {
        let toolchain = RustToolchain::new(PathBuf::from("rustc"), None);
        let args = toolchain
            .compile_args(Path::new("main.rs"), Path::new("main"))
            .unwrap();

        assert!(!args.iter().any(|arg| arg == "--extern"));
        assert_eq!(args.last().unwrap(), "main.rs");
    }

    #[test]
    fn compile_args_link_every_listed_crate() {
        let env_dir = tempfile::tempdir().unwrap();
        std::fs::write(
            env_dir.path().join("externs.txt"),
            "proconio=/env/deps/libproconio.rlib\n\nitertools=/env/deps/libitertools.rlib\n",
        )
        .unwrap();
        let toolchain =
            RustToolchain::new(PathBuf::from("rustc"), Some(env_dir.path().to_path_buf()));
        let args = toolchain
            .compile_args(Path::new("main.rs"), Path::new("main"))
            .unwrap();

        let externs: Vec<_> = args
            .windows(2)
            .filter(|pair| pair[0] == "--extern")
            .map(|pair| pair[1].clone())
            .collect();
        assert_eq!(
            externs,
            [
                "proconio=/env/deps/libproconio.rlib",
                "itertools=/env/deps/libitertools.rlib"
            ]
        );
    }

    #[test]
    fn compile_args_fail_when_crate_list_is_missing() {
        let env_dir = tempfile::tempdir().unwrap();
        let toolchain =
            RustToolchain::new(PathBuf::from("rustc"), Some(env_dir.path().to_path_buf()));

        assert!(
            toolchain
                .compile_args(Path::new("main.rs"), Path::new("main"))
                .is_err()
        );
    }
}
