use std::collections::HashMap;
use std::ffi::OsString;
use std::fs::{self, File, OpenOptions};
use std::path::Path;
use std::path::PathBuf;
use std::process::Command;
use std::thread;
use std::time::Duration;

use crate::runner::ExecutionOutput;
use fs2::FileExt;

const MAX_BOX_ID: u32 = 1_000;
const LOCK_DIR: &str = "/tmp/tag-judge-isolate-boxes";
const BOX_ID_RETRY_INTERVAL_MS: u64 = 10;

/// Resource limits and extra mounts for one `isolate --run`.
pub struct Limits {
    pub time_ms: u32,
    pub wall_time_ms: u32,
    pub memory_kb: u32,
    /// None keeps isolate's default of a single process.
    pub processes: Option<u32>,
    pub open_files: Option<u32>,
    /// Host directories made visible, read-only, at the same path.
    pub dirs: Vec<PathBuf>,
    pub env: Vec<String>,
}

/// One initialized isolate box, cleaned up and released on drop. Files placed
/// in `box_dir()` appear in the sandbox under /box.
pub struct Sandbox {
    cleanup: Cleanup,
    box_dir: PathBuf,
    workspace: tempfile::TempDir,
}

impl Sandbox {
    pub fn new() -> Result<Self, String> {
        let reservation = reserve_box_id()?;
        let cleanup = Cleanup::new(reservation);
        let box_id_arg = format!("--box-id={}", cleanup.box_id());
        let workspace = tempfile::tempdir().map_err(|error| error.to_string())?;

        let cleanup_output = Command::new(isolate_binary())
            .arg("--cg")
            .arg(&box_id_arg)
            .arg("--cleanup")
            .output()
            .map_err(|error| format!("failed to execute isolate --cleanup: {}", error))?;

        if !cleanup_output.status.success() && cleanup_output.status.code() != Some(1) {
            return Err(format!(
                "isolate --cleanup failed: {}",
                String::from_utf8_lossy(&cleanup_output.stderr).trim()
            ));
        }

        let init_output = Command::new(isolate_binary())
            .arg("--cg")
            .arg(&box_id_arg)
            .arg("--init")
            .output()
            .map_err(|error| format!("failed to execute isolate --init: {}", error))?;

        if !init_output.status.success() {
            return Err(format!(
                "isolate --init failed: {}",
                String::from_utf8_lossy(&init_output.stderr).trim()
            ));
        }

        let box_root = String::from_utf8_lossy(&init_output.stdout)
            .trim()
            .to_string();
        if box_root.is_empty() {
            return Err(String::from("isolate --init did not return box path"));
        }

        Ok(Self {
            cleanup,
            box_dir: Path::new(&box_root).join("box"),
            workspace,
        })
    }

    pub fn box_dir(&self) -> &Path {
        &self.box_dir
    }

    /// Runs `command` inside the box with `input` on stdin.
    pub fn run(
        &self,
        limits: &Limits,
        input: &str,
        command: &[OsString],
    ) -> Result<ExecutionOutput, String> {
        let meta_path = self.workspace.path().join("meta.txt");
        fs::write(self.box_dir.join("stdin.txt"), input)
            .map_err(|error| format!("failed to copy stdin into isolate box: {}", error))?;

        let time_limit_secs = limits.time_ms as f64 / 1_000.0;
        let wall_time_secs = limits.wall_time_ms as f64 / 1_000.0;
        let mut isolate = Command::new(isolate_binary());
        isolate
            .arg("--cg")
            .arg(format!("--box-id={}", self.cleanup.box_id()))
            .arg("--run")
            .arg(format!("--meta={}", meta_path.display()))
            .arg(format!("--time={:.3}", time_limit_secs))
            .arg(format!("--wall-time={:.3}", wall_time_secs))
            .arg(format!("--cg-mem={}", limits.memory_kb));
        if let Some(processes) = limits.processes {
            isolate.arg(format!("--processes={}", processes));
        }
        if let Some(open_files) = limits.open_files {
            isolate.arg(format!("--open-files={}", open_files));
        }
        for dir in &limits.dirs {
            isolate.arg(format!("--dir={}", dir.display()));
        }
        for variable in &limits.env {
            isolate.arg(format!("--env={}", variable));
        }
        let run_output = isolate
            .arg("--stdin=stdin.txt")
            .arg("--stdout=stdout.txt")
            .arg("--stderr=stderr.txt")
            .arg("--")
            .args(command)
            .output()
            .map_err(|error| format!("failed to execute isolate --run: {}", error))?;

        let stdout = read_optional_file(&self.box_dir.join("stdout.txt"))?;
        let stderr = read_optional_file(&self.box_dir.join("stderr.txt"))?;
        let meta = read_meta(&meta_path)?;
        let timed_out = matches!(meta.get("status").map(String::as_str), Some("TO"));
        let runtime_ms = parse_runtime_ms(&meta);
        let status_success = run_output.status.success() && !timed_out;

        let isolate_stderr = String::from_utf8_lossy(&run_output.stderr)
            .trim()
            .to_string();
        if !timed_out
            && !run_output.status.success()
            && stderr.is_empty()
            && !isolate_stderr.is_empty()
        {
            return Err(format!("isolate --run failed: {}", isolate_stderr));
        }

        Ok(ExecutionOutput {
            stdout,
            stderr,
            status_success,
            runtime_ms,
            timed_out,
        })
    }
}

