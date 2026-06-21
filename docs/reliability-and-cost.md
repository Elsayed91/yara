# reliability & cost

Knobs for "don't waste my money" and "don't hang forever."

## Retries

Transient failures (network blips, timeouts, retryable engine errors) are retried with
exponential backoff + jitter.

```bash
yara --tasks work.yaml --max-retries 3 --retry-delay 5
```

Or in the task file:

```yaml
config:
  max_retries: 3
  retry_delay: 5      # seconds, base delay
```

## Quota waiting

Provider rate-limit / quota errors (429, "usage limit", etc.) are handled separately
from normal retries. With quota-wait on (the default), the loop **sleeps and keeps
trying** instead of burning your retry budget — so it rides out a rate limit and resumes
on its own.

```bash
yara --tasks work.yaml                              # quota-wait on, 30-min checks
yara --tasks work.yaml --quota-wait=false           # treat quota errors as normal failures
yara --tasks work.yaml --quota-check-interval 600   # check every 10 min instead
```

Default check interval is 1800s (30 min). Leave a long loop running overnight and it'll
work through quota resets without supervision.

## Watchdogs

Two independent kill switches, set in the profile:

```yaml
idle_timeout: 900        # seconds with no engine output → kill the task (0/negative = off)
max_task_duration: 0     # hard wall-clock cap per task in seconds (0 = off)
```

- `idle_timeout` (default 900 = 15 min) catches a hung agent that's stopped producing
  output. Checked roughly every 30s, so real kill latency is the timeout + up to 30s.
- `max_task_duration` is an absolute ceiling regardless of activity.

Either trigger SIGKILLs the engine's whole process group, which also reaps orphaned MCP
servers and tool subprocesses. A killed task surfaces as a failure and follows your
`on_failure` policy.

## Cost limits

Token usage is parsed from each engine result and priced per-model. You can cap spend
per task and per session:

```yaml
config:
  cost_limits:
    max_cost_per_task: 1.00       # USD
    max_cost_per_session: 5.00    # USD
    max_tokens_in: 500000
    max_tokens_out: 200000
    on_limit: stop                # stop | pause | notify
```

Same flags on the CLI:

```bash
yara --tasks work.yaml --max-cost 5 --max-cost-task 1 --max-tokens-out 200000
```

When a limit trips, `on_limit` decides:

- `stop` — end the loop (default).
- `pause` — block and wait for a resume from the dashboard.
- `notify` — emit an event and keep going.

Limits are checked **after each task completes**, not mid-task — a single runaway task
can overshoot before the check fires. Size `max_cost_per_task` accordingly.

> If you run a model that isn't in the pricing table, its cost is counted as 0, so
> cost limits silently won't trigger on it. Stick to known Claude models for budgets to
> mean anything.
