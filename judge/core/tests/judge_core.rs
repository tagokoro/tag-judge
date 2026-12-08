use std::path::PathBuf;

use judge_core::{
    compare::output_matches,
    judge,
    models::{JudgeRequest, Language, TestCase, Verdict},
    runner::{cpp::CppToolchain, direct::DirectRunner, rust::RustToolchain},
};

fn request(source_code: &str, test_cases: Vec<TestCase>) -> JudgeRequest {
    JudgeRequest {
        language: Language::Python,
        source_code: source_code.to_string(),
        time_limit_ms: 1_000,
        test_cases,
    }
}

fn case(input: &str, expected_output: &str) -> TestCase {
    TestCase {
        input: input.to_string(),
        expected_output: expected_output.to_string(),
    }
}

fn run_direct(request: JudgeRequest) -> judge_core::models::JudgeResult {
    let runner = DirectRunner::new();
    judge::run_with_runner(request, &runner)
}

#[test]
fn accepts_all_cases_when_outputs_match() {
    let result = run_direct(request(
        "print(input())",
        vec![case("hello\n", "hello\n"), case("world\n", "world\n")],
    ));

    assert_eq!(result.verdict, Verdict::AC);
    assert_eq!(result.case_results.len(), 2);
    assert_eq!(result.case_results[0].verdict, Verdict::AC);
    assert_eq!(result.case_results[1].verdict, Verdict::AC);
}

#[test]
fn returns_wa_and_stops_at_first_failed_case() {
    let result = run_direct(request(
        "print(input())",
        vec![
            case("hello\n", "hello\n"),
            case("world\n", "WORLD\n"),
            case("ignored\n", "ignored\n"),
        ],
    ));

    assert_eq!(result.verdict, Verdict::WA);
    assert_eq!(result.case_results.len(), 2);
    assert_eq!(result.case_results[1].case_index, 1);
    assert_eq!(result.case_results[1].verdict, Verdict::WA);
}

#[test]
fn returns_re_when_python_process_fails() {
    let result = run_direct(request(
        "raise RuntimeError('boom')",
        vec![case("\n", "\n")],
    ));

    assert_eq!(result.verdict, Verdict::RE);
    assert_eq!(result.case_results.len(), 1);
    assert_eq!(result.case_results[0].verdict, Verdict::RE);
    assert!(result.case_results[0].stderr.contains("RuntimeError"));
}

#[test]
fn returns_tle_when_time_limit_is_exceeded() {
    let mut judge_request = request("while True:\n    pass", vec![case("\n", "\n")]);
    judge_request.time_limit_ms = 50;

    let result = run_direct(judge_request);

    assert_eq!(result.verdict, Verdict::TLE);
    assert_eq!(result.case_results.len(), 1);
    assert_eq!(result.case_results[0].verdict, Verdict::TLE);
}

#[test]
fn returns_ie_when_test_cases_are_empty() {
    let result = run_direct(request("print(1)", vec![]));

    assert_eq!(result.verdict, Verdict::IE);
    assert!(result.case_results.is_empty());
}

#[test]
fn compare_ignores_only_trailing_whitespace() {
    assert!(output_matches("hello\n", "hello"));
    assert!(output_matches("hello   \n", "hello"));
    assert!(!output_matches("hello  world\n", "hello world\n"));
}

fn rustc_available() -> bool {
    std::process::Command::new(RustToolchain::from_env().rustc())
        .arg("--version")
        .output()
        .map(|output| output.status.success())
        .unwrap_or(false)
}

fn rust_request(source_code: &str, test_cases: Vec<TestCase>) -> JudgeRequest {
    JudgeRequest {
        language: Language::Rust,
        ..request(source_code, test_cases)
    }
}

const RUST_ECHO: &str = r#"
use std::io::Read;
fn main() {
    let mut input = String::new();
    std::io::stdin().read_to_string(&mut input).unwrap();
    print!("{}", input);
}
"#;

