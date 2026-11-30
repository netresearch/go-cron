# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Originally based on [robfig/cron](https://github.com/robfig/cron).

## [Unreleased]

### Added
- `DescribeSpec` and `Parser.DescribeSpec` return an English description of a
  spec, such as "at 2:05 am, 2:20 am, 2:35 am, and 2:50 am every day". Parse
  options go through `WithParseOptions`. Wording, grammar and method:
  `docs/DESCRIBE.md` (#205)
- `DescribeSpec` describes the day of month, day of week, month and year
  fields: "at 12 am on the 13th of the month when it falls on Friday",
  "at 9 am on the 1st of the month in January thru March" (#205)
- `DescribeSpec` describes `L`, `W`, `#`, `H`, descriptors and `@every`
  intervals: "at a fixed minute past the hour; the hash key fixes the minute",
  "every 1h30m from when scheduling started" (#205)
- `DescribeSpecNote` and `Parser.DescribeSpecNote` spell out the values the
  hash key picks; `SpecAnalysis.Description` and `SpecAnalysis.DescriptionNote`
  carry the description and the note (#205)
- `DescribeSpec` names a zone written with `TZ=` or `CRON_TZ=` and its shift
  from UTC: "at 9 am every day Kolkata time, 5 hours 30 minutes ahead of UTC"
  (#205)
- `WithSchedulerLocation` names the scheduler's zone, so `DescribeSpec` also
  gives a written zone's shift from it: "…, and 3 hours ahead of Los Angeles
  time"; `DescribeSpecNote` names the windows in which the zone is off that
  shift. Without it the description gives the shift from UTC only (#205)
- `Parser.AnalyzeSpec` analyzes a spec with the parser's own settings and
  takes `WithSchedulerLocation` (#205)
- `AnalyzeSpec` warns when a spec never runs (`0 0 30 2 *`), when it has no
  run left or its next run lies after the years `Next` searches, and when an
  hour range wraps past midnight on a day that is not every day, where it
  names two schedules for the night into the next day when they are exact
  (#205)

### Changed
- Describing a spec with a written zone loads the zone once, not three times,
  and `AnalyzeSpec` loads it twice, not five times: both take about 60% less
  time for such a spec

### Fixed
- `AnalyzeSpec` splits the year off `Fields` as the parser does. With `Year`,
  `0 9 * * 1 *` reported the `*` year as the day of the week and the `9` as
  the minute; a year counted only when it held a number of 100 or more
- `AnalyzeSpec` names `Fields` by the parser's fields. With `Second` and
  `DowOptional`, `30 0 9 15 6` reported `30` as the minute and `15` as the
  month; a parser without the time fields (`Dom | Month | Dow`) left
  `Fields` empty

### Planned for v2
- Context-aware Job interface with graceful shutdown support

## [0.19.0] - 2026-11-02

Fix release with one feature. Most changes correct `Next` and `Prev` around DST
transitions and unusual time zones, and the hash (`H`) syntax. The minimum Go
version stays at 1.26. Three changes can alter results of existing code:

- A named job on a `Cron` with the built-in `Parser` uses its name as the `H`
  hash key. A job that has a name and a parser key gets new `H` values
  ([PR#471]).
- `H/1`, `H` in the day-of-week field and an `H` step larger than its range
  select other values than before ([PR#459]).
- A year field that selects more than 100,000 years is a parse error
  ([PR#473]).

### Added
- On a `Cron` with the built-in `Parser`, a named job uses its name as the hash
  key for `H`. The parser still needs the `Hash` option, which `FullParser()`
  includes and the default parser of `New()` does not. With
  `New(WithParser(FullParser()))`, `AddFunc("H * * * *", f,
  WithName("job-a"))` works without a parser key, and named jobs with the same spec are spread over the field, as in
  Jenkins. An unnamed job keeps the parser's `WithHashKey`. A job with both a
  name and a parser key gets new `H` values, and renaming a job moves it.
  A custom `ScheduleParser` is unchanged and needs its own key. ADR-028
  records the decision ([PR#471])
- `DowStepToSaturday` parse option: a day-of-week `N/step` (such as `1/2`) runs
  up to Saturday (6), as in robfig/cron, instead of up to Sunday as 7. It
  accepts the same specs as the default parser. Contributed by [@mrueg]
  ([PR#443])

### Changed
- A year field selects at most 100,000 years, counted over all items of a list.
  A spec above the limit returns an error at once; before, `1-20000000` took
  3.6 s and 2 GiB to parse. All years up to 99999 fit, and a step counts, so
  `1-2147483647/100000` still parses. Reported by [@norman-abramovitz]
  ([PR#473])

### Fixed
- `RobfigCompat` now includes `DowStepToSaturday`, so `0 0 * * 1/2` runs on
  Monday, Wednesday and Friday as in robfig/cron v3, and no longer also on
  Sunday as in v0.18.0. Contributed by [@mrueg] ([PR#443])
- On a DST fall-back day, a spec that runs hourly or more often keeps its
  rhythm through both copies of the repeated hour, and a spec at fixed times
  runs each of them once. Before, `0,30 1 * * *` in America/New_York ran 01:00
  and 01:30 in both EDT and EST. ADR-027 supersedes the fall-back part of
  ADR-016. Reported by [@norman-abramovitz] ([PR#448])
- A job in a DST spring-forward gap runs once on the transition day for gaps of
  any length and at any hour, and `Next` reports that run from any start time
  before it. `15 2 * * *` in Australia/Lord_Howe and `30 0 * * *` in
  America/Santiago had no run on their transition days. Reported by
  [@norman-abramovitz] ([PR#449])
- `WithMissedPolicy` computes catch-up times in the cron location, also when the
  `WithPrev` value carries another location. A last run time restored in UTC no
  longer shifts the catch-ups or repeats a day that already ran ([PR#452])
- `Prev` returns at a month that starts in a repeated fall-back period. Before,
  it looped forever there, for example at `Asia/Gaza` 2004-10-01 ([PR#453])
- `Next` and `Prev` return the right times in a zone whose UTC offset is not a
  whole number of minutes, such as a `time.FixedZone` with seconds or local
  mean time before 1972 ([PR#454])
- `H/1` selects every value like `*/1`. `H` in the day-of-week field chooses
  each of the seven days equally often; before, Sunday was chosen twice as
  often. An `H` step at or above the size of its range selects one value;
  before, a step larger than the range could leave the field empty, and `Next`
  returned the zero time. A plain day-of-week wraparound with a step,
  such as `5-1/2`, no longer counts Sunday twice ([PR#459])
- `Next` starts each new year, month and day at its first instant. Before, it
  skipped matching times where a date starts at a skipped or repeated midnight:
  `TZ=America/Asuncion 0 0 25 11 *` skipped November 2023 ([PR#461])
- `L`, `L-n`, `#L`, `LW` and `nW` match the right day in zones that skip the
  midnight of a month's last day, because month length and weekday come from
  the calendar. Before, `L` in Atlantic/Azores ran on 2024-03-30 instead of
  2024-03-31 ([PR#465])
- With `WithCache()`, the parse cache key holds the spec and every parser
  setting that changes the result, including the hash key. Before,
  `ParseWithHashKey` returned the schedule cached for another key, and derived
  parsers received results parsed under other settings ([PR#466])

### Documentation
- `doc.go` and `docs/API_REFERENCE.md` describe the hash (`H`) syntax:
  `H`, `H/n`, `H(a-b)`, `H(a-b)/n`, where the key comes from, and which fields
  accept it. New `Example` functions check every value the documentation
  quotes ([PR#464])

## [0.18.0] - 2026-10-28

Feature release. The additions are new API and opt-in parse options; the
default parser keeps its behaviour except for the fixes below, and the minimum
Go version stays at 1.26. `SpecSchedule` gains a field, so code that builds a
`SpecSchedule` with an unkeyed struct literal needs one more value.

### Added
- `Union(schedules...)` and `ParseUnion(parser, specs...)` return a
  `*UnionSchedule` that runs one entry on several cron expressions. A time that
  two expressions share runs the job once. The DST fall-back guard checks each
  member in its own zone ([PR#436])
- `Locker` interface, `NewMemoryLocker(clock)` and the `SkipDuplicateRuns`
  wrapper. Scheduler instances that share a `Locker` run each scheduled time
  once: the wrapper reserves `name@<scheduled time in UTC>` before the run and
  keeps the reservation after it. A locker error skips the run. ADR-025 moves
  the `Locker` interface into the library; the stores stay in user code
  ([PR#437])
- `NewConcurrencyGroups()` with `MaxConcurrent` and `MaxConcurrentSkip` share a
  concurrency limit by name between jobs that do not share one wrapper value,
  within one process ([PR#438])
- `SkipWhileLocked` wrapper: across scheduler instances, a run is skipped while
  another run holds the same resource name in the shared `Locker`. The key is
  released when the run ends, also after a panic ([PR#439])
- `@every_aligned <duration>` runs at every multiple of the duration since
  1970-01-01 00:00 UTC, so a restart does not delay the job and several
  instances compute the same times. `@every_start <duration>` counts from the
  start, as `@every` does by default. The `AlignEvery` parse option makes plain
  `@every` aligned. New API: `AlignedSchedule`, `EveryAligned`,
  `EveryAlignedWithMin`. ADR-026 records the decisions ([PR#440])
- `LenientSteps` parse option accepts steps at or above the range size
  (`*/60`, `0-5/10`), as robfig/cron and Vixie cron do, and a step on a
  Sunday-as-7 term (`7/2`). Contributed by [@riki137] ([PR#419])
- `StrictDays` parse option rejects a day of month that occurs in none of the
  selected months, such as `0 0 30 2 *`, at parse time instead of returning the
  zero time from `Next` after a five-year search. Contributed by [@riki137]
  ([PR#421])
- `StepWildcard` parse option: with `DowOrDom`, a stepped star (`*/2`) in the
  day-of-month or day-of-week field still counts as unrestricted, as in Vixie
  cron and cronie. Without `DowOrDom` it changes nothing. Contributed by
  [@riki137] ([PR#420])
- `RobfigCompat` parser option that parses and schedules specs like
  robfig/cron v3. It combines `DowOrDom` with three new options that can also
  be used on their own: `LenientSteps` accepts steps >= the range size (e.g.
  `*/60`), `EveryRoundUp` rounds interval durations below the minimum up
  instead of rejecting them, and `DSTSkip` skips times in a DST spring-forward
  gap instead of running in the hour after it, in both `Next` and `Prev`. Defaults
  are unchanged. `SpecSchedule` gains a `DSTSkip` field, so code that builds a
  `SpecSchedule` with an unkeyed struct literal needs one more value.
  Contributed by [@mrueg] ([PR#426])

### Fixed
- `@every 1h` and other intervals no longer lose a regular run on the DST
  fall-back day. The fall-back guard skipped a next time that showed the
  previous run's wall-clock time, which for an interval is a regular run: in
  America/New_York, `@every 1h` was scheduled 2 times instead of 3 across the
  fall-back hour of 2026-11-01. Intervals are now exempt; calendar specs keep
  the guard. A union run is skipped only when every member that fires then is a
  calendar spec that repeats the time ([PR#440])
- A wraparound range whose start is above the field maximum or whose end is
  below the field minimum is a parse error. `0 25-1 * * *` and `0 0 5-0 * *`
  parsed before ([PR#419])
- `WithMinEveryInterval` with a fractional minimum no longer truncates an
  interval below that minimum. With a 1500ms minimum, `@every 1700ms` ran every
  1s; it now runs every 2s, the next whole second above the minimum ([PR#426])

### Documentation
- `DISTRIBUTED_LOCKING_GUIDE.md` describes `Locker`, `SkipDuplicateRuns` and
  `SkipWhileLocked`, and explains why a lock named after the job and released
  after the run does not deduplicate. The PostgreSQL pattern releases its
  advisory lock on the connection that took it ([PR#439])
- `docs/API_REFERENCE.md` lists the new parse options ([PR#426])

## [0.17.0] - 2026-10-25

Feature release. The additions are new API; no existing signature or behaviour
changes, and the minimum Go version stays at 1.26.

### Added
- `RunInfoFromContext(ctx)` returns the `RunInfo` of the invocation a job runs
  for: the time it was scheduled for and what started it. `TriggerKind` names
  five starts: `TriggerScheduled`, `TriggerManual`, `TriggerCatchUp`,
  `TriggerDependency` (a workflow child) and `TriggerImmediate` (the first run
  of an entry added `WithRunImmediately`). For a scheduled fire and a catch-up
  the time is the schedule's, not the start time ([PR#429])
- `TriggerEntryWithInfo` and `TriggerEntryWithInfoByName` start an entry with a
  `RunInfo` the caller chooses, for example a catch-up it decided on itself. An
  invalid `TriggerKind` returns `ErrInvalidRunInfo` ([PR#429])
- `RemoveAndWait` and `RemoveByNameAndWait` remove an entry and wait, bounded by
  a context, until the invocations that were running at the removal have
  returned. `RemoveByName` followed by `WaitForJobByName` never waited, because
  the removal deletes the name the wait looks up ([#428], [PR#429])

### Documentation
- ADR-023 (`RunInfo` in the job context) and ADR-024 (remove and wait); the ADR
  index lists ADR-022 ([PR#429])

## [0.16.2] - 2026-10-25

Bug-fix release. The public API is unchanged and the minimum Go version stays at
1.26. Two fixes change runtime behaviour.

### Fixed
- A panicking `ObservabilityHooks` callback no longer ends the process. Hooks
  run in their own goroutine, but an unrecovered panic in any goroutine ends the
  process, so in every release since 0.6.0 a hook that panicked crashed the
  program, contrary
  to ADR-003. `New()` now wraps the configured hooks so each one recovers the
  panic and logs it with the hook name. `ObservabilityHooks` gains no field
  ([PR#432])
- On the DST spring-forward day, `Prev()` now reports the run that a job
  scheduled in the skipped hour makes in the hour after the gap, so `Prev()` and
  `Next()` agree. For `CRON_TZ=America/New_York 30 2 * * *`,
  `Prev(2026-03-09 00:00)` returns 2026-03-08 03:30 EDT instead of
  2026-03-07 02:30 EST ([PR#430])
- `Next()` no longer drops the spring-forward run when the hour before the gap
  is scheduled too. `0 1,2 * * *` in America/New_York went from 01:00 EST
  straight to the next day and now returns 03:00 EDT, as `0 2 * * *` always
  did. Schedules of this shape gain one run on spring-forward days ([PR#430])

### Documentation
- ADR-016, `doc.go` and `docs/DST_HANDLING.md` state that a 2:30 job runs at
  3:30 on the spring-forward day, which is what `Next()` has done since the fork
  took robfig/cron#541; they had said 3:00 ([PR#430])
- ADR-002, 003, 006, 009, 012, 016, 017, 018 and 019 are corrected or dated to
  match the code, and each decision that had no test is now pinned by one
  ([PR#432])

### Internal
- Toolchain updated to go1.27.3; the `go` directive stays at 1.26 ([PR#422],
  [PR#425])
- CI synced with the organization's Go library template; the secret scan is
  betterleaks instead of gitleaks ([PR#415], [PR#416], [PR#418])
- Renovate extends the organization preset and runs `go mod tidy` after Go
  module updates ([PR#423], [PR#424])
- `.bestpractices.json` records the evidence for the OpenSSF Best Practices
  badge ([PR#414], [PR#417])

## [0.16.1] - 2026-09-22

Maintenance release. The public API is unchanged, the minimum Go version stays
at 1.26, and no scheduling behaviour differs from 0.16.0.

### Changed
- Toolchain updated to go1.27.1. Only the `toolchain` directive moved; the `go`
  directive stays at 1.26, so importers are unaffected ([PR#410])

### Internal
- Library code modernized via `go fix`: `entryCount` in `cron.go` and the circuit
  breaker's `failures` and `lastFailNano` in `retry.go` are now `atomic.Int64`
  instead of plain `int64` reached through `atomic.LoadInt64(&x)`. Same memory
  semantics; the atomic types additionally carry their own 64-bit alignment, so
  those fields no longer depend on their position in the struct to stay correct
  on 32-bit platforms. The CAS loop ADR-019 requires is unchanged ([PR#411])
- Test files modernized via `go fix`, this time including the ones behind
  `//go:build integration`, which a run without the tag never sees: `for range n`,
  `wg.Go`, and further `atomic.Int32/Int64` conversions ([PR#411])
- Benchmarks converted from `for i := 0; i < b.N; i++` to `for b.Loop()`
  (Go 1.24), which manages the timer itself and keeps the loop body's values
  alive. One benchmark keeps `b.N`: it stops the timer around its per-iteration
  setup, and b.Loop requires a running timer at each call ([PR#412])

### Documentation
- The 0.16.0 entry credits the changes its release cut had missed ([PR#404])
- ADR-019's example code shows the `atomic.Int64` spelling the tree now uses; the
  decision it records is unchanged ([PR#411])

### CI
- Releases are published directly instead of being drafted first ([PR#405])
- Renovate processes this fork again, and no longer proposes raising the `go`
  directive — that line is the library floor, and a bump would force every
  importer up. Only the `toolchain` directive follows the newest patch
  ([PR#406], [PR#410])
- The Dependabot configuration is removed; Renovate is the only updater
  ([PR#409])

## [0.16.0] - 2026-08-26

### Added
- Optional job priority: decides execution order when multiple jobs fire at the same instant. Contributed by [@manu52697] ([PR#399])

### Changed
- **BREAKING**: minimum supported Go version raised from 1.25 to 1.26 (Go release policy: two most recent releases, now 1.26 + 1.27); toolchain updated to go1.27.0 ([PR#402])

### Documentation
- How to verify a release (checksums, Cosign signatures, SLSA provenance) is now documented. Contributed by [@manu52697] ([PR#393])
- Every surface that declared the old floor now says Go 1.26+ (package godoc, README, FAQ, MIGRATION checklist, PROJECT_INDEX, AGENTS); the stale pre-go-check required-checks list in BRANCH_PROTECTION.md was rewritten to match the live ruleset ([PR#402])

### Internal
- Test files modernized via `go fix` (`for range n`, `wg.Go`, `any`, `atomic.Int32/Int64`, `slices.Contains`); no library code or public API changed ([PR#402])

## [0.15.1] - 2026-07-28

Documentation-only release. No library code changed; it exists so that
pkg.go.dev, which renders the latest tagged version, picks up the corrected
day-of-week documentation.

### Documentation
- **Day-of-week accepts `7` for Sunday** ([PR#390]): The day-of-week field is now
  documented as `0-7` rather than `0-6`, with an explicit note that Sunday can be
  written as either `0` or `7`. The parser has always normalized `7` to `0`
  (`parser.go`), so this corrects the documentation, not the behavior. Updated in
  `doc.go`, README, `docs/ARCHITECTURE.md`, and `docs/PROJECT_INDEX.md`. Thanks to
  [@hxl9654] for the contribution!
- **Concurrency model and invariants** ([PR#385]): AGENTS.md now describes which
  goroutine owns mutable scheduling state, lists the channels that serialize
  external access, and records the three invariants contributors must preserve
  (channel-routed mutations, mutex held across channel ops, deep-copied `Entry`
  fields).
- **Go Report Card badge removed** ([PR#391]): The service is sunset.

### Changed
- **CI: sync with `netresearch/.github` go-lib templates** ([PR#384], [PR#387],
  [PR#388]): Dependabot grouping, labeler and auto-merge-deps configuration
  realigned with the template; CodeQL gained the `merge_group` trigger.

[PR#384]: https://github.com/netresearch/go-cron/pull/384
[PR#385]: https://github.com/netresearch/go-cron/pull/385
[PR#387]: https://github.com/netresearch/go-cron/pull/387
[PR#388]: https://github.com/netresearch/go-cron/pull/388
[PR#390]: https://github.com/netresearch/go-cron/pull/390
[PR#391]: https://github.com/netresearch/go-cron/pull/391
[@hxl9654]: https://github.com/hxl9654

## [0.15.0] - 2026-06-02

### Added
- **`DrainAndUpsertJob`** ([PR#381]): windowless variant of `UpsertJob` for graceful
  reschedule. Pauses the named entry, drains any in-flight invocation, swaps the
  schedule and job, then restores the entry's prior paused state — closing the
  narrow window in which the two-step `WaitForJobByName` → `UpsertJob` sequence
  could let the old schedule fire once more between the wait and the
  replacement. Composes existing serialized methods, so the drain never holds a
  cron lock. Motivated by the
  [weaviate object-TTL scheduler](https://github.com/weaviate/weaviate/pull/10477);
  see [ADR-022](docs/adr/ADR-022-drain-and-upsert.md).

## [0.14.0] - 2026-04-16

### Added
- **`RunJob` helper** ([#355], [PR#356]): Exported `RunJob(ctx, job)` dispatches to
  `JobWithContext.RunWithContext(ctx)` or `Job.Run()` automatically. Intended for
  custom `JobWrapper` implementations so they don't need to reimplement the
  type-switch. The internal `startJobWithExecution` in `cron.go` now uses `RunJob`
  to consolidate the duplicated dispatch logic.

### Fixed
- **FakeClock `BlockUntil` missed-wakeup race** ([#357], [PR#358]): The channel-based
  waiter list had a classic missed-wakeup race — if a timer was created between the
  mutex unlock and channel receive in `BlockUntil`, the notification was lost and the
  caller hung indefinitely. Replaced with `sync.Cond` where `Wait()` atomically
  releases the mutex and sleeps, guaranteeing no missed broadcasts. Also removed the
  redundant `fired` field from `fakeTimer`.

### Changed
- **CI: org workflow references** ([PR#359]): Reusable workflows from
  `netresearch/.github` now reference `@main` instead of SHA-pinned commits,
  so upstream improvements propagate automatically.
- **Toolchain** ([PR#360]): Updated from `go1.25.5` to `go1.26.2` (minimum `go 1.25`
  unchanged).
- **DST documentation** ([PR#354]): Added industry context and references (POSIX,
  ISC cron, systemd, Kubernetes CronJob) to DST handling docs.

[#355]: https://github.com/netresearch/go-cron/issues/355
[PR#356]: https://github.com/netresearch/go-cron/pull/356
[#357]: https://github.com/netresearch/go-cron/issues/357
[PR#358]: https://github.com/netresearch/go-cron/pull/358
[PR#359]: https://github.com/netresearch/go-cron/pull/359
[PR#360]: https://github.com/netresearch/go-cron/pull/360
[PR#354]: https://github.com/netresearch/go-cron/pull/354

## [0.13.4] - 2026-04-02

### Fixed
- **DST fall-back duplicate execution** ([#349], [PR#350]): Jobs scheduled during DST
  fall-back transitions (when wall-clock time repeats) no longer fire twice. The
  scheduler detects when `Next()` returns the second occurrence of the same wall-clock
  time and skips it, consistent with ISC cron behavior and ADR-016.
- **Hash expression false positive on day names** ([PR#347]): Day-of-week names
  containing "H" (e.g., `THU`) no longer incorrectly trigger hash expression
  validation, which previously caused valid expressions like `0 0 * * THU` to fail.
- **SLSA provenance format** ([PR#345]): Fixed provenance subject format and flaky
  example test.
- **Supply chain hardening** ([PR#348]): SHA-pinned all GitHub Actions and added
  Dependabot for actions updates.
- **Release attestation** ([PR#353]): Migrated to shared reusable workflows; fixed
  broken attestation by removing unpinned transitive dependency.

### Changed
- Rebranded from "maintained fork" to standalone project ([PR#344]).

[#349]: https://github.com/netresearch/go-cron/issues/349
[PR#350]: https://github.com/netresearch/go-cron/pull/350
[PR#347]: https://github.com/netresearch/go-cron/pull/347
[PR#345]: https://github.com/netresearch/go-cron/pull/345
[PR#348]: https://github.com/netresearch/go-cron/pull/348
[PR#353]: https://github.com/netresearch/go-cron/pull/353
[PR#344]: https://github.com/netresearch/go-cron/pull/344

## [0.13.1] - 2026-03-08

### Fixed
- **Race condition in `Entry`/`EntryByName` and `ScheduleJob`** ([PR#336]): When the
  scheduler is running, `Entry`/`EntryByName` now route lookups through the run loop
  channel while holding `runningMu`, preventing concurrent map access. `ScheduleJob`
  now routes through the `c.add` channel when running, ensuring all heap/map
  modifications happen atomically in the run loop. `Entry`, `EntryByName`, and
  `Entries` now return struct copies with cloned `Tags` slices, preventing
  callers from mutating internal scheduler state.

[PR#336]: https://github.com/netresearch/go-cron/pull/336

## [0.13.0] - 2026-02-23

### Added
- **Quoted timezone values** ([#335], [PR#337]): Shell users can now write
  `TZ="America/New_York"` or `TZ='UTC'` in cron spec strings. Matching single
  or double quotes are stripped before validation.

[#335]: https://github.com/netresearch/go-cron/issues/335
[PR#337]: https://github.com/netresearch/go-cron/pull/337

## [0.12.0] - 2026-02-17

### Added
- **`PauseEntry`/`ResumeEntry`** ([#203], [PR#323]): Temporarily suspend individual
  entries without removing them. Paused entries remain in the scheduler with their
  schedule advancing, but execution is skipped. Includes `ByName` variants,
  `IsEntryPaused`/`IsEntryPausedByName` query methods, `WithPaused()` JobOption,
  and exported `Entry.Paused` field visible in snapshots.
- **Triggered jobs** ([#311], [PR#325]): Jobs that never fire automatically, only when
  explicitly triggered. Register with `@triggered`, `@manual`, or `@none` descriptors,
  then execute on demand via `TriggerEntry`/`TriggerEntryByName`. Includes
  `TriggeredSchedule` type, `IsTriggered()` helper, exported `Entry.Triggered` field,
  `ErrEntryPaused`/`ErrNotRunning` sentinel errors, and compatibility with all existing
  features (middleware, context, pause/resume, run-once, observability hooks).
- **CircuitBreaker state monitoring** ([#185], [PR#326]): `CircuitBreakerWithHandle()`
  returns a `*CircuitBreakerHandle` for querying state (`State()`, `Failures()`,
  `LastFailure()`, `CooldownEnds()`). `WithStateChangeCallback()` option emits events
  on state transitions (Closed→Open, Open→HalfOpen, HalfOpen→Closed, HalfOpen→Open).
- **RetryWithBackoff/RetryOnError attempt callback** ([#186], [PR#326]):
  `WithRetryCallback()` option invokes a callback after each attempt with
  `RetryAttempt` metadata (attempt number, delay, error/panic value, whether another
  retry will follow).
- **Rate limiting middleware** ([#167], [PR#327]): `MaxConcurrent(n)` limits total
  concurrent job executions across all wrapped entries (wait for slot).
  `MaxConcurrentSkip(logger, n)` skips execution when full.
- **`PrevN` schedule introspection** ([#297], [PR#328]): Query the previous n execution
  times for any schedule implementing `ScheduleWithPrev`. Returns times in reverse
  chronological order. Complements the existing `NextN`, `Between`, `Count`, and
  `Matches` introspection functions.
- **Workflow/DAG dependencies** ([#312], [PR#330]):
  - `AddDependency`/`AddDependencyByName` — wire dependency edges between entries
  - `RemoveDependency`/`RemoveDependencyByName` — remove dependency edges
  - `Dependencies`/`DependenciesByName` — query dependency edges for an entry
  - `NewWorkflow`/`AddWorkflow` — declarative workflow builder with `Step`, `After`, `Final`
  - `WorkflowStatus`/`ActiveWorkflows` — query workflow execution state
  - `WorkflowExecutionID` — extract execution ID from job context
  - `WithWorkflowRetention` — configure completed execution retention count
  - 4 trigger conditions: `OnSuccess`, `OnFailure`, `OnSkipped`, `OnComplete`
  - `OnWorkflowComplete` observability hook
- **CodSpeed continuous benchmarking** ([PR#333])

### Fixed
- **Recover workflow-awareness** ([PR#331]): `Recover` wrapper now re-panics in
  workflow context so the workflow engine correctly detects job failures.
- **Workflow shutdown hang** ([PR#331]): `Stop()` no longer hangs when workflow jobs
  are in flight. The `jobDone` send is now non-blocking when the entry context is
  canceled, preventing goroutines from blocking forever after the run loop exits.
- **Workflow state isolation** ([PR#331]): `WorkflowStatus` and `ActiveWorkflows` now
  return deep copies of workflow execution state, preventing callers from mutating
  internal scheduler maps.
- **Multi-condition dependency removal** ([PR#331]): `RemoveDependency` now correctly
  removes all edges between a parent-child pair (e.g., `OnSuccess` + `OnFailure`),
  not just the first match. Also fixed in `removeEntry` cleanup.

[#167]: https://github.com/netresearch/go-cron/issues/167
[#185]: https://github.com/netresearch/go-cron/issues/185
[#186]: https://github.com/netresearch/go-cron/issues/186
[#203]: https://github.com/netresearch/go-cron/issues/203
[#297]: https://github.com/netresearch/go-cron/issues/297
[#311]: https://github.com/netresearch/go-cron/issues/311
[#312]: https://github.com/netresearch/go-cron/issues/312
[PR#323]: https://github.com/netresearch/go-cron/pull/323
[PR#325]: https://github.com/netresearch/go-cron/pull/325
[PR#326]: https://github.com/netresearch/go-cron/pull/326
[PR#327]: https://github.com/netresearch/go-cron/pull/327
[PR#328]: https://github.com/netresearch/go-cron/pull/328
[PR#330]: https://github.com/netresearch/go-cron/pull/330
[PR#331]: https://github.com/netresearch/go-cron/pull/331
[PR#333]: https://github.com/netresearch/go-cron/pull/333

## [0.11.0] - 2026-02-12

### Added
- **`UpdateEntry`/`UpdateEntryByName`** ([#313], [PR#314]): Atomically replace both
  schedule and job function of an existing entry. The new job is re-wrapped through
  the configured Chain. Useful when rescheduling requires a new closure (e.g.,
  `context.WithCancel` per schedule change). Returns `ErrNilJob` if job is nil.
- **Per-entry context** ([PR#315]): Each entry now has its own `context.Context` derived
  from the Cron's base context. Jobs implementing `JobWithContext` receive this per-entry
  context instead of the shared base context. The entry context is automatically canceled
  when the entry is removed or when its job is replaced via `UpdateEntry`. Schedule-only
  updates (`UpdateSchedule`) do not cancel the context. `Stop()` cancels the base
  context, which cascades to all entry contexts.
- **`UpdateEntryJob`/`UpdateEntryJobByName`** ([PR#315]): Convenience methods that parse
  a spec string with the Cron's configured parser, then atomically replace both schedule
  and job. Eliminates the need for callers to construct their own parser matching the
  Cron's configuration.
- **Context-propagating chain wrappers** ([PR#316]): All chain wrappers (`Recover`,
  `DelayIfStillRunning`, `SkipIfStillRunning`, `Timeout`, `Jitter`,
  `JitterWithLogger`) now implement `JobWithContext` and propagate the incoming
  context to inner jobs that also implement `JobWithContext`. Previously, only
  `TimeoutWithContext` propagated context; other wrappers returned `FuncJob`
  which broke the context chain. This means per-entry context now flows through
  the entire wrapper chain to context-aware jobs.
- **`UpsertJob`** ([PR#316]): Create-or-update convenience method that combines `AddJob`
  and `UpdateEntry` into a single call. Requires `WithName` option. If an entry with
  the name exists, its schedule and job are atomically updated; otherwise a new
  entry is created. Handles TOCTOU races via retry. Returns `ErrNameRequired` if
  no name is provided.
- **`WaitForJob`/`WaitForJobByName`** ([#317], [PR#318]): Block until all
  currently-running invocations of an entry complete. Returns immediately if the entry
  is not running or does not exist. Enables graceful job replacement without manual
  WaitGroup tracking: `cr.WaitForJobByName("job"); cr.UpsertJob(...)`. Per-entry
  tracking uses a mutex-protected counter on each entry, wired into `startJob`.
- **`IsJobRunning`/`IsJobRunningByName`** ([PR#319]): Non-blocking query to check
  whether an entry has any invocations currently in flight. Useful for monitoring
  dashboards and conditional logic (e.g., skip waiting if not running).

[#313]: https://github.com/netresearch/go-cron/issues/313
[PR#314]: https://github.com/netresearch/go-cron/pull/314
[PR#315]: https://github.com/netresearch/go-cron/pull/315
[PR#316]: https://github.com/netresearch/go-cron/pull/316
[#317]: https://github.com/netresearch/go-cron/issues/317
[PR#318]: https://github.com/netresearch/go-cron/pull/318
[PR#319]: https://github.com/netresearch/go-cron/pull/319

## [0.10.0] - 2026-02-08

### Added
- **`WithCapacity(n)`** ([#287], [PR#290]): Pre-allocate internal data structures for
  known workload sizes.
- **`WithMissedPolicy()`** ([#296], [PR#303]): Catch-up policy for jobs that missed
  their scheduled time while the scheduler was stopped.
- **`RetryOnError()`** ([PR#306]): Error-based retry middleware — retries when a job
  returns an error (complements `RetryWithBackoff` which retries on panics).
- **`UpdateSchedule()`/`UpdateScheduleByName()`** ([PR#307]): Atomically replace an
  entry's schedule at runtime without removing and re-adding.
- **`UpdateJob()`/`UpdateJobByName()`** ([PR#309]): Atomically replace an entry's job
  function at runtime.
- **`ValidateSpecWith()`/`Cron.ValidateSpec()`** ([PR#308]): Rich validation API that
  returns structured analysis without creating a schedule.

[#287]: https://github.com/netresearch/go-cron/issues/287
[#296]: https://github.com/netresearch/go-cron/issues/296
[PR#290]: https://github.com/netresearch/go-cron/pull/290
[PR#303]: https://github.com/netresearch/go-cron/pull/303
[PR#306]: https://github.com/netresearch/go-cron/pull/306
[PR#307]: https://github.com/netresearch/go-cron/pull/307
[PR#308]: https://github.com/netresearch/go-cron/pull/308
[PR#309]: https://github.com/netresearch/go-cron/pull/309

## [0.9.1] - 2026-01-17

### Added
- **DOM/DOW AND logic warnings** ([#277], [PR#285]): Runtime notification when both day-of-month
  and day-of-week are restricted, helping users understand AND logic behavior
  - `SpecAnalysis.Warnings` field for programmatic inspection via `AnalyzeSpec()`
  - Cron-level logger emits info message when scheduling affected jobs
  - Warnings suppressed when `DowOrDom` option is used (legacy OR behavior)

### Documentation
- **ADR-008** ([PR#284]): Architecture decision record documenting DOM/DOW AND logic rationale
- Improved breaking change visibility in README, CHANGELOG, and MIGRATION.md ([PR#282])
- Fixed version reference in RetryWithBackoff migration guide ([PR#283])

[PR#282]: https://github.com/netresearch/go-cron/pull/282
[PR#283]: https://github.com/netresearch/go-cron/pull/283
[PR#284]: https://github.com/netresearch/go-cron/pull/284
[PR#285]: https://github.com/netresearch/go-cron/pull/285

## [0.9.0] - 2026-01-16

> [!WARNING]
> **Breaking change:** DOM/DOW matching now uses AND logic by default.
> See [MIGRATION.md](docs/MIGRATION.md#domdow-and-logic-277) for details and the `DowOrDom` legacy option.

### Changed
- **BREAKING: DOM/DOW matching now uses AND logic** ([#277], [PR#279]): When both day-of-month
  and day-of-week are specified, both must match. This is consistent with all other cron fields
  and enables useful patterns:
  - `0 0 25-31 * FRI` = last Friday of month
  - `0 0 1-7 * MON` = first Monday of month
  - `0 0 13 * FRI` = Friday the 13th
  - Use `DowOrDom` parser option for legacy OR behavior

### Added
- **Wraparound ranges** ([#276], [PR#278]): Cyclic fields now support ranges where start > end
  - Hours: `22-2` spans midnight (22, 23, 0, 1, 2)
  - Day-of-week: `FRI-MON` spans weekend (FRI, SAT, SUN, MON)
  - Month: `NOV-FEB` spans year boundary (NOV, DEC, JAN, FEB)
  - Supports step values: `22-2/2` = every 2 hours from 10pm to 2am
- **`DowOrDom` parser option** ([#277], [PR#279]): Legacy OR mode for DOM/DOW matching
  - Provides robfig/cron compatibility for users depending on OR behavior

### Fixed
- **Test reliability** ([PR#278]): Fixed flaky chain tests using channel synchronization

[#276]: https://github.com/netresearch/go-cron/issues/276
[#277]: https://github.com/netresearch/go-cron/issues/277
[PR#278]: https://github.com/netresearch/go-cron/pull/278
[PR#279]: https://github.com/netresearch/go-cron/pull/279

## [0.8.0] - 2025-12-26

### Added
- **`FullParser()` convenience function** ([PR#266]): Pre-configured parser with all features enabled
  (seconds, year, hash, extended syntax)
- **`YearOptional` parser option** ([PR#266]): Auto-detect year field by value >= 100

### Changed
- **Security hardening**: Improved workflow permissions and branch protection documentation

### Documentation
- Updated changelog with v0.7.1 contributor attribution

[PR#266]: https://github.com/netresearch/go-cron/pull/266

## [0.7.1] - 2025-12-17

### Fixed
- **Synchronize add/remove operations while cron is running** ([#262], [PR#264]): Fixed race condition
  when adding or removing jobs while the scheduler is running. Operations now use synchronous
  request/reply channels to ensure completion before returning. Thanks to [@jrouzierinverse] for
  the contribution!
- **Test reliability**: Fixed flaky `TestRunOnce_AddWhileRunning` test using polling instead of
  sleep, with increased timeout for Windows CI

### Changed
- **CI: Skip gitleaks on fork PRs**: Fork PRs now pass CI without requiring secrets, as GitHub
  Actions doesn't expose secrets to forks for security reasons

[#262]: https://github.com/netresearch/go-cron/issues/262
[PR#264]: https://github.com/netresearch/go-cron/pull/264
[@jrouzierinverse]: https://github.com/jrouzierinverse

## [0.7.0] - 2025-12-16

### Added
- **Extended cron syntax** ([#224], [#225], [PR#259]): Quartz/Jenkins-style modifiers as opt-in parser options
  - `#n` nth weekday of month (e.g., `FRI#3` = 3rd Friday) — see [`ExampleDowNth`]
  - `#L` last weekday of month (e.g., `FRI#L` = last Friday)
  - `L` last day of month, `L-n` nth from last — see [`ExampleDomL`]
  - `nW` nearest weekday, `LW` last weekday — see [`ExampleDomW`], [ADR-007]
  - New parser options: `DowNth`, `DowLast`, `DomL`, `DomW`, `Extended`
- **Year field support** ([#229], [PR#250], [PR#253]): Full year field in cron expressions
  - Sparse map storage for memory efficiency (years 1–2147483647)
  - Examples: `0 0 1 1 * 2025`, `0 0 * * * 2025-2030` — see [`ExampleNewParser_yearField`]
- **Jenkins H hash expressions** ([#230], [PR#251]): Deterministic load distribution
  - Hash-based scheduling: `H H * * *` distributes jobs across time
  - Configurable hash key: `Parser.WithHashKey()` — see [`ExampleNewParser_hash`]
- **Schedule introspection API** ([#210], [PR#249]): Query schedule metadata and field constraints
  - `Bounds()`, `Fields()`, `Matches()` for runtime schedule analysis
- **Validation API** ([#198], [PR#248]): Validate cron expressions without creating schedules
  - `Validate(spec)` single expression, `ValidateSpecs(specs...)` bulk validation
- **Run-once jobs** ([#231], [PR#252]): Single-execution scheduling with automatic removal
  - `WithRunOnce()` option, `AddOnceFunc()`, `AddOnceJob()` — see [`ExampleWithRunOnce`]
- **Schedule.Prev() method** ([#222], [PR#246]): Calculate previous execution time (inverse of `Next()`)
  - Useful for missed job detection — see [`ExampleScheduleWithPrev_Prev_detectMissed`]
- **Entry options** ([#221], [PR#245]): Fine-grained entry control
  - `WithPrev` stores previous run time — see [`ExampleWithPrev`]
  - `WithRunImmediately` triggers immediate first execution — see [`ExampleWithRunImmediately`]
- **IsRunning() method** ([#232], [PR#244]): Query scheduler running state — see [`ExampleCron_IsRunning`]
- **WithSecondOptional parser option** ([#220], [PR#242]): Flexible 5 or 6-field cron expressions
- **Sunday=7 support** ([#234], [PR#243]): Accept `7` as Sunday in day-of-week field (POSIX extension)
  - See [`ExampleParseStandard_sundayFormats`]
- **Jitter wrappers** ([#227], [PR#258]): Prevent thundering herd with randomized delays
  - `Jitter(maxJitter)`, `JitterWithLogger()` — see [`ExampleJitter`]

### Fixed
- **Test stability** ([PR#256]): Eliminated flaky timing in `SkipIfStillRunning` and `StopAndWait` tests
  using proper channel synchronization

### Changed
- **ScheduleWithPrev interface** ([PR#260]): Now optional via interface assertion for backward
  compatibility with custom Schedule implementations that don't implement `Prev()`
- **PanicWithStack** ([PR#261]): Added type alias for backward compatibility with code referencing
  the internal panic wrapper type
- **Year field storage** ([PR#253]): Sparse map storage for memory efficiency with expanded bounds

### Documentation
- Added [COOKBOOK] ([#204]) with practical recipes for common patterns
- Added [Architecture Decision Records][ADRs] ([#193]) for key design decisions
- Added [TESTING_GUIDE] ([#211]) with FakeClock usage and real-time integration tests

[#193]: https://github.com/netresearch/go-cron/issues/193
[#198]: https://github.com/netresearch/go-cron/issues/198
[#204]: https://github.com/netresearch/go-cron/issues/204
[#210]: https://github.com/netresearch/go-cron/issues/210
[#211]: https://github.com/netresearch/go-cron/issues/211
[#220]: https://github.com/netresearch/go-cron/issues/220
[#221]: https://github.com/netresearch/go-cron/issues/221
[#222]: https://github.com/netresearch/go-cron/issues/222
[#224]: https://github.com/netresearch/go-cron/issues/224
[#225]: https://github.com/netresearch/go-cron/issues/225
[#227]: https://github.com/netresearch/go-cron/issues/227
[#229]: https://github.com/netresearch/go-cron/issues/229
[#230]: https://github.com/netresearch/go-cron/issues/230
[#231]: https://github.com/netresearch/go-cron/issues/231
[#232]: https://github.com/netresearch/go-cron/issues/232
[#234]: https://github.com/netresearch/go-cron/issues/234
[PR#242]: https://github.com/netresearch/go-cron/pull/242
[PR#243]: https://github.com/netresearch/go-cron/pull/243
[PR#244]: https://github.com/netresearch/go-cron/pull/244
[PR#245]: https://github.com/netresearch/go-cron/pull/245
[PR#246]: https://github.com/netresearch/go-cron/pull/246
[PR#248]: https://github.com/netresearch/go-cron/pull/248
[PR#249]: https://github.com/netresearch/go-cron/pull/249
[PR#250]: https://github.com/netresearch/go-cron/pull/250
[PR#251]: https://github.com/netresearch/go-cron/pull/251
[PR#252]: https://github.com/netresearch/go-cron/pull/252
[PR#253]: https://github.com/netresearch/go-cron/pull/253
[PR#256]: https://github.com/netresearch/go-cron/pull/256
[PR#258]: https://github.com/netresearch/go-cron/pull/258
[PR#259]: https://github.com/netresearch/go-cron/pull/259
[PR#260]: https://github.com/netresearch/go-cron/pull/260
[PR#261]: https://github.com/netresearch/go-cron/pull/261
[PR#381]: https://github.com/netresearch/go-cron/pull/381
[ADR-007]: docs/adr/ADR-007-nw-skip-invalid-days.md
[ADRs]: docs/adr/
[COOKBOOK]: docs/COOKBOOK.md
[TESTING_GUIDE]: docs/TESTING_GUIDE.md
[`ExampleCron_IsRunning`]: example_test.go#ExampleCron_IsRunning
[`ExampleDomL`]: example_test.go#ExampleDomL
[`ExampleDomW`]: example_test.go#ExampleDomW
[`ExampleDowNth`]: example_test.go#ExampleDowNth
[`ExampleJitter`]: example_test.go#ExampleJitter
[`ExampleNewParser_hash`]: example_test.go#ExampleNewParser_hash
[`ExampleNewParser_yearField`]: example_test.go#ExampleNewParser_yearField
[`ExampleParseStandard_sundayFormats`]: example_test.go#ExampleParseStandard_sundayFormats
[`ExampleScheduleWithPrev_Prev_detectMissed`]: example_test.go#ExampleScheduleWithPrev_Prev_detectMissed
[`ExampleWithPrev`]: example_test.go#ExampleWithPrev
[`ExampleWithRunImmediately`]: example_test.go#ExampleWithRunImmediately
[`ExampleWithRunOnce`]: example_test.go#ExampleWithRunOnce

## [0.6.1] - 2025-12-03

### Changed
- **Go toolchain**: Updated from go1.25.0 to go1.25.5
- **CodeQL action**: Upgraded from v3.28.0 to v4.31.6
- **CodeQL workflow**: Added explicit workflow file for shields.io badge compatibility

## [0.6.0] - 2025-12-03

### Breaking Changes
- **RetryWithBackoff semantics**: `maxRetries=0` now means "no retries" (execute once, fail on panic).
  Previously `0` meant unlimited retries, which was a DoS risk.
  - **Migration**: Use `maxRetries=-1` for unlimited retries (explicit opt-in)
  - **Rationale**: Zero-value safety - forgotten configs now fail-fast instead of retrying forever

### Added
- **Min-heap scheduling**: O(log n) insertion/removal, O(1) next job lookup (upstream PR #423)
- **Index map compaction**: Automatic cleanup of index maps after frequent entry removals
- **WithClock option**: Inject custom time source for deterministic testing
- **WithMaxSearchYears option**: Configure how many years schedule matching searches before giving up
- **WithLogLevel option for Recover**: Configure log level (Error/Info) for recovered panics
- **WithMinEveryInterval option**: Configure minimum interval for `@every` expressions
  - Allow sub-second intervals for testing: `WithMinEveryInterval(0)` or `WithMinEveryInterval(100*time.Millisecond)`
  - Enforce longer minimums for rate limiting: `WithMinEveryInterval(time.Minute)`
- **EveryWithMin function**: Create constant delay schedules with custom minimum interval
- **Parser.WithMinEveryInterval**: Configure minimum interval on parser level
- **StandardParser function**: Get a copy of the standard parser for customization
- **StopWithTimeout**: Graceful shutdown with configurable timeout
- **StopAndWait**: Convenience method for blocking until all jobs complete
- **Context support**: `JobWithContext` interface and `WithContext` option
- **Job metadata**: `WithName` and `WithTags` options for job identification
- **RetryWithBackoff wrapper**: Exponential backoff retry for transient failures
- **CircuitBreaker wrapper**: Prevent cascading failures with automatic recovery
- **WithMaxEntries option**: Limit maximum entries to prevent memory exhaustion
- **Observability hooks**: `WithObservability` option for metrics integration
- **TryNewParser/MustNewParser**: Safe and panic-on-error parser constructors
- **Timeout callback**: Optional callback when job times out
- **Benchmark suite**: Comprehensive benchmark tests for parser, scheduler, and job operations
- **CI benchmarks**: CI job to run benchmarks and upload results as artifacts
- **Input validation**: Maximum spec length limit (1024 chars) to prevent DoS
- **Timeout JobWrapper**: `chain.Timeout(duration)` for job execution time limits
- **slog adapter**: `SlogLogger` for structured logging with Go 1.21+ slog
- **Multi-platform CI**: Windows, macOS, and Linux testing
- **ExampleTimeout_withContext**: Demonstrates idiomatic context-based cancellation pattern
- **Fuzz tests**: Fuzz testing for parser and scheduler robustness
- **Enterprise security**: SLSA provenance, gosec, govulncheck, gitleaks, trivy scanning

### Fixed
- **Panic on NewParser with no fields**: Returns error instead of panicking
- **Entry limit race condition**: Use atomic CAS for thread-safe limit checking
- **Flaky tests**: Fixed timing-sensitive tests with channel synchronization
  - `TestChainSkipIfStillRunning`
  - `TestStopAndWait`
  - `TestTimeoutWithContext`
  - `TestFakeClockSchedulerIntegration` subtests
- **Heap corruption**: Prevent stale heapIndex in Update operations
- **Time backwards handling**: Scheduler iterates over copy when time goes backwards
- **EntryID overflow**: Skip EntryID 0 on uint64 overflow

### Changed
- **EntryID uint64**: Changed from `int` to `uint64` for larger job capacity
- **slices package**: Uses Go 1.21+ `slices.SortFunc` and `slices.DeleteFunc`
- **Linting**: Uses golangci-lint v2.6.1 with modern rule set
- **Timeout wrapper logging**: Enhanced message clarifies "goroutine still running in background"
- **Parser complexity reduction**: Extracted helpers for better maintainability
- **safeExecute consolidation**: Unified panic recovery across codebase

### Security
- **Timezone validation**: Character and length restrictions for timezone strings to prevent DoS
- **RetryWithBackoff DoS prevention**: Zero-value is now safe default (no retries vs unlimited)
- **Enterprise-grade CI**: GitHub Actions hardened with SHA pinning and SLSA

## [0.5.0] - 2025-11-25

Initial release of netresearch/go-cron fork.

### Added
- **Step range validation**: Step size must be less than range size (upstream #543)
- **Minimum duration enforcement**: `@every` requires at least 1 second duration
- **DST handling**: ISC cron-compatible behavior for spring forward transitions
- **Time backwards handling**: Scheduler handles system time moving backwards gracefully
- **GitHub Actions CI**: Migrated from Travis CI with comprehensive workflow

### Fixed
- **Panic on nil receiver** (upstream #551): `Entry.Run()` no longer panics
- **Panic on empty timezone** (upstream #554): Parser returns error instead
- **Panic on timezone-only spec** (upstream #555): Parser returns error instead
- **removeEntry optimization**: Pre-allocates slice to reduce allocations
- **SkipIfStillRunning graceful quit**: Fixed jobWrapper cleanup behavior

### Changed
- **Go version**: Requires Go 1.25+
- **Module path**: Changed to `github.com/netresearch/go-cron`
- **Code style**: Applied De Morgan's law optimizations
- **Spelling**: Corrected 'cancelled' to 'canceled' (American English)

### Security
- Integrated gosec, govulncheck, gitleaks, and trivy security scanning

## Differences from upstream robfig/cron

This fork includes all features from robfig/cron v3 plus:

| Feature | robfig/cron | netresearch/go-cron |
|---------|-------------|---------------------|
| Scheduling algorithm | O(n) sort | O(log n) min-heap |
| Custom time source | No | WithClock option |
| Step range validation | No | Yes |
| @every minimum duration | No | 1 second (configurable) |
| Timezone validation | No | Yes |
| Input length limits | No | Yes |
| Timeout wrapper | No | Yes |
| slog adapter | No | Yes |
| EntryID type | int | uint64 |
| DST spring forward | Skips | ISC-compatible |
| Time backwards handling | No | Yes |
| Multi-platform CI | Linux only | Win/Mac/Linux |

## Migration from robfig/cron

1. Update import path:
   ```go
   // Before
   import "github.com/robfig/cron/v3"

   // After
   import "github.com/netresearch/go-cron"
   ```

2. Update `EntryID` usage if storing as `int`:
   ```go
   // Before
   var id int = c.AddJob(...)

   // After
   var id cron.EntryID = c.AddJob(...) // or uint64
   ```

3. Review cron expressions for step validation:
   ```go
   // Now returns error (step >= range size)
   _, err := cron.ParseStandard("*/60 * * * *") // Error: step (60) must be less than range size (60)
   ```

[Unreleased]: https://github.com/netresearch/go-cron/compare/v0.19.0...HEAD
[0.19.0]: https://github.com/netresearch/go-cron/compare/v0.18.0...v0.19.0
[PR#448]: https://github.com/netresearch/go-cron/pull/448
[PR#449]: https://github.com/netresearch/go-cron/pull/449
[PR#452]: https://github.com/netresearch/go-cron/pull/452
[PR#453]: https://github.com/netresearch/go-cron/pull/453
[PR#454]: https://github.com/netresearch/go-cron/pull/454
[PR#459]: https://github.com/netresearch/go-cron/pull/459
[PR#461]: https://github.com/netresearch/go-cron/pull/461
[PR#464]: https://github.com/netresearch/go-cron/pull/464
[PR#465]: https://github.com/netresearch/go-cron/pull/465
[PR#466]: https://github.com/netresearch/go-cron/pull/466
[PR#471]: https://github.com/netresearch/go-cron/pull/471
[PR#473]: https://github.com/netresearch/go-cron/pull/473
[@norman-abramovitz]: https://github.com/norman-abramovitz
[0.18.0]: https://github.com/netresearch/go-cron/compare/v0.17.0...v0.18.0
[PR#419]: https://github.com/netresearch/go-cron/pull/419
[PR#420]: https://github.com/netresearch/go-cron/pull/420
[PR#421]: https://github.com/netresearch/go-cron/pull/421
[PR#426]: https://github.com/netresearch/go-cron/pull/426
[PR#436]: https://github.com/netresearch/go-cron/pull/436
[PR#437]: https://github.com/netresearch/go-cron/pull/437
[PR#438]: https://github.com/netresearch/go-cron/pull/438
[PR#439]: https://github.com/netresearch/go-cron/pull/439
[PR#440]: https://github.com/netresearch/go-cron/pull/440
[PR#443]: https://github.com/netresearch/go-cron/pull/443
[@riki137]: https://github.com/riki137
[@mrueg]: https://github.com/mrueg
[0.17.0]: https://github.com/netresearch/go-cron/compare/v0.16.2...v0.17.0
[#428]: https://github.com/netresearch/go-cron/issues/428
[PR#429]: https://github.com/netresearch/go-cron/pull/429
[0.16.2]: https://github.com/netresearch/go-cron/compare/v0.16.1...v0.16.2
[PR#414]: https://github.com/netresearch/go-cron/pull/414
[PR#415]: https://github.com/netresearch/go-cron/pull/415
[PR#416]: https://github.com/netresearch/go-cron/pull/416
[PR#417]: https://github.com/netresearch/go-cron/pull/417
[PR#418]: https://github.com/netresearch/go-cron/pull/418
[PR#422]: https://github.com/netresearch/go-cron/pull/422
[PR#423]: https://github.com/netresearch/go-cron/pull/423
[PR#424]: https://github.com/netresearch/go-cron/pull/424
[PR#425]: https://github.com/netresearch/go-cron/pull/425
[PR#430]: https://github.com/netresearch/go-cron/pull/430
[PR#432]: https://github.com/netresearch/go-cron/pull/432
[0.16.1]: https://github.com/netresearch/go-cron/compare/v0.16.0...v0.16.1
[PR#404]: https://github.com/netresearch/go-cron/pull/404
[PR#405]: https://github.com/netresearch/go-cron/pull/405
[PR#406]: https://github.com/netresearch/go-cron/pull/406
[PR#409]: https://github.com/netresearch/go-cron/pull/409
[PR#410]: https://github.com/netresearch/go-cron/pull/410
[PR#411]: https://github.com/netresearch/go-cron/pull/411
[PR#412]: https://github.com/netresearch/go-cron/pull/412
[0.16.0]: https://github.com/netresearch/go-cron/compare/v0.15.1...v0.16.0
[PR#402]: https://github.com/netresearch/go-cron/pull/402
[PR#399]: https://github.com/netresearch/go-cron/pull/399
[PR#393]: https://github.com/netresearch/go-cron/pull/393
[@manu52697]: https://github.com/manu52697
[0.15.1]: https://github.com/netresearch/go-cron/compare/v0.15.0...v0.15.1
[0.15.0]: https://github.com/netresearch/go-cron/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/netresearch/go-cron/compare/v0.13.4...v0.14.0
[0.13.4]: https://github.com/netresearch/go-cron/compare/v0.13.1...v0.13.4
[0.13.1]: https://github.com/netresearch/go-cron/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/netresearch/go-cron/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/netresearch/go-cron/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/netresearch/go-cron/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/netresearch/go-cron/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/netresearch/go-cron/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/netresearch/go-cron/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/netresearch/go-cron/compare/v0.7.1...v0.8.0
[0.7.1]: https://github.com/netresearch/go-cron/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/netresearch/go-cron/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/netresearch/go-cron/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/netresearch/go-cron/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/netresearch/go-cron/releases/tag/v0.5.0
