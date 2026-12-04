# go-cron API Reference

> Complete API documentation for all exported types, functions, and methods

## Table of Contents

- [Package cron](#package-cron)
- [Types](#types)
  - [Cron](#cron)
  - [Entry](#entry)
  - [EntryID](#entryid)
  - [Option](#option)
  - [JobOption](#joboption)
  - [Schedule](#schedule)
  - [ScheduleWithPrev](#schedulewithprev)
  - [SpecSchedule](#specschedule)
  - [ConstantDelaySchedule](#constantdelayschedule)
  - [UnionSchedule](#unionschedule)
  - [AlignedSchedule](#alignedschedule)
  - [Parser](#parser)
  - [ParseOption](#parseoption)
  - [DescribeOption](#describeoption)
  - [Chain](#chain)
  - [JobWrapper](#jobwrapper)
  - [Job](#job)
  - [FuncJob](#funcjob)
  - [JobWithContext](#jobwithcontext)
  - [FuncJobWithContext](#funcjobwithcontext)
  - [ErrorJob](#errorjob)
  - [FuncErrorJob](#funcerrorjob)
  - [NamedJob](#namedjob)
  - [MissedPolicy](#missedpolicy)
  - [TriggerCondition](#triggercondition)
  - [JobResult](#jobresult)
  - [Dependency](#dependency)
  - [WorkflowExecution](#workflowexecution)
  - [Workflow](#workflow)
  - [ObservabilityHooks](#observabilityhooks)
  - [SpecAnalysis](#specanalysis)
  - [ValidationError](#validationerror)
  - [PanicError](#panicerror)
  - [Logger](#logger)
  - [Clock](#clock)
  - [Timer](#timer)
  - [FakeClock](#fakeclock)
  - [RealClock](#realclock)
- [Functions](#functions)
- [Constants](#constants)
- [Errors](#errors)

---

## Package cron

```go
import "github.com/netresearch/go-cron"
```

Package cron implements a cron spec parser and job runner.

---

## Types

### Cron

```go
type Cron struct {
    // contains filtered or unexported fields
}
```

Cron keeps track of any number of entries, invoking the associated func as
specified by the schedule. It may be started, stopped, and the entries may
be inspected while running.

Entries are stored in a min-heap ordered by next execution time, providing
O(log n) insertion/removal and O(1) access to the next entry to run.

#### func New

```go
func New(opts ...Option) *Cron
```

New returns a new Cron job runner, modified by the given options.

**Default Settings:**
- **Time Zone**: `time.Local`
- **Parser**: Standard 5-field cron (minute, hour, dom, month, dow)
- **Chain**: Recovers panics and logs to stderr
- **Clock**: `RealClock{}` (real system time)

**Example:**
```go
c := cron.New()
c := cron.New(cron.WithSeconds())
c := cron.New(cron.WithLocation(time.UTC))
```

#### func (*Cron) AddFunc

```go
func (c *Cron) AddFunc(spec string, cmd func()) (EntryID, error)
```

AddFunc adds a func to the Cron to be run on the given schedule.
The spec is parsed using the time zone of this Cron instance as the default.
An opaque ID is returned that can be used to later remove it.

**Example:**
```go
id, err := c.AddFunc("30 * * * *", func() {
    fmt.Println("Every hour on the half hour")
})
```

#### func (*Cron) AddJob

```go
func (c *Cron) AddJob(spec string, cmd Job) (EntryID, error)
```

AddJob adds a Job to the Cron to be run on the given schedule.
The spec is parsed using the time zone of this Cron instance as the default.
An opaque ID is returned that can be used to later remove it.

**Example:**
```go
type MyJob struct{}
func (j MyJob) Run() { fmt.Println("Running") }

id, err := c.AddJob("@hourly", MyJob{})
```

#### func (*Cron) Schedule

```go
func (c *Cron) Schedule(schedule Schedule, cmd Job) EntryID
```

Schedule adds a Job to the Cron to be run on the given schedule.
The job is wrapped with the configured Chain.

**Example:**
```go
id := c.Schedule(cron.Every(time.Hour), cron.FuncJob(func() {
    fmt.Println("Every hour")
}))
```

#### func (*Cron) UpdateJob

```go
func (c *Cron) UpdateJob(id EntryID, spec string) error
```

UpdateJob updates the schedule of an existing entry, parsing the provided cron spec.
Returns `ErrEntryNotFound` if the entry does not exist.
Returns a parse error if the spec is invalid for the configured parser.

If the scheduler is running, the update is applied safely via the run loop and takes
effect immediately for next-run computation. If stopped, the schedule is updated
directly in place.

**Example:**
```go
id, _ := c.AddFunc("0 9 * * *", dailyReport)
// Change to run at 10:30 every day
if err := c.UpdateJob(id, "30 10 * * *"); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpdateJobByName

```go
func (c *Cron) UpdateJobByName(name, spec string) error
```

UpdateJobByName updates the schedule of an existing entry identified by its name,
parsing the provided cron spec.
Returns `ErrEntryNotFound` if the entry does not exist.
Returns a parse error if the spec is invalid for the configured parser.

If the scheduler is running, the actual update is delegated to `UpdateSchedule`
which routes through the run loop safely.

**Example:**
```go
c.AddFunc("0 9 * * *", dailyReport, cron.WithName("daily-report"))
// Change to run at 10:30 every day
if err := c.UpdateJobByName("daily-report", "30 10 * * *"); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpdateSchedule

```go
func (c *Cron) UpdateSchedule(id EntryID, schedule Schedule) error
```

UpdateSchedule updates the schedule of an existing entry.
Returns `ErrEntryNotFound` if the entry does not exist.
If the scheduler is running, the entry is re-positioned in the heap according to
its new `Next` time; if stopped, the new schedule will apply when started.

Notes:
- Preserves `WrappedJob`, `Job`, name, tags, and missed-run settings
- Recomputes `Next` from `clock.Now()`; `Prev` is unchanged

**Example:**
```go
id, _ := c.AddFunc("0 9 * * *", dailyReport)
// Change to run at 10:30 every day
schedule, _ := cron.ParseStandard("30 10 * * *")
if err := c.UpdateSchedule(id, schedule); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpdateScheduleByName

```go
func (c *Cron) UpdateScheduleByName(name string, schedule Schedule) error
```

UpdateScheduleByName updates the Schedule of an existing entry identified by its name.
Returns `ErrEntryNotFound` if the entry does not exist.

Lookup is O(1) via the internal name index. If the scheduler is running,
the actual update is delegated to `UpdateSchedule` which routes through the
run loop safely.

**Example:**
```go
c.AddFunc("0 9 * * *", dailyReport, cron.WithName("daily-report"))
// Change to run at 10:30 every day
schedule, _ := cron.ParseStandard("30 10 * * *")
if err := c.UpdateScheduleByName("daily-report", schedule); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpdateEntry

```go
func (c *Cron) UpdateEntry(id EntryID, schedule Schedule, job Job) error
```

UpdateEntry atomically replaces both the Schedule and the Job of an existing entry.
The new job is re-wrapped through the configured Chain, so middleware (Recover,
SkipIfStillRunning, etc.) is applied to the replacement job.

When the job is replaced, the old entry's per-entry context is canceled (signaling
any running `JobWithContext` to stop), and a fresh context is created for the new job.
This eliminates the need for callers to manage their own `context.WithCancel` per
reschedule.

Returns `ErrEntryNotFound` if the entry does not exist.
Returns `ErrNilJob` if job is nil (use `UpdateSchedule` to update only the schedule).

Concurrency semantics are the same as `UpdateSchedule`.

**Example:**
```go
id, _ := c.AddFunc("0 9 * * *", dailyReport)
// Replace both schedule and job atomically
// The old job's context is automatically canceled.
if err := c.UpdateEntry(id, cron.Every(5*time.Second), cron.FuncJob(func() {
    doWork()
})); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpdateEntryByName

```go
func (c *Cron) UpdateEntryByName(name string, schedule Schedule, job Job) error
```

UpdateEntryByName atomically replaces both the Schedule and the Job of an existing
entry identified by its Name. Lookup is O(1) via the internal name index.
Delegates to `UpdateEntry` for the actual update.

Returns `ErrEntryNotFound` if the entry does not exist.
Returns `ErrNilJob` if job is nil.

**Example:**
```go
c.AddFunc("0 9 * * *", dailyReport, cron.WithName("daily-report"))
// Replace both schedule and job by name
if err := c.UpdateEntryByName("daily-report", cron.Every(5*time.Second), newJob); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpdateEntryJob

```go
func (c *Cron) UpdateEntryJob(id EntryID, spec string, job Job) error
```

UpdateEntryJob parses spec with the Cron's configured parser, then atomically
replaces both schedule and job. This eliminates the need for callers to construct
their own parser matching the Cron's configuration.

Returns a parse error if spec is invalid for the configured parser.
Returns `ErrEntryNotFound` if the entry does not exist.
Returns `ErrNilJob` if job is nil.

**Example:**
```go
id, _ := c.AddFunc("0 9 * * *", dailyReport)
// Update both schedule and job using a spec string
if err := c.UpdateEntryJob(id, "@every 5m", newJob); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpdateEntryJobByName

```go
func (c *Cron) UpdateEntryJobByName(name, spec string, job Job) error
```

UpdateEntryJobByName is the name-based variant of `UpdateEntryJob`.
Parses spec with the Cron's configured parser, then atomically replaces both
schedule and job of the entry identified by name.

Returns a parse error if spec is invalid for the configured parser.
Returns `ErrEntryNotFound` if the entry does not exist.
Returns `ErrNilJob` if job is nil.

**Example:**
```go
c.AddFunc("0 9 * * *", dailyReport, cron.WithName("daily-report"))
// Update both schedule and job by name using a spec string
if err := c.UpdateEntryJobByName("daily-report", "@every 5m", newJob); err != nil {
    log.Println("update failed:", err)
}
```

#### func (*Cron) UpsertJob

```go
func (c *Cron) UpsertJob(spec string, cmd Job, opts ...JobOption) (EntryID, error)
```

UpsertJob creates or updates a named job entry. If an entry with the given
name already exists, its schedule and job are atomically replaced via
`UpdateEntry`. If no entry exists, a new one is created via `ScheduleJob`.

On an update, the options passed are applied to the existing entry in the same
step, as on a create. A field whose option is not passed keeps its value: an
update with only `WithName` leaves the tags, priority, `Prev` and paused state
as they are. An option takes effect where the scheduler reads it:
`WithRunImmediately` runs the job once more as soon as the scheduler is running,
`WithPaused` pauses the entry, and `WithMissedPolicy` and `WithPrev` matter for
the catch-up when the scheduler starts.

A `WithName` option is required. Returns `ErrNameRequired` if no name is provided.

This eliminates the common "try update, fallback to add" boilerplate:

**Example:**
```go
// Before (manual upsert):
if err := c.UpdateEntryJobByName(name, spec, job); errors.Is(err, cron.ErrEntryNotFound) {
    c.AddJob(spec, job, cron.WithName(name))
}

// After:
id, err := c.UpsertJob(spec, job, cron.WithName(name))
```

#### func (*Cron) DrainAndUpsertJob

```go
func (c *Cron) DrainAndUpsertJob(spec string, cmd Job, opts ...JobOption) (EntryID, error)
```

DrainAndUpsertJob is the windowless variant of `UpsertJob`. For an existing
named entry it pauses the entry, waits for any in-flight invocation to finish,
replaces the schedule and job, then restores the entry's prior paused state.
Pausing before the drain guarantees the old schedule cannot fire again between
the wait and the replacement — closing the gap present in the two-step
`WaitForJobByName` + `UpsertJob` sequence. If no entry with the given name
exists it creates one (no stale schedule ⇒ no window). Same options and errors
as `UpsertJob`; a `WithName` option is required. The entry stays paused after
the update if it was paused before the call or if the options include
`WithPaused`.

It blocks for as long as the in-flight invocation runs but holds no cron lock
while draining, so it never blocks the run loop or other mutators. It is not
atomic against other concurrent mutators of the same entry (`Remove`, `Resume`,
`Trigger`); those are handled gracefully but fall outside the no-stale-fire
guarantee. See [ADR-022](adr/ADR-022-drain-and-upsert.md).

**Example:**
```go
// Graceful, windowless reschedule in one call:
id, err := c.DrainAndUpsertJob(newSpec, newJob, cron.WithName("my-job"))
```

#### func (*Cron) WaitForJob

```go
func (c *Cron) WaitForJob(id EntryID)
```

WaitForJob blocks until all currently-running invocations of the given entry
complete. Returns immediately if the entry is not currently running or does not
exist.

This enables graceful job replacement — wait for the current execution to finish
before replacing the job:

```go
cr.WaitForJob(id)
cr.UpsertJob(newSpec, newJob, cron.WithName("my-job"))
```

#### func (*Cron) WaitForJobByName

```go
func (c *Cron) WaitForJobByName(name string)
```

WaitForJobByName is the named variant of WaitForJob. Blocks until all
currently-running invocations of the named entry complete. Returns immediately
if the entry is not currently running or no entry has the given name.

```go
cr.WaitForJobByName("my-job")
cr.UpsertJob(newSpec, newJob, cron.WithName("my-job"))
```

> **Note:** the two calls above are not atomic — the old schedule can fire once
> between them. Use [`DrainAndUpsertJob`](#func-cron-drainandupsertjob) for a
> windowless reschedule.

#### func (*Cron) IsJobRunning

```go
func (c *Cron) IsJobRunning(id EntryID) bool
```

IsJobRunning reports whether the entry with the given ID has any invocations
currently in flight. Returns false for non-existent entries.

#### func (*Cron) IsJobRunningByName

```go
func (c *Cron) IsJobRunningByName(name string) bool
```

IsJobRunningByName reports whether the named entry has any invocations currently
in flight. Returns false if no entry has the given name.

```go
if cr.IsJobRunningByName("my-job") {
    cr.WaitForJobByName("my-job")
}
cr.UpsertJob(newSpec, newJob, cron.WithName("my-job"))
```

#### func (*Cron) PauseEntry

```go
func (c *Cron) PauseEntry(id EntryID) error
```

PauseEntry temporarily suspends execution of the entry with the given ID.
While paused, the entry remains registered and its schedule advances, but
execution is skipped. Use `ResumeEntry` to re-enable execution.

Pausing an already-paused entry is a no-op (returns nil).
Returns `ErrEntryNotFound` if no entry with the given ID exists.

**Example:**
```go
id, _ := c.AddFunc("@every 5m", syncData, cron.WithName("sync"))
c.Start()

// Pause during maintenance
if err := c.PauseEntry(id); err != nil {
    log.Println("pause failed:", err)
}
```

#### func (*Cron) PauseEntryByName

```go
func (c *Cron) PauseEntryByName(name string) error
```

PauseEntryByName temporarily suspends the entry identified by its Name.
Lookup is O(1) via the internal name index.
Returns `ErrEntryNotFound` if no entry with the given name exists.

**Example:**
```go
c.AddFunc("@every 5m", syncData, cron.WithName("sync"))
c.PauseEntryByName("sync")
```

#### func (*Cron) ResumeEntry

```go
func (c *Cron) ResumeEntry(id EntryID) error
```

ResumeEntry re-enables execution of a previously paused entry. The entry's
schedule is preserved; it will execute at its next scheduled time.

Resuming an already-active entry is a no-op (returns nil).
Returns `ErrEntryNotFound` if no entry with the given ID exists.

**Example:**
```go
// Resume after maintenance
if err := c.ResumeEntry(id); err != nil {
    log.Println("resume failed:", err)
}
```

#### func (*Cron) ResumeEntryByName

```go
func (c *Cron) ResumeEntryByName(name string) error
```

ResumeEntryByName re-enables execution of a previously paused entry
identified by its Name. Lookup is O(1) via the internal name index.
Returns `ErrEntryNotFound` if no entry with the given name exists.

**Example:**
```go
c.ResumeEntryByName("sync")
```

#### func (*Cron) IsEntryPaused

```go
func (c *Cron) IsEntryPaused(id EntryID) bool
```

IsEntryPaused reports whether the entry with the given ID is currently paused.
Returns false if the entry does not exist.

#### func (*Cron) IsEntryPausedByName

```go
func (c *Cron) IsEntryPausedByName(name string) bool
```

IsEntryPausedByName reports whether the named entry is currently paused.
Returns false if no entry has the given name.

**Example:**
```go
if c.IsEntryPausedByName("sync") {
    fmt.Println("sync job is paused")
}
```

#### func (*Cron) AddDependency

```go
func (c *Cron) AddDependency(child, parent EntryID, condition TriggerCondition) error
```

AddDependency adds a dependency edge: child waits for parent with the given
condition. When the parent job completes, the child is triggered if the condition
matches the parent's `JobResult`.

The operation is idempotent: adding an identical edge is a no-op.
Returns `ErrEntryNotFound` if either entry does not exist.
Returns `ErrInvalidCondition` if the condition is not valid.
Returns `ErrCycleDetected` if the edge would create a cycle.

**Example:**
```go
a, _ := c.AddFunc("0 2 * * *", extract, cron.WithName("extract"))
b, _ := c.AddFunc("@triggered", transform, cron.WithName("transform"))
if err := c.AddDependency(b, a, cron.OnSuccess); err != nil {
    log.Fatal(err)
}
```

#### func (*Cron) AddDependencyByName

```go
func (c *Cron) AddDependencyByName(child, parent string, condition TriggerCondition) error
```

AddDependencyByName is the name-based variant of `AddDependency`.
Returns `ErrEntryNotFound` if either name does not exist.

**Example:**
```go
c.AddDependencyByName("transform", "extract", cron.OnSuccess)
```

#### func (*Cron) RemoveDependency

```go
func (c *Cron) RemoveDependency(child, parent EntryID) error
```

RemoveDependency removes a dependency edge between child and parent.

#### func (*Cron) RemoveDependencyByName

```go
func (c *Cron) RemoveDependencyByName(child, parent string) error
```

RemoveDependencyByName is the name-based variant of `RemoveDependency`.
Returns `ErrEntryNotFound` if either name does not exist.

#### func (*Cron) Dependencies

```go
func (c *Cron) Dependencies(id EntryID) []Dependency
```

Dependencies returns a copy of the dependency edges for an entry.
Returns nil if the entry has no dependencies.

#### func (*Cron) DependenciesByName

```go
func (c *Cron) DependenciesByName(name string) []Dependency
```

DependenciesByName is the name-based variant of `Dependencies`.
Returns nil if no entry has the given name or the entry has no dependencies.

#### func (*Cron) AddWorkflow

```go
func (c *Cron) AddWorkflow(w *Workflow) error
```

AddWorkflow validates and registers all steps of a Workflow atomically.
It parses all specs, checks for duplicate names, validates the DAG structure
(no cycles, at most one final step, all After references exist), and then
registers all entries and wires dependency edges. On any failure,
already-registered entries are rolled back.

**Failure model:** The workflow engine detects job failure via panics. Since
`Job.Run()` has no return value, steps that need to signal errors should use
`FuncErrorJob` (which converts errors to panics) or wrappers like `RetryOnError`
/ `RetryWithBackoff`. The `Recover` wrapper is workflow-aware and re-panics in
workflow context so failures propagate correctly.

Returns:
- `ErrEmptyWorkflow` if the workflow has no steps
- `ErrMultipleFinalSteps` if more than one step is marked Final
- `ErrUnknownStep` if a step references an unknown parent via After
- `ErrCycleDetected` if the step dependencies form a cycle
- `ErrDuplicateName` if a step name conflicts with an existing entry
- Parse errors if any spec is invalid for the configured parser

**Example:**
```go
wf := cron.NewWorkflow("etl-pipeline")
wf.StepFunc("extract", "0 2 * * *", extractData)
wf.StepFunc("transform", "@triggered", transformData).
    After("extract", cron.OnSuccess)
wf.StepFunc("load", "@triggered", loadData).
    After("transform", cron.OnSuccess)
wf.StepFunc("cleanup", "@triggered", cleanup).Final()

if err := c.AddWorkflow(wf); err != nil {
    log.Fatal(err)
}
```

#### func (*Cron) WorkflowStatus

```go
func (c *Cron) WorkflowStatus(executionID string) *WorkflowExecution
```

WorkflowStatus returns the execution state for the given workflow execution ID.
It searches active executions first, then completed executions (retained up to
the `WithWorkflowRetention` limit). Returns nil if no execution with the given
ID exists.

**Example:**
```go
status := c.WorkflowStatus(execID)
if status != nil && status.IsComplete() {
    fmt.Println("Workflow finished at", status.StartTime)
}
```

#### func (*Cron) ActiveWorkflows

```go
func (c *Cron) ActiveWorkflows() []WorkflowExecution
```

ActiveWorkflows returns copies of all in-progress workflow executions.
Returns an empty slice if no workflows are currently executing.

**Example:**
```go
for _, wf := range c.ActiveWorkflows() {
    fmt.Printf("Workflow %s started at %v\n", wf.ID, wf.StartTime)
}
```

#### func (*Cron) TriggerEntry

```go
func (c *Cron) TriggerEntry(id EntryID) error
```

TriggerEntry immediately executes the entry with the given ID, regardless
of its schedule. The entry's middleware chain (Recover, SkipIfStillRunning,
etc.) is applied as usual. This works on both triggered (`@triggered`) and
regularly scheduled entries — providing a "run now" capability for any entry.

The scheduler must be running; returns `ErrNotRunning` otherwise.
Returns `ErrEntryPaused` if the entry is paused.
Returns `ErrEntryNotFound` if no entry with the given ID exists.

**Example:**
```go
id, _ := c.AddFunc("@triggered", deploy, cron.WithName("deploy"))
c.Start()
c.TriggerEntry(id) // Run on demand
```

#### func (*Cron) TriggerEntryByName

```go
func (c *Cron) TriggerEntryByName(name string) error
```

TriggerEntryByName immediately executes the entry identified by its Name.
Lookup is O(1) via the internal name index.

Returns `ErrNotRunning` if the scheduler is not running.
Returns `ErrEntryPaused` if the entry is paused.
Returns `ErrEntryNotFound` if no entry with the given name exists.

**Example:**
```go
c.AddFunc("@triggered", deploy, cron.WithName("deploy"))
c.Start()
c.TriggerEntryByName("deploy")
```

#### func (*Cron) TriggerEntryWithInfo

```go
func (c *Cron) TriggerEntryWithInfo(id EntryID, info RunInfo) error
func (c *Cron) TriggerEntryWithInfoByName(name string, info RunInfo) error
```

TriggerEntryWithInfo immediately executes the entry, like `TriggerEntry`, but
the invocation carries the given `RunInfo` instead of `TriggerManual` and the
current time: `RunInfoFromContext` and the `OnJobStart` hook report
`info.ScheduledTime` and `info.Trigger`. A caller that keeps its own schedule
state uses it to start a run for a time it decided on, such as a catch-up for a
fire missed while the process was down, and to recognize that run when it
arrives. A zero `ScheduledTime` means the current time.

Returns `ErrInvalidRunInfo` if `info.Trigger` is not a valid `TriggerKind`, and
otherwise the errors of `TriggerEntry` / `TriggerEntryByName`.

**Example:**
```go
missed := time.Date(2026, 10, 25, 2, 0, 0, 0, time.UTC)
err := c.TriggerEntryWithInfoByName("nightly",
    cron.RunInfo{ScheduledTime: missed, Trigger: cron.TriggerCatchUp})
```

#### func (*Cron) ScheduleJob

```go
func (c *Cron) ScheduleJob(schedule Schedule, cmd Job, opts ...JobOption) (EntryID, error)
```

ScheduleJob adds a Job to the Cron to be run on the given schedule.
The job is wrapped with the configured Chain. Unlike `Schedule`, returns an error
instead of silently logging on failure, and supports `JobOption` arguments.

Returns `ErrMaxEntriesReached` if the maximum entry limit has been reached.
Returns `ErrDuplicateName` if a name is provided and already exists.

#### func (*Cron) AddOnceFunc

```go
func (c *Cron) AddOnceFunc(spec string, cmd func(), opts ...JobOption) (EntryID, error)
```

AddOnceFunc adds a func to run once on the given schedule, then automatically
remove itself. Convenience wrapper combining `AddFunc` with `WithRunOnce()`.

#### func (*Cron) AddOnceJob

```go
func (c *Cron) AddOnceJob(spec string, cmd Job, opts ...JobOption) (EntryID, error)
```

AddOnceJob adds a Job to run once on the given schedule, then automatically
remove itself. Convenience wrapper combining `AddJob` with `WithRunOnce()`.

#### func (*Cron) ScheduleOnceJob

```go
func (c *Cron) ScheduleOnceJob(schedule Schedule, cmd Job, opts ...JobOption) (EntryID, error)
```

ScheduleOnceJob adds a Job to run once on the given schedule, then automatically
remove itself. Convenience wrapper combining `ScheduleJob` with `WithRunOnce()`.

#### func (*Cron) ValidateSpec

```go
func (c *Cron) ValidateSpec(spec string) error
```

ValidateSpec validates a cron expression using this Cron instance's configured
parser. Returns nil if valid, or an error describing the problem. Useful for
pre-validating user input when the Cron uses a custom parser.

**Example:**
```go
c := cron.New(cron.WithSeconds())
if err := c.ValidateSpec("0 30 * * * *"); err != nil {
    return fmt.Errorf("invalid cron expression: %w", err)
}
```

#### func (*Cron) Entries

```go
func (c *Cron) Entries() []Entry
```

Entries returns a snapshot of the cron entries, sorted by next execution time.
Each returned Entry is a struct copy with its `Tags` slice cloned, so mutating
the returned tags does not affect internal scheduler state. Other reference-typed
fields (e.g., `Schedule`, `Job`) are shallow-copied.

#### func (*Cron) Entry

```go
func (c *Cron) Entry(id EntryID) Entry
```

Entry returns a snapshot of the given entry, or a zero Entry if not found.
This operation is O(1) using the internal index map. The returned Entry is a
struct copy with its `Tags` slice cloned, so mutating the returned tags does
not affect internal scheduler state.

#### func (*Cron) EntryByName

```go
func (c *Cron) EntryByName(name string) Entry
```

EntryByName returns a snapshot of the entry with the given name,
or an invalid Entry (`Entry.Valid() == false`) if not found.
This operation is O(1) using the internal name index. The returned Entry is a
struct copy with its `Tags` slice cloned, so mutating the returned tags does
not affect internal scheduler state.

**Example:**
```go
c.AddFunc("0 9 * * *", job, cron.WithName("daily-report"))
entry := c.EntryByName("daily-report")
if entry.Valid() {
    fmt.Println("Next run:", entry.Next)
}
```

#### func (*Cron) EntriesByTag

```go
func (c *Cron) EntriesByTag(tag string) []Entry
```

EntriesByTag returns snapshots of all entries that have the given tag.
Returns an empty slice if no entries match.

**Example:**
```go
c.AddFunc("0 9 * * *", job1, cron.WithTags("reports"))
c.AddFunc("0 * * * *", job2, cron.WithTags("reports"))
entries := c.EntriesByTag("reports") // Returns both entries
```

#### func (*Cron) Remove

```go
func (c *Cron) Remove(id EntryID)
```

Remove an entry from being run in the future. Cancels the entry's per-entry context.

#### func (*Cron) RemoveByName

```go
func (c *Cron) RemoveByName(name string) bool
```

RemoveByName removes the entry with the given name.
Returns true if an entry was removed, false if no entry had that name.

`RemoveByName` does not wait for a running invocation, and `WaitForJobByName`
cannot wait afterwards: the removal deletes the name, so the lookup finds
nothing and returns at once. Use `RemoveByNameAndWait` to remove and wait.

#### func (*Cron) RemoveAndWait

```go
func (c *Cron) RemoveAndWait(ctx context.Context, id EntryID) error
```

RemoveAndWait removes the entry with the given ID and blocks until every
invocation of it that was in flight at the removal has returned, or until `ctx`
is done. The removal cancels the entry's per-entry context, so a
`JobWithContext` can stop early. The job tracker is taken in the same run-loop
step that removes the entry, so no invocation can start unseen in between. The
wait itself holds no lock and does not block the run loop.

Returns `ErrEntryNotFound` if no entry has the given ID, `ctx.Err()` if `ctx` is
done before the invocations have returned (the entry is removed either way), and
`nil` otherwise. See [ADR-024](adr/ADR-024-remove-and-wait.md).

`ErrEntryNotFound` does not mean that nothing runs. A run-once entry leaves the
schedule when it is dispatched, and an entry removed with `Remove` is gone too,
while an invocation of either can still be running; neither can be waited for.

**Example:**
```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()
if err := c.RemoveAndWait(ctx, id); errors.Is(err, context.DeadlineExceeded) {
    log.Print("the removed job is still running")
}
```

#### func (*Cron) RemoveByNameAndWait

```go
func (c *Cron) RemoveByNameAndWait(ctx context.Context, name string) error
```

RemoveByNameAndWait is the named variant of `RemoveAndWait`. Returns
`ErrEntryNotFound` if no entry has the given name.

#### func (*Cron) RemoveByTag

```go
func (c *Cron) RemoveByTag(tag string) int
```

RemoveByTag removes all entries that have the given tag.
Returns the number of entries removed.

#### func (*Cron) IsRunning

```go
func (c *Cron) IsRunning() bool
```

IsRunning returns true if the cron scheduler is currently running.

#### func (*Cron) Start

```go
func (c *Cron) Start()
```

Start the cron scheduler in its own goroutine, or no-op if already started.
After a stop, both `Start()` and `Run()` give retained entries fresh job
contexts derived from the configured parent context. Parent values, deadlines,
and cancellation still apply. Jobs still finishing from the previous run keep
their original, canceled contexts.

#### func (*Cron) Run

```go
func (c *Cron) Run()
```

Run the cron scheduler in the current goroutine (blocking), or no-op if already running.

#### func (*Cron) Stop

```go
func (c *Cron) Stop() context.Context
```

Stop stops scheduling and cancels the current run's job contexts. The returned
context is done once all jobs from that run have returned. You can restart the
scheduler before then. Jobs started by the new run do not extend the earlier
stop's wait.

**Example:**
```go
ctx := c.Stop()
<-ctx.Done() // Wait for jobs from the stopped run to finish
```

#### func (*Cron) StopAndWait

```go
func (c *Cron) StopAndWait()
```

StopAndWait stops the cron scheduler and blocks until all running jobs complete.
Equivalent to `<-c.Stop().Done()`.

#### func (*Cron) StopWithTimeout

```go
func (c *Cron) StopWithTimeout(timeout time.Duration) bool
```

StopWithTimeout stops the cron scheduler and waits for running jobs to complete
with a timeout. Returns true if all jobs completed within the timeout, false if
the timeout was reached. A timeout of zero or negative waits indefinitely.

**Example:**
```go
if !c.StopWithTimeout(30 * time.Second) {
    log.Println("Warning: some jobs did not complete within 30s")
}
```

#### func (*Cron) Location

```go
func (c *Cron) Location() *time.Location
```

Location gets the time zone location.

---

### Entry

```go
type Entry struct {
    ID                EntryID       // Cron-assigned unique identifier
    Schedule          Schedule      // Schedule for this entry
    Next              time.Time     // Next activation time (zero if not started)
    Prev              time.Time     // Last run time (zero if never run)
    WrappedJob        Job           // Job with chain wrappers applied
    Job               Job           // Original job as submitted
    Name              string        // Optional name for the entry
    Tags              []string      // Optional tags for categorizing entries
    MissedPolicy      MissedPolicy  // Policy for handling missed executions
    MissedGracePeriod time.Duration // Maximum age for catch-up runs
    Paused            bool          // Whether this entry is paused
    Triggered         bool          // Whether this entry uses a triggered schedule
    Priority          int           // Optional tiebreaker for entries due at the same time (higher starts first)
}
```

Entry consists of a schedule and the func to execute on that schedule.

**Per-entry context:** Each entry has its own `context.Context` derived from the
Cron's base context. Jobs implementing `JobWithContext` receive this per-entry
context, enabling fine-grained cancellation:
- **Remove/RemoveByName**: cancels the removed entry's context
- **UpdateEntry** (with new job): cancels the old context, creates a fresh one
- **UpdateSchedule** (schedule-only): does NOT cancel the context
- **Stop()**: cancels the base context, which cascades to all entry contexts

#### func (Entry) Valid

```go
func (e Entry) Valid() bool
```

Valid returns true if this is not the zero entry.

#### func (Entry) Run

```go
func (e Entry) Run()
```

Run executes the entry's job through the configured chain wrappers.
Use this instead of `Entry.Job.Run()` when chain behavior is needed.

---

### EntryID

```go
type EntryID uint64
```

EntryID identifies an entry within a Cron instance.
Using uint64 prevents overflow and ID collisions on all platforms.

---

### MissedPolicy

```go
type MissedPolicy int

const (
    MissedSkip    MissedPolicy = iota // Do not catch up on missed executions (default)
    MissedRunOnce                      // Run once for the most recent missed execution
    MissedRunAll                       // Run for every missed execution (capped at 100)
)
```

MissedPolicy defines how to handle jobs that were scheduled to run while the
scheduler was not running (e.g., application restart).

**Important:** This feature requires the user to provide the last run time via
`WithPrev()`. The scheduler does NOT persist state - users are responsible for
storing and loading last run times from their own persistence layer.

**Policies:**
- `MissedSkip`: Default behavior. No catch-up runs occur.
- `MissedRunOnce`: Run the job once immediately for the most recent missed time.
- `MissedRunAll`: Run the job for every missed execution (up to 100 runs for safety).

**Example:**
```go
// Load last run time from your database
lastRun := loadFromDatabase("daily-report")

c.AddFunc("0 9 * * *", dailyReport,
    cron.WithPrev(lastRun),                      // When it last ran
    cron.WithMissedPolicy(cron.MissedRunOnce),   // Run once if missed
    cron.WithMissedGracePeriod(2*time.Hour),     // Only if within 2 hours
)
```

See [PERSISTENCE_GUIDE.md](PERSISTENCE_GUIDE.md) for complete integration patterns.

---

### JobOption

```go
type JobOption func(*Entry)
```

JobOption represents a modification to a specific job entry.
Job options are passed to `AddFunc`, `AddJob`, or `Schedule` methods.

#### func WithName

```go
func WithName(name string) JobOption
```

WithName sets a name for the job entry. Named jobs can be looked up via
`EntryByName()` and filtered via `EntriesByTag()`.

**Example:**
```go
c.AddFunc("0 9 * * *", dailyReport, cron.WithName("daily-report"))
entry := c.EntryByName("daily-report")
```

#### func WithPrev

```go
func WithPrev(t time.Time) JobOption
```

WithPrev sets the last execution time for the job entry. This is used to
calculate missed executions when combined with `WithMissedPolicy()`.
Only the instant counts: catch-up times are computed in the cron location (or
the spec's `TZ=`), so a last run time restored in UTC works as well.

**Example:**
```go
lastRun := loadFromDatabase("my-job")
c.AddFunc("0 * * * *", myJob,
    cron.WithPrev(lastRun),
    cron.WithMissedPolicy(cron.MissedRunOnce),
)
```

#### func WithMissedPolicy

```go
func WithMissedPolicy(policy MissedPolicy) JobOption
```

WithMissedPolicy sets the policy for handling missed job executions.
See `MissedPolicy` for available options.

#### func WithMissedGracePeriod

```go
func WithMissedGracePeriod(d time.Duration) JobOption
```

WithMissedGracePeriod sets the maximum age for missed executions to be
caught up. Missed runs older than this duration are skipped even with
`MissedRunAll` policy.

**Example:**
```go
// Only catch up on missed runs from the last hour
c.AddFunc("*/5 * * * *", job,
    cron.WithPrev(lastRun),
    cron.WithMissedPolicy(cron.MissedRunAll),
    cron.WithMissedGracePeriod(time.Hour),
)
```

#### func WithTags

```go
func WithTags(tags ...string) JobOption
```

WithTags sets tags for categorizing the job entry. Multiple entries can
share the same tags, enabling group operations.

**Example:**
```go
c.AddFunc("* * * * *", job1, cron.WithTags("reports", "daily"))
c.AddFunc("0 * * * *", job2, cron.WithTags("reports", "hourly"))
entries := c.EntriesByTag("reports")
```

---

### Option

```go
type Option func(*Cron)
```

Option represents a modification to the default behavior of a Cron.

#### func WithLocation

```go
func WithLocation(loc *time.Location) Option
```

WithLocation overrides the timezone of the cron instance.

#### func WithSeconds

```go
func WithSeconds() Option
```

WithSeconds overrides the parser to include a seconds field as the first field.
Its six fields are in the same order as the Quartz scheduler format; see
[CRON_SPEC_MIGRATION.md](CRON_SPEC_MIGRATION.md#quartz-and-quartznet) for the
options a Quartz spec also needs and where Quartz specs run differently.

#### func WithParser

```go
func WithParser(p ScheduleParser) Option
```

WithParser overrides the parser used for interpreting job schedules.

#### func WithChain

```go
func WithChain(wrappers ...JobWrapper) Option
```

WithChain specifies Job wrappers to apply to all jobs added to this cron.

#### func WithLogger

```go
func WithLogger(logger Logger) Option
```

WithLogger uses the provided logger.

#### func WithClock

```go
func WithClock(clock Clock) Option
```

WithClock uses the provided Clock implementation instead of RealClock.
Useful for testing time-dependent behavior without waiting.

**Example:**
```go
// For testing with FakeClock
fakeClock := cron.NewFakeClock(time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC))
c := cron.New(cron.WithClock(fakeClock))
c.Start()
fakeClock.Advance(time.Hour) // Trigger jobs deterministically

// RealClock is used by default, no need to specify unless overriding
```

#### func WithContext

```go
func WithContext(ctx context.Context) Option
```

WithContext sets the parent context from which the cron scheduler derives its
own cancelable child context (via `context.WithCancel`) for all job executions.
`Stop()` cancels only that derived child context, signaling all running
`JobWithContext` jobs to shut down; the caller-provided context is not canceled
by `Stop()`. If not specified, `context.Background()` is used as the parent.

**Example:**
```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()
c := cron.New(cron.WithContext(ctx))
```

#### func WithMaxEntries

```go
func WithMaxEntries(maxEntries int) Option
```

WithMaxEntries limits the maximum number of entries. When the limit is reached,
`AddFunc` and `AddJob` return `ErrMaxEntriesReached`. A limit of 0 means unlimited.

#### func WithObservability

```go
func WithObservability(hooks ObservabilityHooks) Option
```

WithObservability configures observability hooks for monitoring cron operations.

#### func WithSecondOptional

```go
func WithSecondOptional() Option
```

WithSecondOptional overrides the parser to accept an optional seconds field.
Expressions can have either 5 fields (standard) or 6 fields (with seconds).

#### func WithMinEveryInterval

```go
func WithMinEveryInterval(d time.Duration) Option
```

WithMinEveryInterval configures the minimum interval allowed for `@every` expressions.
Default is 1 second. Set to 0 for sub-second intervals (useful for testing).

#### func WithMaxSearchYears

```go
func WithMaxSearchYears(years int) Option
```

WithMaxSearchYears configures how far into the future schedule matching searches
before giving up. Default is 5 years.

#### func WithRunImmediately

```go
func WithRunImmediately() JobOption
```

WithRunImmediately causes the job's first run to happen as soon as the
scheduler is running, then follow the normal schedule thereafter. A job
added while the Cron is running is scheduled at registration; a job added
before Start or Run is first scheduled when the scheduler starts. The run
itself is asynchronous: AddFunc returns before the job starts, so a caller
that needs the first run finished must synchronize with the job.

#### func WithRunOnce

```go
func WithRunOnce() JobOption
```

WithRunOnce causes the job to be automatically removed after its first execution.

#### func WithPaused

```go
func WithPaused() JobOption
```

WithPaused causes the entry to be added in a paused state. Paused entries remain
registered with their schedule intact but are skipped during execution. Use
`ResumeEntry` or `ResumeEntryByName` to activate the entry later.

This is useful for pre-registering jobs that should only run after explicit
activation, maintenance windows, or feature-flagged jobs.

**Example:**
```go
id, _ := c.AddFunc("@every 5m", syncData, cron.WithPaused(), cron.WithName("sync"))
// Later, when ready:
c.ResumeEntry(id)
```

#### func WithCapacity

```go
func WithCapacity(n int) Option
```

WithCapacity pre-allocates internal data structures for the expected number
of entries. This reduces map rehashing and slice growth during bulk additions,
improving performance when adding many jobs at startup.

Pre-allocates:
- `entryIndex` map with capacity n (O(1) lookup by ID)
- `nameIndex` map with capacity n (O(1) lookup by name)
- `entries` heap slice with capacity n

For applications adding fewer than 100 jobs, the default allocation is sufficient.
Use this option when bulk-loading hundreds or thousands of jobs.

A capacity of 0 or negative has no effect (uses default allocation).

**Example:**
```go
// Expect ~1000 jobs at startup
c := cron.New(cron.WithCapacity(1000))
for _, job := range jobs {
    c.AddFunc(job.Schedule, job.Func)
}
```

#### func WithWorkflowRetention

```go
func WithWorkflowRetention(n int) Option
```

WithWorkflowRetention sets the maximum number of completed workflow executions
to retain for query via `WorkflowStatus`. Default is 100. Set to 0 for unlimited
retention (not recommended for long-running services).

**Example:**
```go
c := cron.New(cron.WithWorkflowRetention(50))
```

#### func WithPriority

```go
func WithPriority(p int) JobOption
```

WithPriority sets the Priority of the entry. Priority breaks ties when several
entries are due at the same time: the run loop starts higher-priority jobs
first. Higher is better; the default is 0.

The guarantee is limited to the order in which job goroutines are started.
Actual execution and completion order is decided by the Go scheduler, and chain
wrappers such as `Jitter` or `SkipIfStillRunning` decouple it further.

Priority is applied at add time. `UpdateEntry` and `UpdateSchedule` preserve
it; `UpsertJob` and `DrainAndUpsertJob` apply it on an update too, like every
option.

**Example:**
```go
id1, _ := c.AddFunc("0 * * * *", criticalJob, cron.WithPriority(100))
id2, _ := c.AddFunc("0 * * * *", normalJob, cron.WithPriority(50))
id3, _ := c.AddFunc("0 * * * *", lowPriorityJob, cron.WithPriority(25))
id4, _ := c.AddFunc("0 * * * *", defaultJob) // Default priority: 0.
```

---

### TriggerCondition

```go
type TriggerCondition int

const (
    OnSuccess  TriggerCondition = iota // Parent completed without panicking
    OnFailure                          // Parent panicked (use FuncErrorJob to convert errors)
    OnSkipped                          // Parent was skipped (condition not met)
    OnComplete                         // Parent resolved to any terminal state
)
```

TriggerCondition defines when a dependent job should be triggered relative to
its parent's outcome. Used with `AddDependency` and the `Workflow` builder's
`After` method.

#### func (TriggerCondition) String

```go
func (c TriggerCondition) String() string
```

String returns the human-readable name (`"OnSuccess"`, `"OnFailure"`, `"OnSkipped"`, `"OnComplete"`).

#### func (TriggerCondition) Valid

```go
func (c TriggerCondition) Valid() bool
```

Valid reports whether c is a known trigger condition.

#### func (TriggerCondition) Matches

```go
func (c TriggerCondition) Matches(result JobResult) bool
```

Matches reports whether the given parent result satisfies this condition.
`OnComplete` matches any terminal result; the others match their specific `JobResult`.

---

### JobResult

```go
type JobResult int

const (
    ResultPending JobResult = iota // Job has not yet completed
    ResultSuccess                   // Job completed without error
    ResultFailure                   // Job failed (error or panic)
    ResultSkipped                   // Job was skipped or became unreachable
    ResultCanceled                  // Scheduler stopped before it received a dispatched job's outcome
)
```

JobResult represents the outcome of a job within a workflow execution.

#### func (JobResult) String

```go
func (r JobResult) String() string
```

String returns the human-readable name (`"Pending"`, `"Success"`, `"Failure"`, `"Skipped"`, `"Canceled"`).

#### func (JobResult) IsTerminal

```go
func (r JobResult) IsTerminal() bool
```

IsTerminal reports whether the result represents a final state. Returns true for
`ResultSuccess`, `ResultFailure`, `ResultSkipped`, and `ResultCanceled`.
On shutdown the scheduler retains recorded results and skips undispatched steps.
A canceled result describes workflow tracking even if the underlying job later returns successfully.

---

### Dependency

```go
type Dependency struct {
    ParentID  EntryID
    Condition TriggerCondition
}
```

Dependency represents a directed edge in the workflow DAG. The child entry
waits for `ParentID` to resolve, then fires if `Condition` matches the parent's
`JobResult`. Returned by `Dependencies` and `DependenciesByName`.

---

### WorkflowExecution

```go
type WorkflowExecution struct {
    ID        string
    RootID    EntryID
    StartTime time.Time
    Results   map[EntryID]JobResult
}
```

WorkflowExecution tracks the state of a single workflow run. `RootID` is the
entry whose completion triggered the execution. `Results` maps each participating
entry to its current `JobResult`.

#### func (*WorkflowExecution) IsComplete

```go
func (we *WorkflowExecution) IsComplete() bool
```

IsComplete reports whether every job in the execution has reached a terminal state.

---

### Workflow

```go
type Workflow struct {
    Name  string
    // contains filtered or unexported fields
}
```

Workflow defines a multi-step DAG of named jobs with dependency edges. Use
`NewWorkflow` to create a workflow, then `Step`/`StepFunc` to add steps, and
`AddWorkflow` on a Cron instance to register it atomically.

#### func NewWorkflow

```go
func NewWorkflow(name string) *Workflow
```

NewWorkflow creates a new Workflow with the given name.

**Example:**
```go
wf := cron.NewWorkflow("etl-pipeline")
wf.StepFunc("extract", "0 2 * * *", extractData)
wf.StepFunc("transform", "@triggered", transformData).
    After("extract", cron.OnSuccess)
err := c.AddWorkflow(wf)
```

#### func (*Workflow) Step

```go
func (w *Workflow) Step(name, spec string, job Job) *WorkflowStep
```

Step adds a named step to the workflow with the given schedule spec and Job.

#### func (*Workflow) StepFunc

```go
func (w *Workflow) StepFunc(name, spec string, fn func()) *WorkflowStep
```

StepFunc adds a named step with a plain function as its job.

#### func (*WorkflowStep) After

```go
func (s *WorkflowStep) After(parentName string, condition TriggerCondition) *WorkflowStep
```

After declares that this step depends on the named parent step with the given
condition. Multiple `After` calls can be chained to create fan-in dependencies.

**Example:**
```go
wf.StepFunc("load", "@triggered", loadData).
    After("transform", cron.OnSuccess).
    After("validate", cron.OnSuccess) // fan-in: both must succeed
```

#### func (*WorkflowStep) Final

```go
func (s *WorkflowStep) Final() *WorkflowStep
```

Final marks this step as a finalization step. A final step receives an
`OnComplete` edge from every non-final step, ensuring it runs after all other
steps have resolved regardless of their outcome. At most one step per workflow
may be marked Final.

---

### Schedule

```go
type Schedule interface {
    Next(time.Time) time.Time
}
```

Schedule describes a job's duty cycle. Implementations must return the next
activation time, later than the given time.

---

### ScheduleWithPrev

```go
type ScheduleWithPrev interface {
    Schedule
    Prev(time.Time) time.Time
}
```

ScheduleWithPrev is an optional interface that schedules can implement to support
backward time traversal. This is useful for detecting missed executions or
determining the last scheduled run time.

Built-in schedules (`SpecSchedule`, `ConstantDelaySchedule`, `AlignedSchedule`, `UnionSchedule`, `TriggeredSchedule`) implement this interface.
Custom Schedule implementations may optionally implement it.

**Usage:**

```go
schedule, _ := cron.ParseStandard("0 9 * * *")

// Type assert to access Prev()
if sp, ok := schedule.(cron.ScheduleWithPrev); ok {
    prev := sp.Prev(time.Now())
    fmt.Println("Last scheduled run:", prev)
}
```

---

### ScheduleParser

```go
type ScheduleParser interface {
    Parse(spec string) (Schedule, error)
}
```

ScheduleParser is an interface for schedule spec parsers.

---

### SpecSchedule

```go
type SpecSchedule struct {
    Second, Minute, Hour, Dom, Month, Dow uint64
    Location *time.Location
    DowOrDom bool // OR instead of AND when both DOM and DOW are restricted
    DSTSkip  bool // skip runs in a spring-forward gap (robfig/cron behavior)
    // ... Year, DomConstraints, DowConstraints, MaxSearchYears
}
```

SpecSchedule represents a cron schedule defined by bit fields for each time component.

#### func (*SpecSchedule) Next

```go
func (s *SpecSchedule) Next(t time.Time) time.Time
```

Next returns the next activation time after the given time.
Returns zero time if no valid time exists.

---

### ConstantDelaySchedule

```go
type ConstantDelaySchedule struct {
    Delay time.Duration
}
```

ConstantDelaySchedule represents a simple recurring duty cycle.

#### func Every

```go
func Every(duration time.Duration) ConstantDelaySchedule
```

Every returns a crontab Schedule that activates once every duration.
Delays of less than 1 second are not supported (rounds up to 1 second).

**Example:**
```go
c.Schedule(cron.Every(5*time.Minute), job)
```

#### func (ConstantDelaySchedule) Next

```go
func (s ConstantDelaySchedule) Next(t time.Time) time.Time
```

Next returns the next activation time after t.

---

### UnionSchedule

```go
type UnionSchedule struct {
    Schedules []Schedule
}
```

UnionSchedule fires at every time at which any of its schedules fires. A time that several schedules share fires once, so a job that needs more than one cron expression runs once per distinct time.

A schedule that returns the zero time is exhausted and no longer contributes; the union is exhausted only when all of its schedules are. `Prev` returns the latest earlier time of all schedules, or the zero time if one of them does not implement `ScheduleWithPrev`.

On DST fall-back days the scheduler applies the fall-back rule ([ADR-027](adr/ADR-027-fall-back-by-rhythm.md)) per member, in that member's own zone (its `CRON_TZ=`/`TZ=`, or the scheduler's location): a member that runs every hour or more often keeps its rhythm through both copies of a repeated full hour, and a member at fixed times runs each of them once ([DST_HANDLING.md](DST_HANDLING.md) lists the limits, such as zones that repeat 30 minutes). A time in the second copy is skipped only if every member firing then skips it; a member whose regular time coincides with another member's repeat still runs.

#### func Union

```go
func Union(schedules ...Schedule) (*UnionSchedule, error)
```

Union returns the union of the given schedules. It returns `ErrEmptyUnion` for no schedule and an error for a nil one.

#### func ParseUnion

```go
func ParseUnion(p ScheduleParser, specs ...string) (*UnionSchedule, error)
```

ParseUnion parses each spec with p and returns their union. The error names the spec that failed.

**Example:**
```go
u, err := cron.ParseUnion(cron.StandardParser(), "0 9 * * MON-FRI", "0 11 * * SAT,SUN")
if err != nil {
    return err
}
c.ScheduleJob(u, job, cron.WithName("report"))
```

---

### AlignedSchedule

```go
type AlignedSchedule struct {
    Interval time.Duration
}

func EveryAligned(d time.Duration) AlignedSchedule
func EveryAlignedWithMin(d, minInterval time.Duration) AlignedSchedule
```

AlignedSchedule fires at the multiples of `Interval` since the Unix epoch, 1970-01-01 00:00 UTC. Every scheduler computes the same times whenever it started, so a restart does not move the next run and several instances can deduplicate a run with `SkipDuplicateRuns`. `ConstantDelaySchedule` (`@every`) counts from the start instead. The spec `@every_aligned <duration>` parses to an `AlignedSchedule`, and with the `AlignEvery` parse option so does plain `@every`; `@every_start <duration>` always parses to a `ConstantDelaySchedule`. The grid is absolute time, so an interval that does not divide a day falls on different clock times each day. Like `@every`, it is exempt from the DST fall-back guard. See [ADR-026](adr/ADR-026-aligned-intervals.md).

---

### TriggeredSchedule

```go
type TriggeredSchedule struct{}
```

TriggeredSchedule is a schedule that never fires automatically. Entries using
this schedule remain dormant until explicitly triggered via `TriggerEntry` or
`TriggerEntryByName`. Created by the `@triggered`, `@manual`, or `@none` descriptors.

#### func (TriggeredSchedule) Next

```go
func (TriggeredSchedule) Next(time.Time) time.Time
```

Next always returns the zero time.

#### func (TriggeredSchedule) Prev

```go
func (TriggeredSchedule) Prev(time.Time) time.Time
```

Prev always returns the zero time.

#### func IsTriggered

```go
func IsTriggered(s Schedule) bool
```

IsTriggered reports whether the given schedule is a TriggeredSchedule.

**Example:**
```go
if cron.IsTriggered(entry.Schedule) {
    fmt.Println("This entry only runs when triggered manually")
}
```

---

### Parser

```go
type Parser struct {
    // contains filtered or unexported fields
}
```

Parser parses cron specs into Schedule objects.

#### func NewParser

```go
func NewParser(options ParseOption) Parser
```

NewParser creates a Parser with custom options.

**Example:**
```go
// Quartz-style with seconds
parser := cron.NewParser(
    cron.Second | cron.Minute | cron.Hour |
    cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
)
```

#### func (Parser) Parse

```go
func (p Parser) Parse(spec string) (Schedule, error)
```

Parse returns a Schedule from a cron spec or error if invalid.

A range cannot start with `*` or `?`: `0 *-5 * * *` returns `hour field: "*" cannot start a range: "*-5"`. robfig/cron reads such a range as the wildcard alone.

A field needs at least one value: `* , * * *` returns `hour field has no values: ","`. Empty items inside a list that has values are dropped, so `1,,5` is `1,5`. robfig/cron accepts a field of commas only and never runs it.

#### func (Parser) WithHashKey

```go
func (p Parser) WithHashKey(key string) Parser
```

WithHashKey returns a copy of the parser that resolves `H` expressions with `key` in every spec it parses. The parser needs the `Hash` option.

#### func (Parser) ParseWithHashKey

```go
func (p Parser) ParseWithHashKey(spec, hashKey string) (Schedule, error)
```

ParseWithHashKey parses one spec with `hashKey` as the hash key, replacing a key set with `WithHashKey`. An empty `hashKey` makes a spec with `H` an error.

#### Hash expressions (`H`)

With the `Hash` option (included in `FullParser`), a field can hold `H`, which selects values from a hash (FNV-1a) of the hash key. Jobs with the same spec and different keys are spread over the field's values, but two keys can select the same value; the same key always gives the same values. Values below are for the minutes field and the keys shown:

| Form | Selects | Example |
|------|---------|---------|
| `H` | one value of the field | `H` with `job-a`: minute 54; with `job-b`: 23 |
| `H/n` | every `n` values, from an offset below `n` | `H/15` with `my-job`: 7, 22, 37, 52 |
| `H(a-b)` | one value of the range `a`–`b` | `H(0-29)` with `early-job`: 18 |
| `H(a-b)/n` | every `n` values within `a`–`b`, from an offset | `H(0-29)/10` with `job-a`: 4, 14, 24 |

- `H/1` and `H(a-b)/1` select every value, like `*/1`. With `DowOrDom`, `H/1` in a day field counts as a list of values, like `1-31`, not as a wildcard: `0 0 H/1 * MON` runs daily, `0 0 */1 * MON` on Mondays only. A step at or above the size of the range selects one value of the range: `H(0-5)/10` with `job-a` is minute 4.
- The bounds of `H(a-b)` are numbers (`H(MON-FRI)` is an error). The range may wrap around like a plain range, e.g. `H(22-2)` in hours.
- `H` is accepted in the seconds, minutes, hours, day-of-month, month and day-of-week fields, also in a list (`H,30`); the year field does not accept it. In day of month, `H` can choose 29–31, which short months lack; `H(1-28)` gives a day of every month.
- In day of week, `H` chooses among the seven days and counts Sunday (0 or 7) once, so each day is chosen equally often; steps walk the seven days. `0 0 * * H` with `job-a` runs on Saturdays, `0 0 * * H(1-5)` on Fridays.
- Without a hash key, or without the `Hash` option, a spec with `H` is an error. The package-level `ValidateSpec` therefore rejects it; use `Cron.ValidateSpec`, `AnalyzeSpecWithHash` or a parser with `WithHashKey`.

On a `Cron`, a named job uses its name as the hash key, so named jobs with the same `H` spec are spread without further setup ([ADR-028](adr/ADR-028-entry-name-as-hash-key.md)). This holds for every method that takes a spec for a named entry, including `UpsertJob`, the `Update*` methods with a spec, and `AddWorkflow`. Renaming a job moves it to other values.

```go
parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)
c := cron.New(cron.WithParser(parser))
c.AddFunc("H * * * *", backup, cron.WithName("job-a")) // minute 54
c.AddFunc("H * * * *", report, cron.WithName("job-b")) // minute 23
```

The key is the entry's name, then the parser's `WithHashKey` for an unnamed job; without either, a spec with `H` is an error. For a key that differs from the name, use `ParseWithHashKey` and add the result with `ScheduleJob`.

This needs the built-in `Parser`. `Cron` calls any other `ScheduleParser`, including a wrapper that embeds `Parser`, through `Parse`, also for named jobs; such a parser needs its own key.

Each value above is checked by an `Example` function in `example_test.go`. The package documentation (`doc.go`, "Hash Expressions") describes the same syntax.

---

### ParseOption

```go
type ParseOption int

const (
    Second         ParseOption = 1 << iota // Seconds field, required
    SecondOptional                         // Seconds field, optional
    Minute                                  // Minutes field
    Hour                                    // Hours field
    Dom                                     // Day of month field
    Month                                   // Month field
    Dow                                     // Day of week field
    DowOptional                             // Day of week, optional
    Descriptor                              // Enable @hourly, @every, etc.
    // ... Year, Hash, DowNth, DowLast, DomL, DomW, DowOrDom
    AlignEvery                              // Plain @every fires on the epoch grid, like @every_aligned
    LenientSteps                            // Accept steps at or above the range size (e.g. */60)
    StrictDays                              // Reject a day of month that occurs in none of the selected months (e.g. Feb 30)
    StepWildcard                            // With DowOrDom, a stepped star (*/2) in DOM or DOW still counts as a wildcard
    EveryRoundUp                            // Round interval durations below the minimum up instead of rejecting them
    DSTSkip                                 // Skip times in a DST spring-forward gap
    DowStepToSaturday                       // A day-of-week "N/step" runs up to Saturday (6), not Sunday as 7
)

// RobfigCompat enables the options that make parsing and Next match robfig/cron v3.
const RobfigCompat = DowOrDom | LenientSteps | EveryRoundUp | DSTSkip | DowStepToSaturday
```

ParseOption represents parser configuration flags. `AlignEvery` changes only what a plain `@every` means; `@every_aligned` and `@every_start` keep their meaning on every parser. See the `RobfigCompat` doc comment for the cases where it still differs from robfig/cron.

---

### DescribeOption

```go
type DescribeOption func(*describeConfig)

func WithParseOptions(o ParseOption) DescribeOption
func WithSchedulerLocation(loc *time.Location) DescribeOption
```

DescribeOption configures `DescribeSpec`, `DescribeSpecNote` and
`Parser.AnalyzeSpec`. `WithParseOptions` sets the parse options of the
package-level functions; several calls OR together. The `Parser` methods use the
parser's own settings and ignore it. `WithSchedulerLocation` names the zone the
scheduler runs in, so a description can give a written zone's shift from it; a
caller in a running scheduler passes `c.Location()`. Without it, and for nil, a
description gives the shift from UTC only. Both the package functions and the
`Parser` methods honor it.

---

### Chain

```go
type Chain struct {
    // contains filtered or unexported fields
}
```

Chain is a sequence of JobWrappers.

#### func NewChain

```go
func NewChain(c ...JobWrapper) Chain
```

NewChain returns a Chain of the given JobWrappers.

#### func (Chain) Then

```go
func (c Chain) Then(j Job) Job
```

Then applies all wrappers to the given job and returns the wrapped job.

---

### JobWrapper

```go
type JobWrapper func(Job) Job
```

JobWrapper is a function that wraps a Job with additional behavior.

All chain wrappers implement `JobWithContext` and propagate the incoming context
to inner jobs that also implement `JobWithContext`. This means per-entry context
flows through the entire wrapper chain to context-aware jobs.

#### func RunJob

```go
func RunJob(ctx context.Context, j Job)
```

RunJob executes the job. If the job implements `JobWithContext`, it is called
with the provided context. Otherwise, its `Run` method is called.
This is a helper intended for use in custom `JobWrapper` implementations.

#### func Recover

```go
func Recover(logger Logger, opts ...RecoverOption) JobWrapper
```

Recover catches panics in jobs, logs them, and continues.
Propagates context to context-aware inner jobs.

**Workflow-aware:** When running inside a workflow execution, Recover logs the
panic and then re-panics so the workflow engine correctly detects the failure.
The scheduler catches the re-panic without crashing.

#### func SkipIfStillRunning

```go
func SkipIfStillRunning(logger Logger) JobWrapper
```

SkipIfStillRunning skips a job invocation if the previous one is still running.
Propagates context to context-aware inner jobs.

#### func DelayIfStillRunning

```go
func DelayIfStillRunning(logger Logger) JobWrapper
```

DelayIfStillRunning delays a job invocation until the previous one completes.
Propagates context to context-aware inner jobs.

#### func Timeout

```go
func Timeout(logger Logger, timeout time.Duration, opts ...TimeoutOption) JobWrapper
```

Timeout wraps a job with a timeout using the abandonment model.
Propagates context to context-aware inner jobs.

**Example:**
```go
c := cron.New(cron.WithChain(
    cron.Timeout(logger, 30*time.Second),
    cron.Recover(logger),
))
```

#### func Jitter

```go
func Jitter(maxJitter time.Duration) JobWrapper
```

Jitter adds a random delay before job execution to prevent thundering herd.
Propagates context to context-aware inner jobs.

#### func JitterWithLogger

```go
func JitterWithLogger(logger Logger, maxJitter time.Duration) JobWrapper
```

JitterWithLogger is like Jitter but logs the applied delay.
Propagates context to context-aware inner jobs.

#### func MaxConcurrent

```go
func MaxConcurrent(n int) JobWrapper
```

MaxConcurrent limits the total number of jobs that can run concurrently across
all entries wrapped by this chain. When all slots are occupied, new job executions
**wait** until a slot becomes available or the context is canceled.

Note: waiting goroutines still accumulate. Use `MaxConcurrentSkip` to drop excess
executions instead. Unlike `SkipIfStillRunning` (per-job), this limits across all
jobs sharing the same wrapper instance. Panics if n <= 0. Propagates context to
context-aware inner jobs.

**Example:**
```go
c := cron.New(cron.WithChain(
    cron.Recover(logger),
    cron.MaxConcurrent(10),
))
```

#### func MaxConcurrentSkip

```go
func MaxConcurrentSkip(logger Logger, n int) JobWrapper
```

MaxConcurrentSkip is like `MaxConcurrent` but **skips** execution instead of
waiting when the concurrency limit is reached. Logs skips at Info level.
Panics if n <= 0. Propagates context to context-aware inner jobs.

**Example:**
```go
c := cron.New(cron.WithChain(
    cron.Recover(logger),
    cron.MaxConcurrentSkip(logger, 5),
))
```

#### func SkipDuplicateRuns

```go
func SkipDuplicateRuns(locker Locker, name string, ttl time.Duration, logger Logger) JobWrapper
```

SkipDuplicateRuns lets one scheduled time of a job run once across all scheduler instances that share `locker`. Before a scheduled run or a catch-up it reserves the key `name@<scheduled time in UTC>` for `ttl`; the instance that gets the reservation runs the job, every other instance skips that time. The reservation is not released after the run, so an instance with a late clock still finds the time taken. Manual, dependency and immediate runs carry their start time and run without a reservation.

- `name` must be the same on every instance; `ttl` must exceed the largest clock difference between them. All instances need the same spec; a cron expression also needs the same time zone, whereas an aligned interval does not, because its grid counts in absolute time. By default `@every` counts from each instance's own start, so it cannot be deduplicated; use `@every_aligned`, the `AlignEvery` parse option, or a cron expression.
- A skipped run counts as `ResultSkipped` in a workflow, so dependents of a parent run only on the instance that ran the parent.
- The run is skipped and an error logged when the locker fails or the context carries no `RunInfo`. Place it before `RetryWithBackoff`, `RetryOnError` and `CircuitBreaker`, which drop the context.
- At most once: if the holder stops during the run, no other instance runs that time.

Panics if `name` is empty or `ttl <= 0`. See [ADR-025](adr/ADR-025-locker-interface.md).

**Example:**
```go
job := cron.NewChain(
    cron.SkipDuplicateRuns(redisLocker, "nightly-report", 10*time.Minute, logger),
    cron.RetryWithBackoff(logger, 3, time.Second, time.Minute, 2),
).Then(reportJob)
```

#### func SkipWhileLocked

```go
func SkipWhileLocked(locker Locker, key string, ttl time.Duration, logger Logger) JobWrapper
```

SkipWhileLocked lets jobs that use one resource run one at a time across all scheduler instances that share `locker`. Before each run it reserves `key`, the resource name, for `ttl`; a run that finds it taken is skipped and logged. The key is released when the run ends, also after a panic. It does not deduplicate a scheduled time; use `SkipDuplicateRuns` for that. `ttl` must exceed the longest run. A locker error skips the run and logs an error; a skipped run counts as `ResultSkipped` in a workflow. Within one process, `ConcurrencyGroups` also offers a waiting variant.

Panics if `key` is empty or `ttl <= 0`.

**Example:**
```go
// backup and reindex never run at the same time on any instance.
c.AddJob("0 * * * *", cron.NewChain(cron.SkipWhileLocked(locker, "db", time.Hour, logger)).Then(backup))
c.AddJob("*/15 * * * *", cron.NewChain(cron.SkipWhileLocked(locker, "db", time.Hour, logger)).Then(reindex))
```

#### type Locker

```go
type Locker interface {
    TryLock(ctx context.Context, key string, ttl time.Duration) (release func(), ok bool, err error)
}
```

Locker reserves keys for coordination between scheduler instances. `TryLock` does not wait: `ok` is false if the key is reserved, and a non-nil `err` means the store could not answer. `release` ends the reservation early and must not remove a reservation that another caller took after this one expired. go-cron ships only `MemoryLocker`; an implementation for several processes wraps a shared store (Redis `SET NX PX`, a SQL insert on a unique key) in user code.

#### func NewMemoryLocker

```go
func NewMemoryLocker(clock Clock) *MemoryLocker
```

NewMemoryLocker returns a `Locker` for one process, reading the time from `clock` (the system clock if nil). Use it for several schedulers in one process and as a test double. Expired keys are removed by `TryLock`, so the never-released keys of `SkipDuplicateRuns` do not accumulate.

#### type ConcurrencyGroups

```go
func NewConcurrencyGroups() *ConcurrencyGroups
func (g *ConcurrencyGroups) MaxConcurrent(name string, n int) JobWrapper
func (g *ConcurrencyGroups) MaxConcurrentSkip(logger Logger, name string, n int) JobWrapper
```

ConcurrencyGroups hands out `MaxConcurrent` and `MaxConcurrentSkip` wrappers that share a limit by name. Jobs that load one resource can be wrapped independently, by code that never shares a wrapper value, and still stay within the group's limit together. `MaxConcurrent` waits for a slot, `MaxConcurrentSkip` skips the run.

Groups exist per `ConcurrencyGroups` value, not per process. A group keeps the limit it was created with: asking for the same name with another `n` panics, as does `n <= 0`. The limit applies within one process.

**Example:**
```go
groups := cron.NewConcurrencyGroups()
c.AddJob("0 * * * *", cron.NewChain(groups.MaxConcurrent("db", 1)).Then(backup))
c.AddJob("*/15 * * * *", cron.NewChain(groups.MaxConcurrent("db", 1)).Then(reindex))
```

#### func RetryWithBackoff

```go
func RetryWithBackoff(logger Logger, maxRetries int, initialDelay, maxDelay time.Duration, multiplier float64, opts ...RetryOption) JobWrapper
```

RetryWithBackoff wraps a job to retry on panic with exponential backoff.
- `maxRetries`: 0 = no retries, >0 = retry up to N times, -1 = unlimited
- `initialDelay`: First retry delay
- `maxDelay`: Maximum delay cap
- `multiplier`: Delay multiplier per retry (typically 2.0)
- `opts`: Optional `RetryOption` values (e.g., `WithRetryCallback`)

Jitter of +/-10% is applied to prevent thundering herd.

**Example:**
```go
c := cron.New(cron.WithChain(
    cron.Recover(logger),
    cron.RetryWithBackoff(logger, 3, time.Second, time.Minute, 2.0),
))
```

#### func RetryOnError

```go
func RetryOnError(logger Logger, maxRetries int, initialDelay, maxDelay time.Duration, multiplier float64, opts ...RetryOption) JobWrapper
```

RetryOnError wraps an `ErrorJob` to retry on returned errors with exponential backoff.
Unlike `RetryWithBackoff` which catches panics, this wrapper uses Go-idiomatic error
returns. Jobs must implement `ErrorJob`; regular `Job` implementations are passed through
unchanged.

**Example:**
```go
c := cron.New(cron.WithChain(
    cron.Recover(logger),
    cron.RetryOnError(logger, 3, time.Second, time.Minute, 2.0),
))
c.AddJob("@every 5m", cron.FuncErrorJob(func() error {
    return callAPI()
}))
```

#### type RetryAttempt

```go
type RetryAttempt struct {
    Attempt   int           // 1-based attempt number
    Delay     time.Duration // Delay before this attempt (0 for first)
    Err       any           // Panic value (RetryWithBackoff) or error (RetryOnError)
    WillRetry bool          // True if another attempt will follow
}
```

RetryAttempt contains metadata about a single retry attempt, passed to the
callback configured via `WithRetryCallback`.

#### type RetryOption

```go
type RetryOption func(*retryConfig)
```

RetryOption configures optional behavior for `RetryWithBackoff` and `RetryOnError`.

#### func WithRetryCallback

```go
func WithRetryCallback(fn func(RetryAttempt)) RetryOption
```

WithRetryCallback sets a callback invoked after each attempt (including the
initial execution). Use this for metrics, alerting, or debugging retry behavior.

**Example with Prometheus:**
```go
cron.RetryWithBackoff(logger, 3, time.Second, time.Minute, 2.0,
    cron.WithRetryCallback(func(a cron.RetryAttempt) {
        retryCounter.WithLabelValues(fmt.Sprint(a.Attempt)).Inc()
        if !a.WillRetry && a.Err != nil {
            retryExhausted.Inc()
        }
    }),
)
```

#### func CircuitBreaker

```go
func CircuitBreaker(logger Logger, threshold int, cooldown time.Duration, opts ...CircuitBreakerOption) JobWrapper
```

CircuitBreaker wraps a job to stop execution after consecutive failures.
- **Closed**: Normal execution. Failures increment counter.
- **Open**: Execution skipped for `cooldown` duration after `threshold` failures.
- **Half-Open**: After cooldown, one execution attempted. Success closes, failure reopens.
- `opts`: Optional `CircuitBreakerOption` values (e.g., `WithStateChangeCallback`)

**Example:**
```go
c := cron.New(cron.WithChain(
    cron.Recover(logger),
    cron.CircuitBreaker(logger, 5, 5*time.Minute),
))
```

#### func CircuitBreakerWithHandle

```go
func CircuitBreakerWithHandle(logger Logger, threshold int, cooldown time.Duration, opts ...CircuitBreakerOption) (JobWrapper, *CircuitBreakerHandle)
```

CircuitBreakerWithHandle is like `CircuitBreaker` but also returns a
`*CircuitBreakerHandle` for querying the circuit breaker's internal state.
The handle is safe for concurrent use and can be used from health checks,
dashboards, or metrics exporters.

**Example:**
```go
wrapper, handle := cron.CircuitBreakerWithHandle(logger, 5, 5*time.Minute)
c := cron.New(cron.WithChain(cron.Recover(logger), wrapper))

// In a health check endpoint:
http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
    if handle.State() == cron.CircuitOpen {
        http.Error(w, "circuit open", http.StatusServiceUnavailable)
        return
    }
    fmt.Fprintf(w, "ok (failures=%d)", handle.Failures())
})
```

#### type CircuitBreakerHandle

```go
type CircuitBreakerHandle struct { /* unexported fields */ }
```

CircuitBreakerHandle provides read-only access to circuit breaker state.
All methods are safe for concurrent use.

| Method | Returns | Description |
|--------|---------|-------------|
| `State()` | `CircuitBreakerState` | Current state (Closed, Open, HalfOpen) |
| `Failures()` | `int64` | Current consecutive failure count |
| `LastFailure()` | `time.Time` | Time of last failure (zero if none) |
| `CooldownEnds()` | `time.Time` | When cooldown expires (zero if not open) |

#### type CircuitBreakerState

```go
type CircuitBreakerState int

const (
    CircuitClosed   CircuitBreakerState = iota // Normal operation
    CircuitOpen                                // Skipping execution
    CircuitHalfOpen                            // Probing recovery
)
```

CircuitBreakerState represents the current state of a circuit breaker.
The `String()` method returns `"closed"`, `"open"`, or `"half-open"`.

#### type CircuitBreakerEvent

```go
type CircuitBreakerEvent struct {
    OldState CircuitBreakerState // State before the transition
    NewState CircuitBreakerState // State after the transition
    Failures int64               // Current consecutive failure count
    Err      any                 // Panic value that caused the transition (nil on success)
}
```

CircuitBreakerEvent represents a state transition in the circuit breaker,
passed to the callback configured via `WithStateChangeCallback`.

#### type CircuitBreakerOption

```go
type CircuitBreakerOption func(*circuitBreakerConfig)
```

CircuitBreakerOption configures optional behavior for `CircuitBreaker` and
`CircuitBreakerWithHandle`.

#### func WithStateChangeCallback

```go
func WithStateChangeCallback(fn func(CircuitBreakerEvent)) CircuitBreakerOption
```

WithStateChangeCallback sets a callback invoked on circuit breaker state
transitions (Closed→Open, Open→HalfOpen, HalfOpen→Closed, HalfOpen→Open).
The callback is invoked synchronously; keep it fast.

**Example with Prometheus:**
```go
cron.CircuitBreaker(logger, 5, 5*time.Minute,
    cron.WithStateChangeCallback(func(e cron.CircuitBreakerEvent) {
        circuitState.WithLabelValues(e.NewState.String()).Set(1)
        if e.NewState == cron.CircuitOpen {
            circuitTrips.Inc()
        }
    }),
)
```

#### func TimeoutWithContext

```go
func TimeoutWithContext(logger Logger, timeout time.Duration, opts ...TimeoutOption) JobWrapper
```

TimeoutWithContext wraps a job with a timeout that supports true cancellation.
Unlike `Timeout`, this passes a context with deadline to `JobWithContext` jobs,
allowing cooperative cancellation. A 5-second grace period is allowed after
context cancellation before the goroutine is abandoned.

**Example:**
```go
c := cron.New(cron.WithChain(
    cron.TimeoutWithContext(cron.DefaultLogger, 5*time.Minute),
))
c.AddJob("@every 1h", cron.FuncJobWithContext(func(ctx context.Context) {
    select {
    case <-ctx.Done():
        return // Timeout - clean up
    case <-time.After(1 * time.Minute):
        // Done
    }
}))
```

---

### Job

```go
type Job interface {
    Run()
}
```

Job is an interface for submitted cron jobs.

---

### FuncJob

```go
type FuncJob func()
```

FuncJob is a wrapper that turns a `func()` into a cron.Job.

#### func (FuncJob) Run

```go
func (f FuncJob) Run()
```

Run calls the wrapped function.

---

### JobWithContext

```go
type JobWithContext interface {
    Job
    RunWithContext(ctx context.Context)
}
```

JobWithContext is an optional interface for jobs that support `context.Context`.
If a job implements this interface, `RunWithContext` is called instead of `Run`,
allowing the job to receive cancellation signals, respect deadlines, and access
request-scoped values.

Each entry has its own per-entry context derived from the Cron's base context.
The context is canceled when the entry is removed or its job is replaced.

---

### FuncJobWithContext

```go
type FuncJobWithContext func(ctx context.Context)
```

FuncJobWithContext is a wrapper that turns a `func(context.Context)` into a
`JobWithContext`. This enables context-aware jobs using simple functions.

#### func (FuncJobWithContext) Run

```go
func (f FuncJobWithContext) Run()
```

Run implements Job by calling `RunWithContext(context.Background())`.

#### func (FuncJobWithContext) RunWithContext

```go
func (f FuncJobWithContext) RunWithContext(ctx context.Context)
```

RunWithContext implements JobWithContext.

**Example:**
```go
c.AddJob("@every 1m", cron.FuncJobWithContext(func(ctx context.Context) {
    for i := 0; i < 6; i++ {
        if ctx.Err() != nil {
            return // Entry removed or Stop() called
        }
        // Do a chunk of work...
        time.Sleep(5 * time.Second)
    }
}))
```

---

### ErrorJob

```go
type ErrorJob interface {
    Job
    RunE() error
}
```

ErrorJob is an optional interface for jobs that return errors instead of panicking.
Used by `RetryOnError` for Go-idiomatic error-based retry.

---

### FuncErrorJob

```go
type FuncErrorJob func() error
```

FuncErrorJob is a wrapper that turns a `func() error` into an `ErrorJob`.

#### func (FuncErrorJob) Run

```go
func (f FuncErrorJob) Run()
```

Run implements Job by calling `RunE()` and panicking on error.

#### func (FuncErrorJob) RunE

```go
func (f FuncErrorJob) RunE() error
```

RunE implements ErrorJob.

**Example:**
```go
c.AddJob("@every 5m", cron.FuncErrorJob(func() error {
    return callExternalAPI()
}))
```

---

### NamedJob

```go
type NamedJob interface {
    Job
    Name() string
}
```

NamedJob is an optional interface for jobs that provide a name for observability.
If implemented, the name is passed to `ObservabilityHooks` callbacks.

---

### ObservabilityHooks

```go
type ObservabilityHooks struct {
    OnJobStart         func(entryID EntryID, name string, scheduledTime time.Time)
    OnJobComplete      func(entryID EntryID, name string, duration time.Duration, recovered any)
    OnSchedule         func(entryID EntryID, name string, nextRun time.Time)
    OnWorkflowComplete func(executionID string, rootID EntryID, results map[EntryID]JobResult)
}
```

ObservabilityHooks provides callbacks for monitoring cron operations.
All callbacks are optional. Hooks are called asynchronously in separate goroutines
to prevent slow callbacks from blocking the scheduler.

`OnWorkflowComplete` is called when all jobs in a workflow execution have resolved
(success, failure, or skipped). The `results` map is a snapshot copy, safe to read
without synchronization.

**Example with Prometheus:**
```go
hooks := cron.ObservabilityHooks{
    OnJobStart: func(id cron.EntryID, name string, scheduled time.Time) {
        jobsStarted.WithLabelValues(name).Inc()
    },
    OnJobComplete: func(id cron.EntryID, name string, dur time.Duration, recovered any) {
        jobDuration.WithLabelValues(name).Observe(dur.Seconds())
        if recovered != nil {
            jobPanics.WithLabelValues(name).Inc()
        }
    },
}
c := cron.New(cron.WithObservability(hooks))
```

---

### SpecAnalysis

```go
type SpecAnalysis struct {
    Valid           bool
    Error           error
    NextRun         time.Time
    Location        *time.Location
    Fields          map[string]string
    IsDescriptor    bool
    Interval        time.Duration
    Schedule        Schedule
    Description     string
    DescriptionNote string
    Warnings        []string
}
```

SpecAnalysis contains detailed information about a parsed cron specification.
Returned by `AnalyzeSpec`. `Description` and `DescriptionNote` are what
`DescribeSpec` and `DescribeSpecNote` give for the spec; both are empty when
it is invalid. For a spec with a written zone they give its shift from UTC;
`Parser.AnalyzeSpec` takes `WithSchedulerLocation` to add the shift from the
scheduler's zone.

---

### ValidationError

```go
type ValidationError struct {
    Message string
    Field   string
    Value   string
}
```

ValidationError represents a cron expression validation error with optional
field and value context.

---

### PanicError

```go
type PanicError struct {
    Value any
    Stack []byte
}
```

PanicError wraps a panic value with the stack trace at the point of panic.
Implements `error` and `Unwrap()`. Used by `RetryWithBackoff` and `safeExecute`.

---

### Logger

```go
type Logger interface {
    Info(msg string, keysAndValues ...interface{})
    Error(err error, msg string, keysAndValues ...interface{})
}
```

Logger is the logging interface used by cron. Compatible with go-logr/logr.

#### Variables

```go
var DefaultLogger Logger = PrintfLogger(log.New(os.Stdout, "cron: ", log.LstdFlags))
var DiscardLogger Logger = PrintfLogger(log.New(io.Discard, "", 0))
```

#### func PrintfLogger

```go
func PrintfLogger(l *log.Logger) Logger
```

PrintfLogger wraps a `*log.Logger` in the cron Logger interface.

#### func VerbosePrintfLogger

```go
func VerbosePrintfLogger(l *log.Logger) Logger
```

VerbosePrintfLogger wraps a `*log.Logger` with verbose output enabled.

#### func NewSlogLogger

```go
func NewSlogLogger(l *slog.Logger) *SlogLogger
```

NewSlogLogger creates a Logger that delegates to `*slog.Logger`.

---

### Clock

```go
type Clock interface {
    Now() time.Time
    NewTimer(d time.Duration) Timer
}
```

Clock provides an abstraction over time operations, enabling deterministic testing.

---

### Timer

```go
type Timer interface {
    C() <-chan time.Time  // Channel that receives fire time
    Stop() bool           // Stop the timer
    Reset(d time.Duration) bool  // Reset to new duration
}
```

Timer abstracts `time.Timer` for testability.

---

### RealClock

```go
type RealClock struct{}
```

RealClock implements Clock using the real system time.

#### func (RealClock) Now

```go
func (RealClock) Now() time.Time
```

Now returns the current system time.

#### func (RealClock) NewTimer

```go
func (RealClock) NewTimer(d time.Duration) Timer
```

NewTimer creates a real `time.Timer`.

---

### FakeClock

```go
type FakeClock struct {
    // contains filtered or unexported fields
}
```

FakeClock is a Clock implementation for testing with controlled time.

#### func NewFakeClock

```go
func NewFakeClock(t time.Time) *FakeClock
```

NewFakeClock creates a FakeClock initialized to the given time.

#### func (*FakeClock) Now

```go
func (f *FakeClock) Now() time.Time
```

Now returns the fake clock's current time.

#### func (*FakeClock) NewTimer

```go
func (f *FakeClock) NewTimer(d time.Duration) Timer
```

NewTimer creates a fake timer that fires when the clock advances past its target.

#### func (*FakeClock) Set

```go
func (f *FakeClock) Set(t time.Time)
```

Set updates the fake clock to a specific time, firing any expired timers.

#### func (*FakeClock) Advance

```go
func (f *FakeClock) Advance(d time.Duration)
```

Advance moves the fake clock forward by the given duration, firing expired timers.

#### func (*FakeClock) BlockUntil

```go
func (f *FakeClock) BlockUntil(n int)
```

BlockUntil blocks until at least n timers are registered with the clock.
Useful for synchronizing test setup with scheduler startup.

#### func (*FakeClock) TimerCount

```go
func (f *FakeClock) TimerCount() int
```

TimerCount returns the number of active timers.

---

## Functions

### ParseStandard

```go
func ParseStandard(spec string) (Schedule, error)
```

ParseStandard returns a Schedule for the standard 5-field cron spec.

**Example:**
```go
schedule, err := cron.ParseStandard("0 6 * * ?")
if err != nil {
    log.Fatal(err)
}
next := schedule.Next(time.Now())
```

### Every

```go
func Every(duration time.Duration) ConstantDelaySchedule
```

Every returns a crontab Schedule that activates once every duration.
Delays of less than 1 second are rounded up to 1 second.

### ValidateSpec

```go
func ValidateSpec(spec string, options ...ParseOption) error
```

ValidateSpec validates a cron expression without scheduling a job.
Returns nil if valid. Uses the standard parser by default; pass `ParseOption`
flags to customize validation (e.g., to require a seconds field).

**Example:**
```go
if err := cron.ValidateSpec("0 9 * * MON-FRI"); err != nil {
    return fmt.Errorf("invalid: %w", err)
}
```

### ValidateSpecWith

```go
func ValidateSpecWith(spec string, parser ScheduleParser) error
```

ValidateSpecWith validates a cron expression using any `ScheduleParser` implementation.
Useful with custom parsers or pre-configured `Parser` instances.

### ValidateSpecs

```go
func ValidateSpecs(specs []string, options ...ParseOption) map[int]error
```

ValidateSpecs validates multiple cron expressions at once.
Returns a map of index to error for any invalid specs.

**Example:**
```go
specs := []string{"* * * * *", "invalid", "0 9 * * MON-FRI"}
errs := cron.ValidateSpecs(specs)
for idx, err := range errs {
    log.Printf("Spec %d invalid: %v", idx, err)
}
```

### AnalyzeSpec

```go
func AnalyzeSpec(spec string, options ...ParseOption) SpecAnalysis
```

AnalyzeSpec provides detailed analysis of a cron expression including validation
status, next run time, parsed fields, timezone, and warnings.

`Warnings` holds a line for each of these cases:

| Case | Example | Warning |
|---|---|---|
| Day of month and day of week both restricted, without `DowOrDom` | `0 9 15 * FRI` | `both day-of-month and day-of-week are restricted - using AND logic …` |
| No date matches the day, month and year fields, decided from the fields as the description's "never runs" | `0 0 30 2 *` | `never runs - no calendar date matches the day-of-month, day-of-week, month and year fields together` (with `H` in a date field: `…, for any hash key`) |
| No date matches the values the hash key picks, although other keys find one | `0 0 H(29-31) 2 *` (`Hash`, a key that picks a day after the 29th) | `never runs - … together, for this hash key` |
| No run after now: the written years have passed, or the times left are skipped | `0 0 1 1 * 2020` (`Year`) | `no run left - it matches no time from now on` |
| The next run lies after the years `Next` searches | `0 0 * 2 MON#5` (`DowNth`) | `the next run is in 2044, after the 5 years that Next searches; raise the limit with WithMaxSearchYears` |
| An hour range wraps past midnight on a day that is not every day | `0 22-2/2 * * 5` | `hours 22-2/2 wrap past midnight, but the day applies to each run: hours 0 and 2 run on Friday, not Saturday. For Friday night into Saturday, use two schedules: "0 22 * * 5" and "0 0,2 * * 6"` |

The options in parentheses are what the example needs beyond the standard
parser.

The wrapped-range warning names the two schedules only when they run the night
into the next day exactly: one hour item without `H`, a day of the week
without `H`, `L` or `#`, and every day of the month, every month and every
year.

```go
func (p Parser) AnalyzeSpec(spec string, opts ...DescribeOption) SpecAnalysis
```

The `Parser` method analyzes spec with the parser's own settings and hash key.
It takes `WithSchedulerLocation`, so `Description` can give a written zone's
shift from the scheduler's zone; `WithParseOptions` is ignored. `AnalyzeSpec`
and `AnalyzeSpecWithHash` describe with no scheduler zone.

**Example:**
```go
result := cron.AnalyzeSpec("0 9 * * MON-FRI")
if result.Valid {
    fmt.Println("Next run:", result.NextRun)
    fmt.Println("Fields:", result.Fields)
    fmt.Println("Warnings:", result.Warnings)
}
```

### AnalyzeSpecWithHash

```go
func AnalyzeSpecWithHash(spec string, options ParseOption, hashSeed string) SpecAnalysis
```

AnalyzeSpecWithHash analyzes a cron expression containing H hash expressions.
The seed (e.g., job name) produces deterministic, distributed scheduling times.
`options` must include `Hash`. `Fields` holds the spec's text (`H`) for
each field it writes, not the values chosen for the seed. `NextRun` reflects
the chosen values. See
[Hash expressions](#hash-expressions-h).

### DescribeSpec

```go
func DescribeSpec(spec string, opts ...DescribeOption) (string, error)
func (p Parser) DescribeSpec(spec string, opts ...DescribeOption) (string, error)
func WithParseOptions(o ParseOption) DescribeOption
func WithSchedulerLocation(loc *time.Location) DescribeOption
```

DescribeSpec returns an English description of a cron expression, or the parse
error. The package function parses as `AnalyzeSpec` does (the standard parser
unless `WithParseOptions` is given; several calls OR together); the `Parser`
method uses the parser's own settings and ignores `WithParseOptions`. Times are on the 12-hour clock. A spec with a `TZ=`/`CRON_TZ=` prefix names its zone and the
zone's shift from UTC, and with `WithSchedulerLocation` its shift from the
scheduler's zone; one without a prefix, and `TZ=Local`, carries no time
zone. The shifts are those of the year the description is made in, so the
text can change at the end of a year, and its months between years when a
zone's rules change. A valid spec always gets a description; one that never runs is "never runs",
but past 8,192 hash values each `H` is tested on its own, so a spec whose `H`
values never fit together can read as running.
Combinations of `H` without a form get each written field by name ("minute
0, hour 0, day of month H/10, month *, day of week 1"). A descriptor reads as its cron equivalent, and
`@triggered`, `@manual` and `@none` read "only when triggered". An interval
reads as it runs, from its anchor ("every 1h30m from when scheduling started",
"every 15m from Unix epoch"); the `Parser` method applies the parser's
minimum `@every` interval. `H` needs no hash key. With no key, `StrictDays`
does not check a spec with `H` in the day of the month or the month when the
value the key picks decides that check; when no key finds the day, the parser's
error returns. The wording and its grammar are in [DESCRIBE.md](DESCRIBE.md).

**Example:**
```go
desc, err := cron.DescribeSpec("0 22-2/2 * * *")
// "at midnight, 2 am, and 10 pm every day"
desc, err = cron.DescribeSpec("*/15 * * * *")
// "at minutes 0, 15, 30, and 45 past the hour"
desc, err = cron.DescribeSpec("0 9 13 * 5")
// "at 9 am on the 13th of the month when it falls on Friday"
desc, err = cron.DescribeSpec("@weekly")
// "at 12 am on Sunday"
losAngeles, _ := time.LoadLocation("America/Los_Angeles")
desc, err = cron.DescribeSpec("CRON_TZ=America/New_York 30 2 * * *", cron.WithSchedulerLocation(losAngeles))
// "at 2:30 am every day New York time, 5 hours behind UTC, 4 hours from March to November, and 3 hours ahead of Los Angeles time"
```

### DescribeSpecNote

```go
func DescribeSpecNote(spec string, opts ...DescribeOption) (string, error)
func (p Parser) DescribeSpecNote(spec string, opts ...DescribeOption) (string, error)
```

DescribeSpecNote spells out the values the hash key picks, which the
description of a hashed step or fixed day leaves as "a fixed …", and the windows
in which a written zone is off the shift the description states ("Berlin is 5
hours ahead of New York from March 14 to 28 and from October 31 to November 7,
between the two zones' clock changes"). It is "" unless a field has a hashed
step or a fixed day of the month, or the zone has such a window, and parses as
`DescribeSpec` does. The note rules and grammar are in
[DESCRIBE.md](DESCRIBE.md).

**Example:**
```go
note, err := cron.DescribeSpecNote("H/15 * * * *", cron.WithParseOptions(cron.Minute|cron.Hour|cron.Dom|cron.Month|cron.Dow|cron.Hash))
// "at minutes h, h+15, h+30, and h+45 past the hour, where h is a fixed minute from 0 to 14"
note, err = cron.DescribeSpecNote("0 9 * * H/2", cron.WithParseOptions(cron.Minute|cron.Hour|cron.Dom|cron.Month|cron.Dow|cron.Hash))
// "on Sunday, Tuesday, Thursday, and Saturday; or Monday, Wednesday, and Friday, depending on the hash key"
newYork, _ := time.LoadLocation("America/New_York")
note, err = cron.DescribeSpecNote("CRON_TZ=Europe/Berlin 0 0 * * *", cron.WithSchedulerLocation(newYork))
// "Berlin is 5 hours ahead of New York from March 14 to 28 and from October 31 to November 7, between the two zones' clock changes" (in 2027)
```

### WorkflowExecutionID

```go
func WorkflowExecutionID(ctx context.Context) string
```

WorkflowExecutionID returns the workflow execution ID from the context, or an
empty string if the job is not part of a workflow execution. Use this inside a
`JobWithContext` to correlate log entries or metrics with a specific workflow run.

**Example:**
```go
c.AddJob("@triggered", cron.FuncJobWithContext(func(ctx context.Context) {
    if execID := cron.WorkflowExecutionID(ctx); execID != "" {
        log.Printf("Running as part of workflow %s", execID)
    }
}), cron.WithName("transform"))
```

### RunInfoFromContext

```go
func RunInfoFromContext(ctx context.Context) (RunInfo, bool)
```

RunInfoFromContext returns the `RunInfo` of the invocation that `ctx` belongs
to. `ok` is false if `ctx` was not created by the scheduler for a job run. Every
invocation carries one, whether a `JobWithContext` runs directly or behind
chain wrappers that pass the context on.

```go
type RunInfo struct {
    ScheduledTime time.Time   // the time the invocation was scheduled for
    Trigger       TriggerKind // what started it
}
```

| `Trigger` | Started by | `ScheduledTime` |
|-----------|------------|-----------------|
| `TriggerScheduled` | a fire of the schedule | the schedule's time, not the start time |
| `TriggerManual` | `TriggerEntry`, `TriggerEntryByName` | the time of the call |
| `TriggerCatchUp` | the entry's `MissedPolicy` | the missed scheduled time |
| `TriggerImmediate` | the first run of an entry added `WithRunImmediately` | the time it was started |
| any of the five | `TriggerEntryWithInfo` | the caller's `ScheduledTime` |
| `TriggerDependency` | a workflow parent reaching its condition | the time the child was started |

A manual trigger of a workflow root carries `TriggerManual`; the children it
starts carry `TriggerDependency`. The zero `TriggerKind` is not a valid kind;
`TriggerKind.Valid` reports whether a value is one of the five. See
[ADR-023](adr/ADR-023-run-info-in-context.md).

**Example:**
```go
c.AddJob("0 2 * * *", cron.FuncJobWithContext(func(ctx context.Context) {
    if info, ok := cron.RunInfoFromContext(ctx); ok && info.Trigger == cron.TriggerScheduled {
        log.Printf("nightly run for %s", info.ScheduledTime.Format(time.RFC3339))
    }
}), cron.WithName("nightly"))
```

### Schedule Introspection

#### NextN

```go
func NextN(schedule Schedule, t time.Time, n int) []time.Time
```

NextN returns the next n execution times for the schedule, starting after t.
Returns nil if schedule is nil or n <= 0.

**Example:**
```go
schedule, _ := cron.ParseStandard("0 9 * * MON-FRI")
times := cron.NextN(schedule, time.Now(), 10)
for _, t := range times {
    fmt.Println("Next run:", t)
}
```

#### PrevN

```go
func PrevN(schedule Schedule, t time.Time, n int) []time.Time
```

PrevN returns the previous n execution times for the schedule, before t.
Returns nil if schedule is nil, n <= 0, or schedule doesn't implement `ScheduleWithPrev`.

Times are returned in reverse chronological order (most recent first).
Stops early if `Prev()` returns zero time (no earlier execution exists).

**Example:**
```go
schedule, _ := cron.ParseStandard("0 9 * * MON-FRI")
times := cron.PrevN(schedule, time.Now(), 10)
for _, t := range times {
    fmt.Println("Previous run:", t)
}
```

#### Between

```go
func Between(schedule Schedule, start, end time.Time) []time.Time
```

Between returns all execution times in the range [start, end).
The end time is exclusive. Returns nil if schedule is nil.

#### BetweenWithLimit

```go
func BetweenWithLimit(schedule Schedule, start, end time.Time, limit int) []time.Time
```

BetweenWithLimit returns execution times in the range [start, end) up to limit.
If limit is 0 or negative, no limit is applied.

#### Count

```go
func Count(schedule Schedule, start, end time.Time) int
```

Count returns the number of executions in the range [start, end).

#### CountWithLimit

```go
func CountWithLimit(schedule Schedule, start, end time.Time, limit int) int
```

CountWithLimit counts executions in the range [start, end) up to limit.

#### Matches

```go
func Matches(schedule Schedule, t time.Time) bool
```

Matches reports whether the given time matches the schedule.
Returns false if schedule is nil or doesn't implement `ScheduleWithPrev`.

---

## Constants

### MaxSpecLength

```go
const MaxSpecLength = 1024
```

MaxSpecLength is the maximum allowed length for a cron spec string.

A year field has its own limit: it can select at most 100000 years, counted over all items of a list. `1-99999` parses, and `1-2147483647` is an error. A step counts, so `1-2147483647/100000` parses.

---

## Errors

### ErrEntryNotFound

```go
var ErrEntryNotFound = errors.New("cron: entry not found")
```

Returned by update methods (`UpdateSchedule`, `UpdateScheduleByName`, `UpdateJob`,
`UpdateJobByName`, `UpdateEntry`, `UpdateEntryByName`, `UpdateEntryJob`,
`UpdateEntryJobByName`), pause/resume methods (`PauseEntry`, `PauseEntryByName`,
`ResumeEntry`, `ResumeEntryByName`), and trigger methods (`TriggerEntry`,
`TriggerEntryByName`) when the specified entry does not exist.

### ErrNilJob

```go
var ErrNilJob = errors.New("cron: job must not be nil; use UpdateSchedule to update only the schedule")
```

Returned by `UpdateEntry`, `UpdateEntryByName`, `UpdateEntryJob`, and
`UpdateEntryJobByName` when a nil job is passed.

### ErrNameRequired

```go
var ErrNameRequired = errors.New("cron: UpsertJob requires WithName option")
```

Returned by `UpsertJob` when no `WithName` option is provided.

### ErrMaxEntriesReached

```go
var ErrMaxEntriesReached = errors.New("cron: max entries limit reached")
```

Returned by `AddFunc`, `AddJob`, and `ScheduleJob` when the `WithMaxEntries` limit
has been reached.

### ErrEntryPaused

```go
var ErrEntryPaused = errors.New("cron: entry is paused")
```

Returned by `TriggerEntry` and `TriggerEntryByName` when attempting to trigger
a paused entry. Resume the entry first.

### ErrNotRunning

```go
var ErrNotRunning = errors.New("cron: scheduler is not running")
```

Returned by `TriggerEntry` and `TriggerEntryByName` when the scheduler is not
running. Start the scheduler first.

### ErrDuplicateName

```go
var ErrDuplicateName = errors.New("cron: duplicate entry name")
```

Returned when adding an entry with a name that already exists.

### ErrEmptySpec

```go
var ErrEmptySpec = &ValidationError{Message: "empty spec string"}
```

Set as the `Error` field on the `SpecAnalysis` result returned by `AnalyzeSpec`
and `AnalyzeSpecWithHash` when an empty spec string is provided.

### ErrCycleDetected

```go
var ErrCycleDetected = errors.New("cron: dependency would create a cycle")
```

Returned by `AddDependency`, `AddDependencyByName`, and `AddWorkflow` when the
new dependency edge would create a cycle in the DAG.

### ErrInvalidCondition

```go
var ErrInvalidCondition = errors.New("cron: invalid trigger condition")
```

Returned by `AddDependency` and `AddDependencyByName` when the provided
`TriggerCondition` is not a valid known value.

### ErrInvalidRunInfo

```go
var ErrInvalidRunInfo = errors.New("cron: invalid run info")
```

Returned by `TriggerEntryWithInfo` and `TriggerEntryWithInfoByName` when the
`RunInfo` carries no valid `TriggerKind`.

### ErrMultipleFinalSteps

```go
var ErrMultipleFinalSteps = errors.New("cron: workflow has multiple final steps")
```

Returned by `AddWorkflow` when more than one step in the workflow is marked `Final`.

### ErrUnknownStep

```go
var ErrUnknownStep = errors.New("cron: workflow step references unknown parent")
```

Returned by `AddWorkflow` when a step's `After` references a parent name that
does not exist in the workflow.

### ErrEmptyWorkflow

```go
var ErrEmptyWorkflow = errors.New("cron: workflow has no steps")
```

Returned by `AddWorkflow` when the workflow has no steps.

---

*Generated: 2026-02-14*