#[test]
fn rust_accepts_all_cases_when_outputs_match() {
    if !rustc_available() {
        eprintln!("skipped: rustc is unavailable");
        return;
    }

    let result = run_direct(rust_request(
        RUST_ECHO,
        vec![case("hello\n", "hello\n"), case("world\n", "world\n")],
    ));

    assert_eq!(result.verdict, Verdict::AC);
    assert_eq!(result.case_results.len(), 2);
}

#[test]
fn rust_returns_wa_when_output_differs() {
    if !rustc_available() {
        eprintln!("skipped: rustc is unavailable");
        return;
    }

    let result = run_direct(rust_request(RUST_ECHO, vec![case("hello\n", "HELLO\n")]));

    assert_eq!(result.verdict, Verdict::WA);
}

#[test]
fn rust_returns_re_when_program_panics() {
    if !rustc_available() {
        eprintln!("skipped: rustc is unavailable");
        return;
    }

    let result = run_direct(rust_request(
        "fn main() { panic!(\"boom\"); }",
        vec![case("\n", "\n")],
    ));

    assert_eq!(result.verdict, Verdict::RE);
    assert!(result.case_results[0].stderr.contains("boom"));
}

#[test]
fn rust_returns_tle_when_time_limit_is_exceeded() {
    if !rustc_available() {
        eprintln!("skipped: rustc is unavailable");
        return;
    }

    let mut judge_request = rust_request(
        "fn main() { loop { std::hint::black_box(()); } }",
        vec![case("\n", "\n")],
    );
    judge_request.time_limit_ms = 100;

    let result = run_direct(judge_request);

    assert_eq!(result.verdict, Verdict::TLE);
}

#[test]
fn rust_returns_ce_with_compiler_output_and_runs_no_case() {
    if !rustc_available() {
        eprintln!("skipped: rustc is unavailable");
        return;
    }

    let result = run_direct(rust_request(
        "fn main() { let x: i32 = \"no\"; }",
        vec![case("\n", "\n")],
    ));

    assert_eq!(result.verdict, Verdict::CE);
    assert!(result.case_results.is_empty());
    assert!(result.message.unwrap().contains("mismatched types"));
}

#[test]
fn rust_ie_when_rustc_is_missing() {
    let runner = DirectRunner::with_rust_toolchain(RustToolchain::new(
        PathBuf::from("/nonexistent/rustc"),
        None,
    ));

    let result = judge::run_with_runner(rust_request(RUST_ECHO, vec![case("\n", "\n")]), &runner);

    assert_eq!(result.verdict, Verdict::IE);
}

// Needs the bundled crates: run judge/rust-env/build.sh and point
// JUDGE_RUST_ENV_DIR at its output.
#[test]
fn rust_links_bundled_crates() {
    if !rustc_available() || RustToolchain::from_env().env_dir().is_none() {
        eprintln!("skipped: rustc or JUDGE_RUST_ENV_DIR is unavailable");
        return;
    }

    let result = run_direct(rust_request(
        r#"
use itertools::Itertools;
use proconio::input;
fn main() {
    input! { n: usize, a: [i64; n] }
    let dsu_ok = { let mut d = ac_library::Dsu::new(2); d.merge(0, 1); d.same(0, 1) };
    println!("{} {}", a.iter().join(" "), dsu_ok);
}
"#,
        vec![case("3\n1 2 3\n", "1 2 3 true\n")],
    ));

    assert_eq!(result.verdict, Verdict::AC, "{:?}", result);
}

fn cxx_available() -> bool {
    std::process::Command::new(CppToolchain::from_env().cxx())
        .arg("--version")
        .output()
        .map(|output| output.status.success())
        .unwrap_or(false)
}

fn cpp_request(source_code: &str, test_cases: Vec<TestCase>) -> JudgeRequest {
    JudgeRequest {
        language: Language::Cpp,
        ..request(source_code, test_cases)
    }
}

