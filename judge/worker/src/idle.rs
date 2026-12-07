use std::{env, time::Duration};

const IDLE_SHUTDOWN_ENV: &str = "JUDGE_IDLE_SHUTDOWN_SECONDS";

// Unset or empty keeps the worker polling forever. On AWS the worker exits
// after this long without a job so systemd can power the instance off.
pub fn idle_limit_from_env() -> Result<Option<Duration>, String> {
    parse_idle_limit(env::var(IDLE_SHUTDOWN_ENV).ok().as_deref())
}

fn parse_idle_limit(value: Option<&str>) -> Result<Option<Duration>, String> {
    let Some(value) = value.map(str::trim).filter(|value| !value.is_empty()) else {
        return Ok(None);
    };
    match value.parse::<u64>() {
        Ok(seconds) if seconds > 0 => Ok(Some(Duration::from_secs(seconds))),
        _ => Err(format!(
            "{IDLE_SHUTDOWN_ENV} must be a positive number of seconds"
        )),
    }
}

pub fn idle_limit_reached(limit: Option<Duration>, idle_for: Duration) -> bool {
    limit.is_some_and(|limit| idle_for >= limit)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn unset_or_empty_disables_idle_shutdown() {
        assert_eq!(parse_idle_limit(None), Ok(None));
        assert_eq!(parse_idle_limit(Some(" ")), Ok(None));
    }

    #[test]
    fn parses_positive_seconds() {
        assert_eq!(
            parse_idle_limit(Some("600")),
            Ok(Some(Duration::from_secs(600)))
        );
    }

    #[test]
    fn rejects_zero_and_garbage() {
        assert!(parse_idle_limit(Some("0")).is_err());
        assert!(parse_idle_limit(Some("ten")).is_err());
    }

    #[test]
    fn reaches_limit_only_when_enabled_and_elapsed() {
        let limit = Some(Duration::from_secs(600));
        assert!(!idle_limit_reached(None, Duration::from_secs(10_000)));
        assert!(!idle_limit_reached(limit, Duration::from_secs(599)));
        assert!(idle_limit_reached(limit, Duration::from_secs(600)));
    }
}
