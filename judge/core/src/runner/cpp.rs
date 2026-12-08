use std::env;
use std::ffi::OsString;
use std::path::{Path, PathBuf};

const CXX_ENV: &str = "JUDGE_CXX";
const CXX_INCLUDE_DIR_ENV: &str = "JUDGE_CXX_INCLUDE_DIR";

/// The C++ compiler and an optional extra include directory, such as a local
/// copy of AtCoder Library. JUDGE_CXX defaults to `g++` on PATH. On the
/// worker, AtCoder Library is installed in /usr/local/include, which g++
/// searches already, so JUDGE_CXX_INCLUDE_DIR is left unset there.
#[derive(Debug, Clone)]
pub struct CppToolchain {
    cxx: PathBuf,
    include_dir: Option<PathBuf>,
}

impl CppToolchain {
    pub fn new(cxx: PathBuf, include_dir: Option<PathBuf>) -> Self {
        Self { cxx, include_dir }
    }

    pub fn from_env() -> Self {
        let cxx = env::var_os(CXX_ENV)
            .filter(|value| !value.is_empty())
            .map(PathBuf::from)
            .unwrap_or_else(|| PathBuf::from("g++"));
        let include_dir = env::var_os(CXX_INCLUDE_DIR_ENV)
            .filter(|value| !value.is_empty())
            .map(PathBuf::from);
        Self::new(cxx, include_dir)
    }

    pub fn cxx(&self) -> &Path {
        &self.cxx
    }

    pub fn include_dir(&self) -> Option<&Path> {
        self.include_dir.as_deref()
    }

    /// The compiler arguments that compile `source` into the binary `output`.
    pub fn compile_args(&self, source: &Path, output: &Path) -> Vec<OsString> {
        let mut args: Vec<OsString> = ["-std=gnu++20", "-O2"]
            .into_iter()
            .map(OsString::from)
            .collect();
        if let Some(include_dir) = &self.include_dir {
            args.push("-I".into());
            args.push(include_dir.into());
        }
        args.push("-o".into());
        args.push(output.into());
        args.push(source.into());
        args
    }
}

#[cfg(test)]
mod tests {
    use std::path::{Path, PathBuf};

    use super::CppToolchain;

    #[test]
    fn compile_args_use_gnu_cpp20_with_optimization() {
        let toolchain = CppToolchain::new(PathBuf::from("g++"), None);
        let args = toolchain.compile_args(Path::new("main.cpp"), Path::new("main"));

        assert_eq!(args, ["-std=gnu++20", "-O2", "-o", "main", "main.cpp"]);
    }

    #[test]
    fn compile_args_add_the_include_dir() {
        let toolchain =
            CppToolchain::new(PathBuf::from("g++"), Some(PathBuf::from("/opt/ac-library")));
        let args = toolchain.compile_args(Path::new("main.cpp"), Path::new("main"));

        assert_eq!(
            args,
            [
                "-std=gnu++20",
                "-O2",
                "-I",
                "/opt/ac-library",
                "-o",
                "main",
                "main.cpp"
            ]
        );
    }
}
