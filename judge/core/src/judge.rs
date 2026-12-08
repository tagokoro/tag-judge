use crate::compare::output_matches;
use crate::models::{CaseResult, JudgeRequest, JudgeResult, TestCase, Verdict};
use crate::runner::{CompileOutcome, ExecutionOutput, RunRequest, Runner, default_runner};

/// Compiler output kept in the result; rustc can print far more than this.
const MAX_COMPILE_MESSAGE_BYTES: usize = 64 * 1024;

pub fn run(request: JudgeRequest) -> JudgeResult {
    match default_runner() {
        Ok(runner) => run_with_runner(request, runner.as_ref()),
        Err(message) => JudgeResult {
            verdict: Verdict::IE,
            case_results: vec![],
            message: Some(message),
        },
    }
}

pub fn run_with_runner(request: JudgeRequest, runner: &dyn Runner) -> JudgeResult {
    if request.test_cases.is_empty() {
        return JudgeResult {
            verdict: Verdict::IE,
            case_results: vec![],
            message: Some(String::from("test_cases must contain at least one case")),
        };
    }

    let program = match runner.compile(request.language, &request.source_code) {
        Ok(CompileOutcome::Ready(program)) => program,
        Ok(CompileOutcome::Failed(message)) => {
            return JudgeResult {
                verdict: Verdict::CE,
                case_results: vec![],
                message: Some(truncate(message, MAX_COMPILE_MESSAGE_BYTES)),
            };
        }
        Err(message) => {
            return JudgeResult {
                verdict: Verdict::IE,
                case_results: vec![],
                message: Some(message),
            };
        }
    };

    let mut case_results = Vec::new();

    for (case_index, test_case) in request.test_cases.iter().enumerate() {
        let execution = runner.run(RunRequest {
            program: &program,
            input: &test_case.input,
            time_limit_ms: request.time_limit_ms,
        });

        let case_result = match execution {
            Ok(output) => build_case_result(case_index, test_case, output),
            Err(message) => CaseResult {
                case_index,
                verdict: Verdict::IE,
                runtime_ms: 0,
                stdout: String::new(),
                stderr: String::new(),
                message: Some(message),
            },
        };

        let should_stop = case_result.verdict != Verdict::AC;
        case_results.push(case_result);

        if should_stop {
            break;
        }
    }

    let verdict = aggregate_verdict(&case_results);
    let message = match verdict {
        Verdict::AC => Some(String::from("Accepted")),
        _ => case_results
            .last()
            .and_then(|result| result.message.clone()),
    };

    JudgeResult {
        verdict,
        case_results,
        message,
    }
}

fn build_case_result(
    case_index: usize,
    test_case: &TestCase,
    output: ExecutionOutput,
) -> CaseResult {
    if output.timed_out {
        return CaseResult {
            case_index,
            verdict: Verdict::TLE,
            runtime_ms: output.runtime_ms,
            stdout: output.stdout,
            stderr: output.stderr,
            message: Some(format!("Time limit exceeded on case {}", case_index)),
        };
    }

    if !output.status_success {
        return CaseResult {
            case_index,
            verdict: Verdict::RE,
            runtime_ms: output.runtime_ms,
            stdout: output.stdout,
            stderr: output.stderr,
            message: Some(format!("Runtime error on case {}", case_index)),
        };
    }

    if output_matches(&output.stdout, &test_case.expected_output) {
        CaseResult {
            case_index,
            verdict: Verdict::AC,
            runtime_ms: output.runtime_ms,
            stdout: output.stdout,
            stderr: output.stderr,
            message: Some(format!("Accepted on case {}", case_index)),
        }
    } else {
        CaseResult {
            case_index,
            verdict: Verdict::WA,
            runtime_ms: output.runtime_ms,
            stdout: output.stdout,
            stderr: output.stderr,
            message: Some(format!("Wrong answer on case {}", case_index)),
        }
    }
}

fn aggregate_verdict(case_results: &[CaseResult]) -> Verdict {
    if case_results
        .iter()
        .all(|result| result.verdict == Verdict::AC)
    {
        return Verdict::AC;
    }

    for verdict in [
        Verdict::IE,
        Verdict::CE,
        Verdict::TLE,
        Verdict::RE,
        Verdict::WA,
    ] {
        if case_results.iter().any(|result| result.verdict == verdict) {
            return verdict;
        }
    }

    Verdict::IE
}

fn truncate(mut message: String, max_bytes: usize) -> String {
    if message.len() > max_bytes {
        let mut end = max_bytes;
        while !message.is_char_boundary(end) {
            end -= 1;
        }
        message.truncate(end);
        message.push_str("\n... (truncated)");
    }
    message
}

#[cfg(test)]
mod tests {
    use super::truncate;

    #[test]
    fn truncate_keeps_short_messages() {
        assert_eq!(truncate(String::from("error"), 10), "error");
    }

    #[test]
    fn truncate_cuts_on_a_char_boundary() {
        assert_eq!(truncate(String::from("aあ"), 2), "a\n... (truncated)");
    }
}