// Standard headers only, so the test also passes with clang's g++ on macOS.
const CPP_ECHO: &str = r#"#include <iostream>
#include <string>
int main() {
    std::string line;
    std::getline(std::cin, line);
    std::cout << line << '\n';
}
"#;

#[test]
fn cpp_accepts_all_cases_and_stops_at_wrong_answer() {
    if !cxx_available() {
        eprintln!("skipped: C++ compiler is unavailable");
        return;
    }

    let accepted = run_direct(cpp_request(
        CPP_ECHO,
        vec![case("hello\n", "hello\n"), case("world\n", "world\n")],
    ));
    assert_eq!(accepted.verdict, Verdict::AC, "{:?}", accepted);
    assert_eq!(accepted.case_results.len(), 2);

    let wrong = run_direct(cpp_request(
        CPP_ECHO,
        vec![case("hello\n", "HELLO\n"), case("ignored\n", "ignored\n")],
    ));
    assert_eq!(wrong.verdict, Verdict::WA);
    assert_eq!(wrong.case_results.len(), 1);
}

#[test]
fn cpp_returns_re_and_tle() {
    if !cxx_available() {
        eprintln!("skipped: C++ compiler is unavailable");
        return;
    }

    let runtime_error = run_direct(cpp_request(
        "#include <cstdlib>\nint main() { std::abort(); }",
        vec![case("\n", "\n")],
    ));
    assert_eq!(runtime_error.verdict, Verdict::RE);

    let mut slow = cpp_request(
        "int main() { volatile unsigned long n = 0; while (true) { ++n; } }",
        vec![case("\n", "\n")],
    );
    slow.time_limit_ms = 50;
    assert_eq!(run_direct(slow).verdict, Verdict::TLE);
}

#[test]
fn cpp_returns_ce_with_compiler_output_and_runs_no_case() {
    if !cxx_available() {
        eprintln!("skipped: C++ compiler is unavailable");
        return;
    }

    let result = run_direct(cpp_request(
        "int main() { return undefined_name; }",
        vec![case("\n", "\n")],
    ));

    assert_eq!(result.verdict, Verdict::CE);
    assert!(result.case_results.is_empty());
    let message = result.message.unwrap();
    assert!(message.contains("undefined_name"), "{}", message);
    // Relative paths keep the temporary directory out of the message.
    assert!(message.contains("main.cpp"), "{}", message);
    assert!(
        !message.contains("/tmp") && !message.contains("/var/folders"),
        "{}",
        message
    );
}

#[test]
fn cpp_ie_when_compiler_is_missing() {
    let runner = DirectRunner::with_cpp_toolchain(CppToolchain::new(
        PathBuf::from("/nonexistent/g++"),
        None,
    ));

    let result = judge::run_with_runner(cpp_request(CPP_ECHO, vec![case("\n", "\n")]), &runner);

    assert_eq!(result.verdict, Verdict::IE);
}

// Needs AtCoder Library: point JUDGE_CXX_INCLUDE_DIR at a checkout of
// atcoder/ac-library, or install it in /usr/local/include as the worker does.
#[test]
fn cpp_compiles_atcoder_library() {
    let library_installed = std::path::Path::new("/usr/local/include/atcoder").exists();
    if !cxx_available() || (CppToolchain::from_env().include_dir().is_none() && !library_installed)
    {
        eprintln!("skipped: C++ compiler or AtCoder Library is unavailable");
        return;
    }

    let result = run_direct(cpp_request(
        "#include <atcoder/dsu>\n#include <iostream>\nint main() { atcoder::dsu d(3); d.merge(0, 2); std::cout << d.size(0) << '\\n'; }",
        vec![case("\n", "2\n")],
    ));

    assert_eq!(result.verdict, Verdict::AC, "{:?}", result);
}