fn isolate_binary() -> PathBuf {
    PathBuf::from("isolate")
}

fn reserve_box_id() -> Result<BoxReservation, String> {
    let lock_dir = lock_dir();
    fs::create_dir_all(&lock_dir)
        .map_err(|error| format!("failed to create isolate lock dir: {}", error))?;

    let mut attempt = 0_u32;

    loop {
        let box_id = attempt % MAX_BOX_ID;
        attempt = attempt.wrapping_add(1);
        let lock_path = lock_dir.join(format!("{box_id}.lock"));
        let lock_file = OpenOptions::new()
            .create(true)
            .read(true)
            .write(true)
            .open(&lock_path)
            .map_err(|error| {
                format!(
                    "failed to open isolate lock file {}: {}",
                    lock_path.display(),
                    error
                )
            })?;

        match lock_file.try_lock_exclusive() {
            Ok(()) => {
                return Ok(BoxReservation {
                    box_id,
                    _lock_file: lock_file,
                });
            }
            Err(error) if error.kind() == std::io::ErrorKind::WouldBlock => {
                if attempt % MAX_BOX_ID == 0 {
                    thread::sleep(Duration::from_millis(BOX_ID_RETRY_INTERVAL_MS));
                }
            }
            Err(error) => {
                return Err(format!("failed to lock isolate box {}: {}", box_id, error));
            }
        }
    }
}

fn lock_dir() -> PathBuf {
    PathBuf::from(LOCK_DIR)
}

fn read_optional_file(path: &Path) -> Result<String, String> {
    match fs::read_to_string(path) {
        Ok(contents) => Ok(contents),
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => Ok(String::new()),
        Err(error) => Err(error.to_string()),
    }
}

fn read_meta(path: &Path) -> Result<HashMap<String, String>, String> {
    let meta_text = read_optional_file(path)?;
    let mut meta = HashMap::new();

    for line in meta_text.lines() {
        if let Some((key, value)) = line.split_once(':') {
            meta.insert(key.trim().to_string(), value.trim().to_string());
        }
    }

    Ok(meta)
}

fn parse_runtime_ms(meta: &HashMap<String, String>) -> u128 {
    let seconds = meta
        .get("time-wall")
        .or_else(|| meta.get("time"))
        .and_then(|value| value.parse::<f64>().ok())
        .unwrap_or(0.0);

    (seconds * 1_000.0) as u128
}

struct BoxReservation {
    box_id: u32,
    _lock_file: File,
}

struct Cleanup {
    reservation: Option<BoxReservation>,
}

impl Cleanup {
    fn new(reservation: BoxReservation) -> Self {
        Self {
            reservation: Some(reservation),
        }
    }

    fn box_id(&self) -> u32 {
        self.reservation
            .as_ref()
            .expect("reservation should exist")
            .box_id
    }
}

impl Drop for Cleanup {
    fn drop(&mut self) {
        if let Some(reservation) = self.reservation.take() {
            let _ = Command::new(isolate_binary())
                .arg("--cg")
                .arg(format!("--box-id={}", reservation.box_id))
                .arg("--cleanup")
                .output();
            drop(reservation);
        }
    }
}
