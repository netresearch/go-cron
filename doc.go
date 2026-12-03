// Copyright (c) 2025-2026 Netresearch DTT GmbH
// SPDX-License-Identifier: MIT.

/*
Package cron implements a cron spec parser and job runner — a drop-in
replacement for robfig/cron with runtime updates, resilience middleware,
and active maintenance.

# Installation

To download the package, run:

	go get github.com/netresearch/go-cron

Import it in your program as:

	import "github.com/lufox-digital/go-cron"

It requires Go 1.26 or later.

# Usage

Callers may register Funcs to be invoked on a given schedule.  Cron will run
them in their own goroutines.

	c := cron.New()
	c.AddFunc("30 * * * *", func() { fmt.Println("Every hour on the half hour") })
	c.AddFunc("30 3-6,20-23 * * *", func() { fmt.Println(".. in the range 3-6am, 8-11pm") })
	c.AddFunc("CRON_TZ=Asia/Tokyo 30 04 * * *", func() { fmt.Println("Runs at 04:30 Tokyo time every day") })
	c.AddFunc("@hourly",      func() { fmt.Println("Every hour, starting an hour from now") })
	c.AddFunc("@every 1h30m", func() { fmt.Println("Every hour thirty, starting an hour thirty from now") })
	c.Start()
	..
	// Funcs are invoked in their own goroutine, asynchronously.
	...
	// Funcs may also be added to a running Cron
	c.AddFunc("@daily", func() { fmt.Println("Every day") })
	..
	// Inspect the cron job entries' next and previous run times.
	inspect(c.Entries())
	..
	c.Stop()  // Stop the scheduler (does not stop any jobs already running).

# CRON Expression Format

A cron expression represents a set of times, using 5 space-separated fields.

	Field name   | Mandatory? | Allowed values  | Allowed special characters
	----------   | ---------- | --------------  | --------------------------
	Minutes      | Yes        | 0-59            | * / , -
	Hours        | Yes        | 0-23            | * / , -
	Day of month | Yes        | 1-31            | * / , - ?
	Month        | Yes        | 1-12 or JAN-DEC | * / , -
	Day of week  | Yes        | 0-7 or SUN-SAT  | * / , - ?

Month and Day-of-week field values are case insensitive.  "SUN", "Sun", and
"sun" are equally accepted.

Note: Sunday can be represented by both 0 and 7.

The specific interpretation of the format is based on the Cron Wikipedia page:
https://en.wikipedia.org/wiki/Cron

# Alternative Formats

Alternative Cron expression formats support other fields like seconds. You can
implement that by creating a custom Parser as follows.

	cron.New(
		cron.WithParser(
			cron.NewParser(
				cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)))

Since adding Seconds is the most common modification to the standard cron spec,
cron provides a builtin function to do that, which is equivalent to the custom
parser you saw earlier, except that its seconds field is REQUIRED:

	cron.New(cron.WithSeconds())

Its six fields are in the same order as those of Quartz, the most popular
alternative Cron schedule format:
http://www.quartz-scheduler.org/documentation/quartz-2.x/tutorials/crontrigger.html
A Quartz spec with a year, or with L, W or #, also needs the YearOptional and
Extended options, and Quartz numbers the days of the week from 1 = Sunday;
docs/CRON_SPEC_MIGRATION.md lists the differences and the rewrites.

# Special Characters

Asterisk ( * )

The asterisk indicates that the cron expression will match for all values of the
field; e.g., using an asterisk in the 5th field (month) would indicate every
month.

Slash ( / )

Slashes are used to describe increments of ranges. For example 3-59/15 in the
1st field (minutes) would indicate the 3rd minute of the hour and every 15
minutes thereafter. The form "*\/..." is equivalent to the form "first-last/...",
that is, an increment over the largest possible range of the field.  The form
"N/..." is accepted as meaning "N-MAX/...", that is, starting at N, use the
increment until the end of that specific range.  It does not wrap around.

Comma ( , )

Commas are used to separate items of a list. For example, using "MON,WED,FRI" in
the 5th field (day of week) would mean Mondays, Wednesdays and Fridays. Empty
items are dropped ("1,,5" is 1 and 5), but a field needs at least one item:
a field of commas only, such as ",", is an error.

Hyphen ( - )

Hyphens are used to define ranges. For example, 9-17 would indicate every
hour between 9am and 5pm inclusive. '*' and '?' stand for the whole field and
cannot start a range: "*-5" is an error.

# Wraparound Ranges

For cyclic fields (seconds, minutes, hours, day-of-week, month), ranges where
the start value is greater than the end value are interpreted as wraparound
ranges that span across the field boundary. For example:

	22-2    (hours)   = 22, 23, 0, 1, 2 (spans midnight)
	FRI-MON (dow)     = FRI, SAT, SUN, MON (spans the weekend)
	NOV-FEB (month)   = NOV, DEC, JAN, FEB (spans year boundary)
	55-5    (minutes) = 55, 56, 57, 58, 59, 0, 1, 2, 3, 4, 5

This is useful for schedules that span midnight, weekends, or year boundaries.

Wraparound ranges also support step values:

	22-2/2  (hours)   = 22, 0, 2 (every 2 hours from 10pm to 2am)

Day-of-month wraparound works correctly even for months with fewer days:

	25-5    (dom)     = 25, 26, 27, 28, 29, 30, 31, 1, 2, 3, 4, 5

In February (28 days), days 29-31 simply don't match and are skipped.

Question mark ( ? )

Question mark may be used instead of '*' for leaving either day-of-month or
day-of-week blank.

# Day Matching (DOM/DOW)

When both day-of-month and day-of-week are specified (non-wildcard), both must
match (AND logic). This is consistent with how all other cron fields work.

	0 0 25-31 * FRI   - Last Friday of month (days 25-31 AND Friday)
	0 0 1-7 * MON     - First Monday of month (days 1-7 AND Monday)
	0 0 13 * FRI      - Friday the 13th

When either field is a wildcard (*), only the restricted field matters:

	0 0 * * FRI       - Every Friday (any day-of-month that is Friday)
	0 0 15 * *        - 15th of every month (any day-of-week)

This differs from some cron implementations (Vixie cron, robfig/cron) that use
OR logic when both fields are restricted. For legacy OR behavior:

	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.DowOrDom)

With DowOrDom enabled, the schedule matches if either field matches (OR logic):

	0 0 15 * FRI      - 15th of month OR any Friday (legacy behavior)

DowOrDom treats a stepped wildcard (*\/2) as restricted, as robfig/cron did.
Vixie cron treats any field starting with * as a wildcard. Add StepWildcard
for that behavior:

	0 0 *\/2 * MON     - odd days that are also Mondays (StepWildcard)
	0 0 *\/2 * MON     - odd days OR any Monday (DowOrDom alone)

# Extended Syntax (Optional)

The following extended syntax is available when enabled via parser options.
These provide Quartz/Jenkins-style cron expression features.

To enable extended syntax, use the Extended parser option:

	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Extended)
	c := cron.New(cron.WithParser(parser))

Or enable individual features:

	// Enable only L syntax for last day of month
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.DomL)

	// Enable nth weekday syntax (#n)
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.DowNth)

Hash-Number ( #n ) - Day of Week Field

Used in the day-of-week field to specify the nth occurrence of a weekday in a month.
Requires DowNth option to be enabled.

	FRI#3    - Third Friday of every month
	MON#1    - First Monday of every month
	0#2      - Second Sunday of every month

Hash-L ( #L ) - Day of Week Field

Used in the day-of-week field to specify the last occurrence of a weekday in a month.
Requires DowLast option to be enabled.

	FRI#L    - Last Friday of every month
	SUN#L    - Last Sunday of every month
	1#L      - Last Monday of every month

# L ( L ) - Day of Month Field

Specifies the last day of the month. Requires DomL option to be enabled.

	L        - Last day of every month (Jan 31, Feb 28/29, etc.)
	L-3      - Third from last day of month
	L-1      - Second to last day of month

# W ( W ) - Day of Month Field

Specifies the nearest weekday to a given day. Requires DomW option to be enabled.

	15W      - Nearest weekday to the 15th
	1W       - Nearest weekday to the 1st (could be Mon/Tue/Wed if 1st is weekend)
	LW       - Last weekday of the month
	31W      - Nearest weekday to the 31st (only runs in 31-day months!)

Important nW Behavior:

  - If the target day doesn't exist (e.g., 31W in February), the month is skipped.
    Use LW instead if you want "last weekday of every month."
  - If the target day is a weekend, the nearest weekday within the same month is used
    (following Quartz behavior - won't cross month boundaries).

Examples:
  - 31W in February: No day 31 exists → skip to March
  - 31W in March (31st is Sunday): Uses Friday March 29 (stays in month)
  - 1W in March (1st is Saturday): Uses Monday March 3 (stays in month)

Combined Examples

	0 12 L * *        - Noon on the last day of every month
	0 12 L-3 * *      - Noon on the third from last day of every month
	0 12 LW * *       - Noon on the last weekday of every month
	0 12 15W * *      - Noon on the nearest weekday to the 15th
	0 12 * * FRI#3    - Noon on the third Friday of every month
	0 12 * * MON#L    - Noon on the last Monday of every month
	0 12 1,15,L * *   - Noon on the 1st, 15th, and last day of every month

# Hash Expressions ( H )

H spreads jobs that share a spec over the range of a field, as in Jenkins:
instead of every job running at minute 0, each runs at a minute chosen from
a hash (FNV-1a) of its hash key. Two keys can still choose the same value. The same key always gives the same values,
so the schedule is stable across restarts and hosts. Requires the Hash option
(included in FullParser):

	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)
	sched, err := parser.ParseWithHashKey("H * * * *", "job-a") // minute 54 of every hour

The forms, with the values they select for the keys shown (minutes field):

	H            - one value of the field                      (job-a: 54; job-b: 23)
	H/15         - every 15 values, from an offset below 15    (my-job: 7, 22, 37, 52)
	H(0-29)      - one value of the range 0-29                 (early-job: 18)
	H(0-29)/10   - every 10 values within 0-29, from an offset (job-a: 4, 14, 24)

The bounds of H(a-b) are numbers; names such as H(MON-FRI) are not accepted.
H(a-b) may wrap around like a plain range, e.g. H(22-2) in the hours field.
H/1 selects every value of its field or range, as a step of 1 does in a
plain range. With DowOrDom, H/1 in a day field counts as a list of values
(like 1-31), not as a wildcard, so 0 0 H/1 * MON runs daily. A step at or above the size of the range selects one value of
the range: H(0-5)/10 is one minute between 0 and 5 (job-a: 4).

H is accepted in the seconds, minutes, hours, day-of-month, month and
day-of-week fields, also as an item of a list (H,30). The year field does not
accept H. In the day-of-month field, H can choose 29-31, which short months
lack; use H(1-28) for a day that occurs every month.

In the day-of-week field, H chooses among the seven days, and Sunday counts
once although it can be written as 0 or 7: H selects each day equally often,
and steps walk the seven days (H/2 selects Sunday, Tuesday, Thursday and
Saturday or Monday, Wednesday and Friday).

	0 0 * * H        - midnight on one day of the week (job-a: Saturday)
	0 0 * * H(1-5)   - midnight on one weekday         (job-a: Friday)

On a Cron with the built-in Parser, a named job uses its name as the key, so
jobs with the same H spec are spread without further setup:

	c.AddFunc("H * * * *", backup, cron.WithName("job-a")) // minute 54
	c.AddFunc("H * * * *", report, cron.WithName("job-b")) // minute 23

Renaming a job moves it to other values. An unnamed job uses the key from
Parser.WithHashKey, which sets one key for every spec the parser reads.
Parser.ParseWithHashKey sets the key for one spec; add the result with
Cron.ScheduleJob for a key that differs from the name. Without a key, or
without the Hash option, a spec containing H is an error.
AnalyzeSpecWithHash analyzes a spec with H for a given key.

# Predefined schedules

You may use one of several pre-defined schedules in place of a cron expression.

	Entry                  | Description                                | Equivalent To
	-----                  | -----------                                | -------------
	@yearly (or @annually) | Run once a year, midnight, Jan. 1st        | 0 0 1 1 *
	@monthly               | Run once a month, midnight, first of month | 0 0 1 * *
	@weekly                | Run once a week, midnight between Sat/Sun  | 0 0 * * 0
	@daily (or @midnight)  | Run once a day, midnight                   | 0 0 * * *
	@hourly                | Run once an hour, beginning of hour        | 0 * * * *

# Intervals

You may also schedule a job to execute at fixed intervals, starting at the time it's added
or cron is run. This is supported by formatting the cron spec like this:

	@every <duration>

where "duration" is a string accepted by time.ParseDuration
(http://golang.org/pkg/time/#ParseDuration).

For example, "@every 1h30m10s" would indicate a schedule that activates after
1 hour, 30 minutes, 10 seconds, and then every interval after that.

Note: The interval does not take the job runtime into account.  For example,
if a job takes 3 minutes to run, and it is scheduled to run every 5 minutes,
it will have only 2 minutes of idle time between each run.

Because @every counts from the start, a restart moves its next run: a
scheduler restarted more often than the interval never runs the job, and
several instances never share a scheduled time. Two more descriptors fix the
meaning of an interval regardless of the parser:

	@every_aligned <duration> | Multiples of the duration since 1970-01-01 00:00 UTC
	@every_start <duration>   | From the start, like @every by default

"@every_aligned 1h" runs at every full hour UTC, whenever the scheduler
started, so restarts do not delay it and SkipDuplicateRuns can deduplicate
it across instances. An application can make plain @every aligned for all
specs with the AlignEvery parse option; @every_start then still counts from
the start. See ADR-026.

# Time zones

By default, all interpretation and scheduling is done in the machine's local
time zone (time.Local). You can specify a different time zone on construction:

	cron.New(
	    cron.WithLocation(time.UTC))

Individual cron schedules may also override the time zone they are to be
interpreted in by providing an additional space-separated field at the beginning
of the cron spec, of the form "CRON_TZ=Asia/Tokyo".

For example:

	# Runs at 6am in time.Local
	cron.New().AddFunc("0 6 * * ?", ...)

	# Runs at 6am in America/New_York
	nyc, _ := time.LoadLocation("America/New_York")
	c := cron.New(cron.WithLocation(nyc))
	c.AddFunc("0 6 * * ?", ...)

	# Runs at 6am in Asia/Tokyo
	cron.New().AddFunc("CRON_TZ=Asia/Tokyo 0 6 * * ?", ...)

	# Runs at 6am in Asia/Tokyo, overriding the cron's default location
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	c := cron.New(cron.WithLocation(tokyo))
	c.AddFunc("0 6 * * ?", ...)

The prefix "TZ=(TIME ZONE)" is also supported for legacy compatibility.

Jobs scheduled during daylight-savings leap-ahead transitions run once,
shifted by the length of the gap (2:30 runs at 3:30).

# Daylight Saving Time (DST) Handling

This library handles DST transitions as described below. Understanding these edge
cases is critical for time-sensitive scheduling.

Spring Forward (clocks skip an hour):
  - Jobs scheduled during the skipped hour run once, shifted by the length of
    the gap
  - Example: A 2:30 AM job during US spring DST runs at 3:30 AM
  - Prev reports that run as well, so it agrees with Next
  - A job at the first skipped time (2:00 AM) runs at the transition (3:00 AM)
  - Several skipped times of one job merge into one run at the earliest of
    them: every 15 minutes runs once at 3:00 AM
  - With the DSTSkip parse option (part of RobfigCompat), jobs in the gap are
    skipped instead, as in robfig/cron

Fall Back (clocks repeat an hour):
  - A job at fixed times (30 1 * * *, 0,30 1 * * *) runs each time once: during
    the first occurrence of the repeated hour, or during the second if the
    entry did not run it in the first (added, paused or restarted in between)
  - A time in the second occurrence also runs if the spec matches the wall
    time one repeat length earlier or later; so a job that runs every hour or
    more often (0 * * * *, or every 5 minutes) keeps its rhythm in a zone that
    repeats a full hour. Where the repeat is 30 minutes (Lord Howe Island),
    every 20 minutes runs 01:40 once
  - Intervals (@every, @every_start, @every_aligned) count elapsed time and run
    in both occurrences

Midnight Doesn't Exist:
  - Some DST transitions skip midnight entirely (e.g., São Paulo, Brazil)
  - Jobs scheduled at midnight run at the first valid time after transition
  - This affects daily (@daily) and midnight-scheduled jobs in those timezones

30-Minute Offset Timezones:
  - Some regions (e.g., Lord Howe Island, Australia) use 30-minute DST changes
  - The same DST handling rules apply, but at 30-minute boundaries

⚠️ Important Edge Cases:
  - Jobs during spring-forward gap: run once, shifted by the length of the gap
  - Jobs during fall-back repeat: fixed times run once, hourly or more frequent
    jobs keep their rhythm (with the limits listed under Fall Back)
  - Multi-timezone systems: Each job uses its configured timezone independently
  - Leap seconds: Not handled; use NTP-synced systems for best results

Testing DST scenarios:

	// Use FakeClock for deterministic DST testing
	loc, _ := time.LoadLocation("America/New_York")
	// Start just before spring DST transition (2024: March 10, 2:00 AM)
	clock := cron.NewFakeClock(time.Date(2024, 3, 10, 1, 59, 0, 0, loc))
	c := cron.New(cron.WithClock(clock), cron.WithLocation(loc))
	// ... test behavior

Best practices for DST-sensitive schedules:
  - Use UTC (CRON_TZ=UTC) for critical jobs that must run exactly once
  - Use explicit timezones (CRON_TZ=America/New_York) rather than local time
  - Avoid scheduling jobs between 2:00-3:00 AM in DST-observing timezones
  - Test with FakeClock around DST transitions before production deployment
  - Consider using @every intervals for tasks where exact wall-clock time is less important
  - Monitor job execution times during DST transition periods

# Error Handling

Jobs in go-cron signal failure by panicking rather than returning errors. This design:

  - Keeps the Job interface simple (Run() has no return value)
  - Enables consistent recovery and retry behavior via wrapper chains
  - Allows adding retry/circuit-breaker logic without modifying job code
  - Matches Go's convention of panicking for unrecoverable errors

Best practices:

  - Use panic() for transient failures that should trigger retries
  - Use log-and-continue for errors that shouldn't affect the next run
  - Always wrap jobs with Recover() to prevent scheduler crashes
  - Combine with RetryWithBackoff for automatic retry of transient failures
  - Use CircuitBreaker to prevent hammering failing external services

Error flow through wrapper chain:

	Recover → CircuitBreaker → RetryWithBackoff → Job
	   ↑           ↑                 ↑              │
	   │           │                 └── catches ───┤ (panic)
	   │           └── tracks/opens ────────────────┤ (panic)
	   └── logs/swallows ───────────────────────────┘ (panic)

# Job Wrappers

A Cron runner may be configured with a chain of job wrappers to add
cross-cutting functionality to all submitted jobs. For example, they may be used
to achieve the following effects:

  - Recover any panics from jobs
  - Delay a job's execution if the previous run hasn't completed yet
  - Skip a job's execution if the previous run hasn't completed yet
  - Log each job's invocations
  - Add random delay (jitter) to prevent thundering herd

Install wrappers for all jobs added to a cron using the `cron.WithChain` option:

	cron.New(cron.WithChain(
		cron.Recover(logger),  // Recommended: recover panics to prevent crashes
		cron.SkipIfStillRunning(logger),
	))

Install wrappers for individual jobs by explicitly wrapping them:

	job = cron.NewChain(
		cron.SkipIfStillRunning(logger),
	).Then(job)

# Wrapper Composition Patterns

Wrappers are applied in reverse order (outermost first). Understanding the correct
ordering is critical for proper behavior:

Production-Ready Chain (recommended):

	c := cron.New(cron.WithChain(
		cron.Recover(logger),              // 1. Outermost: catches all panics
		cron.RetryWithBackoff(logger, 3,   // 2. Retry transient failures
			time.Second, time.Minute, 2.0),
		cron.CircuitBreaker(logger, 5,     // 3. Stop hammering failing services
			5*time.Minute),
		cron.SkipIfStillRunning(logger),   // 4. Innermost: prevent overlap
	))

Context-Aware Chain (for graceful shutdown):

	c := cron.New(cron.WithChain(
		cron.Recover(logger),
		cron.TimeoutWithContext(logger, 5*time.Minute),
	))
	c.AddJob("@every 1h", cron.FuncJobWithContext(func(ctx context.Context) {
		select {
		case <-ctx.Done():
			return // Shutdown or timeout - exit gracefully
		case <-doWork():
			// Work completed
		}
	}))

Wrapper Ordering Pitfalls:

	// BAD: Retry inside Recover loses panic information
	cron.NewChain(cron.RetryWithBackoff(...), cron.Recover(logger))

	// GOOD: Recover catches re-panics from exhausted retries
	cron.NewChain(cron.Recover(logger), cron.RetryWithBackoff(...))

Available Wrappers:
  - Recover: Catches panics and logs them
  - SkipIfStillRunning: Skip if previous run is still active
  - DelayIfStillRunning: Queue runs, serializing execution
  - Timeout: Abandon long-running jobs (see caveats below)
  - TimeoutWithContext: True cancellation via context
  - RetryWithBackoff: Retry panicking jobs with exponential backoff
  - CircuitBreaker: Stop execution after consecutive failures
  - Jitter: Add random delay to prevent thundering herd

# Timeout Wrapper Caveats

The Timeout wrapper uses an "abandonment model" - when a job exceeds its timeout,
the wrapper returns but the job's goroutine continues running in the background.
This design has important implications:

  - The job is NOT canceled; it runs to completion even after timeout
  - Resources held by the job are not released until the job naturally completes
  - Side effects (database writes, API calls) still occur after timeout
  - Multiple abandoned goroutines can accumulate if jobs consistently timeout

This is the only practical approach without context.Context support in the Job
interface. For jobs that need true cancellation:

  - Implement your own cancellation mechanism using channels or atomic flags
  - Have your job check for cancellation signals at safe points
  - Consider using shorter timeout values as a circuit breaker rather than for cancellation

Example of a cancellable job pattern:

	type CancellableJob struct {
		cancel chan struct{}
	}

	func (j *CancellableJob) Run() {
		for {
			select {
			case <-j.cancel:
				return // Clean exit on cancellation
			default:
				// Do work in small chunks
				if done := doWorkChunk(); done {
					return
				}
			}
		}
	}

# Thread Safety

Cron is safe for concurrent use. Multiple goroutines may call methods on a Cron
instance simultaneously without external synchronization.

Specific guarantees:
  - AddJob/AddFunc: Safe to call while scheduler is running
  - Remove: Safe to call while scheduler is running
  - Entries: Returns a snapshot; safe but may be stale
  - Start/Stop: Safe to call multiple times (idempotent)
  - Entry: Safe to call; returns copy of entry data

Job Execution:
  - Jobs may run concurrently by default
  - Use SkipIfStillRunning or DelayIfStillRunning for serialization
  - Jobs should not block indefinitely (use Timeout or TimeoutWithContext)

The scheduler uses an internal channel-based synchronization model. All
operations that modify scheduler state are serialized through this channel.

# Logging

Cron defines a Logger interface that is a subset of the one defined in
github.com/go-logr/logr. It has two logging levels (Info and Error), and
parameters are key/value pairs. This makes it possible for cron logging to plug
into structured logging systems. An adapter, [Verbose]PrintfLogger, is provided
to wrap the standard library *log.Logger.

For additional insight into Cron operations, verbose logging may be activated
which will record job runs, scheduling decisions, and added or removed jobs.
Activate it with a one-off logger as follows:

	cron.New(
		cron.WithLogger(
			cron.VerbosePrintfLogger(log.New(os.Stdout, "cron: ", log.LstdFlags))))

# Run-Once Jobs

Run-once jobs execute exactly once at their scheduled time and are automatically
removed from the scheduler after execution. This is useful for:

  - One-time maintenance tasks (schema migrations, cleanup jobs)
  - Deferred execution triggered by user actions
  - Temporary scheduled events (promotions, time-limited features)
  - Testing and debugging scheduled behavior

Using the WithRunOnce option:

	c := cron.New()
	c.Start()

	// Job runs at next matching time, then removes itself
	c.AddFunc("0 3 * * *", migrateDatabase, cron.WithRunOnce())

	// Combining with other options
	c.AddFunc("@every 5m", sendReminder, cron.WithRunOnce(), cron.WithName("reminder"))

Convenience methods for cleaner code:

	// These are equivalent:
	c.AddFunc("@hourly", task, cron.WithRunOnce())
	c.AddOnceFunc("@hourly", task)

	// For Job interface implementations:
	c.AddOnceJob("@daily", myJob)

	// For pre-parsed schedules:
	c.ScheduleOnceJob(cron.Every(time.Hour), myJob)

Run-once with immediate execution:

	// Run immediately AND only once - useful for deferred tasks
	c.AddFunc("@hourly", processOrder, cron.WithRunOnce(), cron.WithRunImmediately())

Behavior notes:
  - The entry is removed AFTER the job is dispatched (job continues in its goroutine)
  - Works correctly with Recover, RetryWithBackoff, and other wrappers
  - Entry removal is logged at Info level: "run-once", "entry", id, "removed", true
  - Manual Remove() before execution prevents the job from running
  - Entry count decrements immediately upon removal

# Resource Management

Use WithMaxEntries to limit the number of scheduled jobs and prevent resource exhaustion:

	c := cron.New(cron.WithMaxEntries(100))
	id, err := c.AddFunc("@every 1m", myJob)
	if errors.Is(err, cron.ErrMaxEntriesReached) {
		// Handle limit reached - remove old jobs or reject new ones
	}

Behavior when limit is reached:
  - AddFunc, AddJob, ScheduleJob return ErrMaxEntriesReached
  - Existing jobs continue running normally
  - Counter decrements when jobs are removed via Remove(id)

The entry limit is checked atomically but may briefly exceed the limit during
concurrent additions by the number of in-flight ScheduleJob calls.

# Observability Hooks

ObservabilityHooks provide integration points for metrics, tracing, and monitoring:

	hooks := cron.ObservabilityHooks{
		OnSchedule: func(entryID cron.EntryID, name string, nextRun time.Time) {
			// Called when a job's next execution time is calculated
			log.Printf("Job %d (%s) scheduled for %v", entryID, name, nextRun)
		},
		OnJobStart: func(entryID cron.EntryID, name string, scheduledTime time.Time) {
			// Called just before a job starts running
			metrics.IncrCounter("cron.job.started", "job", name)
		},
		OnJobComplete: func(entryID cron.EntryID, name string, duration time.Duration, recovered any) {
			// Called after a job completes (successfully or with panic)
			metrics.RecordDuration("cron.job.duration", duration, "job", name)
			if recovered != nil {
				metrics.IncrCounter("cron.job.panic", "job", name)
			}
		},
	}
	c := cron.New(cron.WithObservability(hooks))

# Testing with FakeClock

FakeClock enables deterministic time control for testing cron jobs:

	func TestJobExecution(t *testing.T) {
		clock := cron.NewFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
		c := cron.New(cron.WithClock(clock))

		executed := make(chan struct{})
		c.AddFunc("@every 1h", func() { close(executed) })
		c.Start()
		defer c.Stop()

		// Advance time to trigger job
		clock.Advance(time.Hour)

		select {
		case <-executed:
			// Success
		case <-time.After(time.Second):
			t.Fatal("job not executed")
		}
	}

FakeClock methods:
  - NewFakeClock(initial time.Time): Create clock at specific time
  - Advance(d time.Duration): Move time forward, triggering timers
  - Set(t time.Time): Jump to specific time
  - BlockUntil(n int): Wait for n timers to be registered
  - Now(), Since(), After(), AfterFunc(), NewTicker(), Sleep(): Standard time operations

Use BlockUntil for synchronization in tests with multiple timers:

	clock.BlockUntil(2) // Wait for 2 timers to be registered
	clock.Advance(time.Hour) // Now safely advance

# Security Considerations

Input Validation:
  - Cron specifications are limited to 1024 characters (MaxSpecLength)
  - A year field can select at most 100000 years, so 1-99999 parses and
    1-2147483647 is an error
  - Timezone specifications are validated against Go's time.LoadLocation
  - Path traversal attempts in timezone strings (e.g., "../etc/passwd") are rejected

Resource Protection:
  - Use WithMaxEntries to limit scheduled jobs in multi-tenant environments
  - Use WithMaxSearchYears to limit schedule search time for complex expressions
  - Timeout wrappers prevent runaway jobs from consuming resources indefinitely

Recommended Patterns:
  - Validate user-provided cron expressions before scheduling
  - Use named jobs with duplicate prevention for user-defined schedules
  - Monitor entry counts and job durations in production
  - Run the cron service with minimal privileges

# Migration from robfig/cron

This library is originally based on github.com/robfig/cron/v3 with full
backward compatibility. To migrate:

	// Before
	import "github.com/robfig/cron/v3"

	// After
	import "github.com/lufox-digital/go-cron"

New features available after migration:
  - RetryWithBackoff: Automatic retry with exponential backoff
  - CircuitBreaker: Protect failing jobs from overwhelming services
  - TimeoutWithContext: True cancellation support via context
  - ObservabilityHooks: Integrated metrics and tracing support
  - FakeClock: Deterministic time control for testing
  - WithMaxEntries: Resource protection for entry limits
  - WithMaxSearchYears: Configurable schedule search limits
  - Named jobs: Unique job names with duplicate prevention
  - Tagged jobs: Categorization and bulk operations
  - Context support: Graceful shutdown via context cancellation
  - Run-once jobs: Single-execution jobs that auto-remove after running

The API is a drop-in replacement. Some specs robfig/cron accepts are errors
here, such as a minute step of 60, "0 *-5 * * *" and "* , * * *";
docs/MIGRATION.md lists them.

# Implementation

Cron entries are stored in a min-heap ordered by their next activation time,
providing O(log n) insertion/removal and O(1) access to the next entry.
Cron sleeps until the next job is due to be run.

Upon waking:
  - it runs each entry that is active on that second
  - it calculates the next run times for the jobs that were run
  - it re-heapifies the entries by next activation time
  - it goes to sleep until the soonest job.
*/
package cron
