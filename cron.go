// Copyright (c) 2025-2026 Netresearch DTT GmbH
// SPDX-License-Identifier: MIT.

package cron

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrMaxEntriesReached is returned when adding an entry would exceed the configured
// maximum number of entries (see WithMaxEntries).
var ErrMaxEntriesReached = errors.New("cron: max entries limit reached")

// ErrDuplicateName is returned when adding an entry with a name that already exists.
var ErrDuplicateName = errors.New("cron: duplicate entry name")

// ErrEntryNotFound is returned by UpdateSchedule, UpdateScheduleByName,
// UpdateJob, UpdateJobByName, UpdateEntry, UpdateEntryByName,
// UpdateEntryJob, UpdateEntryJobByName, UpsertJob, PauseEntry,
// PauseEntryByName, ResumeEntry, ResumeEntryByName, TriggerEntry,
// and TriggerEntryByName when the specified entry does not exist in
// this Cron instance.
var ErrEntryNotFound = errors.New("cron: entry not found")

// ErrNameRequired is returned by UpsertJob and DrainAndUpsertJob when no
// WithName option is provided.
// These methods require a name to address the entry by it.
var ErrNameRequired = errors.New("cron: WithName option required")

// ErrEntryPaused is returned by TriggerEntry and TriggerEntryByName when
// attempting to trigger a paused entry. Resume the entry first.
var ErrEntryPaused = errors.New("cron: entry is paused")

// ErrNotRunning is returned by TriggerEntry and TriggerEntryByName when
// the scheduler is not running. Start the scheduler first.
var ErrNotRunning = errors.New("cron: scheduler is not running")

// ErrCycleDetected is returned by AddDependency when the new edge would create a cycle.
var ErrCycleDetected = errors.New("cron: dependency would create a cycle")

// ErrInvalidRunInfo is returned by TriggerEntryWithInfo and
// TriggerEntryWithInfoByName when the RunInfo carries no valid TriggerKind.
var ErrInvalidRunInfo = errors.New("cron: invalid run info")

// ErrInvalidCondition is returned by AddDependency when the trigger condition is not valid.
var ErrInvalidCondition = errors.New("cron: invalid trigger condition")

// maxIdleDuration is the sleep duration when no entries are scheduled.
// Using a very long duration (~11.4 years) instead of blocking indefinitely
// allows the scheduler loop to still respond to add, remove, and stop operations.
// This is a practical "infinity" that avoids timer overflow concerns.
const maxIdleDuration = 100000 * time.Hour

// Cron keeps track of any number of entries, invoking the associated func as
// specified by the schedule. It may be started, stopped, and the entries may
// be inspected while running.
//
// Entries are stored in a min-heap ordered by next execution time, providing
// O(log n) insertion/removal and O(1) access to the next entry to run.
// An index map provides O(1) entry lookup by ID.
type Cron struct {
	entries       entryHeap
	entryIndex    map[EntryID]*Entry // O(1) lookup by ID
	nameIndex     map[string]*Entry  // O(1) lookup by Name
	chain         Chain
	stop          chan struct{}
	add           chan request[scheduleJobRequest, scheduleJobResponse]
	remove        chan request[EntryID, *jobTracker]
	update        chan request[updateScheduleRequest, error]
	pause         chan request[pauseRequest, error]
	trigger       chan request[triggerRequest, error]
	snapshot      chan chan []Entry
	entryLookup   chan entryLookupRequest // O(1) single-entry lookup when running
	nameLookup    chan nameLookupRequest  // O(1) entry lookup by name when running
	running       bool
	logger        Logger
	runningMu     sync.Mutex
	location      *time.Location
	parser        ScheduleParser
	nextID        EntryID
	jobWaiter     *sync.WaitGroup
	clock         Clock
	hooks         *ObservabilityHooks
	maxEntries    int                                          // 0 means unlimited
	entryCount    atomic.Int64                                 // atomic counter for race-free limit checking
	newRunContext func() (context.Context, context.CancelFunc) // derives each run from the configured parent
	baseCtx       context.Context                              // base context for all jobs
	cancelCtx     context.CancelFunc                           // cancels baseCtx when Stop() is called

	// indexDeletions tracks removals from index maps since last compaction.
	// Go maps don't release memory when entries are deleted, so we periodically
	// rebuild maps to reclaim memory in high-churn scenarios.
	indexDeletions int

	// jobDone receives completion events from startJob goroutines.
	// Used by the run loop to drive workflow DAG orchestration.
	jobDone chan jobDoneEvent

	// parentToChildren maps parent EntryID to child EntryIDs for O(1) lookup.
	parentToChildren map[EntryID][]EntryID

	// entryDeps maps child EntryID to its dependency edges.
	entryDeps map[EntryID][]Dependency

	// activeExecutions tracks in-progress workflow executions.
	activeExecutions map[string]*activeWorkflow
	loopDone         chan struct{}

	// completedExecutions stores completed executions for query (FIFO order).
	completedExecutions []*WorkflowExecution

	// workflowRetention is the max number of completed executions to retain.
	workflowRetention int

	// addDep routes AddDependency requests to the run loop.
	addDep chan request[addDepRequest, error]

	// removeDep routes RemoveDependency requests to the run loop.
	removeDep chan request[removeDepRequest, error]

	// queryDeps routes Dependencies queries to the run loop.
	queryDeps chan request[EntryID, []Dependency]

	// queryWorkflow routes WorkflowStatus queries to the run loop.
	queryWorkflow chan request[string, *WorkflowExecution]

	// queryActiveWorkflows routes ActiveWorkflows queries to the run loop.
	queryActiveWorkflows chan chan []WorkflowExecution
}

// ScheduleParser is an interface for schedule spec parsers that return a Schedule.
type ScheduleParser interface {
	Parse(spec string) (Schedule, error)
}

// Job is an interface for submitted cron jobs.
type Job interface {
	Run()
}

// ErrorJob is an optional interface for jobs that return errors instead of panicking.
// Jobs implementing this interface can use error-based retry wrappers like RetryOnError,
// which is more idiomatic Go than the panic-based RetryWithBackoff.
//
// When a job implements ErrorJob, wrappers that understand errors (like RetryOnError)
// will call RunE() and use the returned error for retry decisions. The standard Run()
// method should still be implemented (typically delegating to RunE and panicking on error)
// for compatibility with wrappers that don't understand ErrorJob.
//
// Example:
//
//	type APIJob struct{ url string }
//
//	func (j *APIJob) Run() {
//	    if err := j.RunE(); err != nil {
//	        panic(err)
//	    }
//	}
//
//	func (j *APIJob) RunE() error {
//	    resp, err := http.Get(j.url)
//	    if err != nil {
//	        return fmt.Errorf("API call failed: %w", err)
//	    }
//	    defer resp.Body.Close()
//	    return nil
//	}
type ErrorJob interface {
	Job
	RunE() error
}

// FuncErrorJob is a wrapper that turns a func() error into an ErrorJob.
// This enables error-returning jobs using simple functions.
//
// Example:
//
//	c.AddJob("@every 5m", cron.FuncErrorJob(func() error {
//	    return callExternalAPI()
//	}))
type FuncErrorJob func() error

// Run implements Job by calling RunE and panicking on error.
// This ensures compatibility with panic-based wrappers like Recover.
func (f FuncErrorJob) Run() {
	if err := f.RunE(); err != nil {
		panic(err)
	}
}

// RunE implements ErrorJob by calling the wrapped function.
func (f FuncErrorJob) RunE() error {
	return f()
}

// JobWithContext is an optional interface for jobs that support context.Context.
// If a job implements this interface, RunWithContext is called instead of Run,
// allowing the job to:
//   - Receive cancellation signals when Stop() is called
//   - Respect deadlines and timeouts
//   - Access request-scoped values (trace IDs, correlation IDs, etc.)
//
// Jobs that don't implement this interface will continue to work unchanged
// via their Run() method.
//
// Example:
//
//	type MyJob struct{}
//
//	func (j *MyJob) Run() { j.RunWithContext(context.Background()) }
//
//	func (j *MyJob) RunWithContext(ctx context.Context) {
//	    select {
//	    case <-ctx.Done():
//	        return // Job canceled
//	    case <-time.After(time.Minute):
//	        // Do work
//	    }
//	}
type JobWithContext interface {
	Job
	RunWithContext(ctx context.Context)
}

// Schedule describes a job's duty cycle.
type Schedule interface {
	// Next returns the next activation time, later than the given time.
	// Next is invoked initially, and then each time the job is run.
	Next(time.Time) time.Time
}

// ScheduleWithPrev is an optional interface that schedules can implement
// to support backward time traversal. This is useful for detecting missed
// executions or determining the last scheduled run time.
//
// Built-in schedules (SpecSchedule, ConstantDelaySchedule, AlignedSchedule,
// UnionSchedule, TriggeredSchedule) implement this interface. Custom
// Schedule implementations may optionally implement it.
//
// Use type assertion to check for support:
//
//	if sp, ok := schedule.(ScheduleWithPrev); ok {
//	    prev := sp.Prev(time.Now())
//	}
type ScheduleWithPrev interface {
	Schedule
	// Prev returns the previous activation time, earlier than the given time.
	// Returns zero time if no previous time can be found.
	Prev(time.Time) time.Time
}

// EntryID identifies an entry within a Cron instance.
// Using uint64 prevents overflow and ID collisions on all platforms.
type EntryID uint64

// entryLookupRequest is used for O(1) entry lookup via the run loop.
type entryLookupRequest struct {
	id    EntryID
	reply chan Entry
}

// nameLookupRequest is used for O(1) entry lookup by name via the run loop.
type nameLookupRequest struct {
	name  string
	reply chan Entry
}

// updateScheduleRequest is used to update an entry's schedule (required) and optionally its job.
type updateScheduleRequest struct {
	id       EntryID
	schedule Schedule    // new schedule for the entry (must be provided)
	job      Job         // nil means keep existing job
	opts     []JobOption // job options to apply to the entry (upsert update path)
	resume   bool        // un-pause the entry in the same step (DrainAndUpsertJob)
}

// scheduleJobRequest is used to schedule a new job.
type scheduleJobRequest struct {
	schedule Schedule    // schedule
	job      Job         // job
	opts     []JobOption // job options
}

// scheduleJobResponse is used to schedule a new job.
type scheduleJobResponse struct {
	entryID EntryID
	err     error
}

// pauseRequest is used to pause or resume an entry.
type pauseRequest struct {
	id    EntryID
	pause bool // true=pause, false=resume
}

// request is a generic way to make a request to the run loop.
type request[T, C any] struct {
	value T
	reply chan C
}

// makeReq creates a request with the given value and a buffered reply channel of size 1.
// This is used for synchronous operations where a response is expected.
func makeReq[T, C any](v T) request[T, C] {
	return request[T, C]{value: v, reply: make(chan C, 1)}
}

// addDepRequest is used to add a dependency edge via the run loop.
type addDepRequest struct {
	childID   EntryID
	parentID  EntryID
	condition TriggerCondition
}

// removeDepRequest is used to remove a dependency edge via the run loop.
type removeDepRequest struct {
	childID  EntryID
	parentID EntryID
}

// Entry consists of a schedule and the func to execute on that schedule.
type Entry struct {
	// ID is the cron-assigned ID of this entry, which may be used to look up a
	// snapshot or remove it.
	ID EntryID

	// Name is an optional human-readable identifier for this entry.
	// If set, names must be unique within a Cron instance.
	// Use WithName() when adding an entry to set this field.
	Name string

	// Tags is an optional set of labels for categorizing and filtering entries.
	// Multiple entries can share the same tags.
	// Use WithTags() when adding an entry to set this field.
	Tags []string

	// Schedule on which this job should be run.
	Schedule Schedule

	// Next time the job will run, or the zero time if Cron has not been
	// started or this entry's schedule is unsatisfiable
	Next time.Time

	// Prev is the last time this job was run, or the zero time if never.
	Prev time.Time

	// WrappedJob is the thing to run when the Schedule is activated.
	WrappedJob Job

	// Job is the thing that was submitted to cron.
	// It is kept around so that user code that needs to get at the job later,
	// e.g. via Entries() can do so.
	Job Job

	// heapIndex is the entry's index in the scheduler's min-heap.
	// It is maintained by the heap implementation and used for efficient updates.
	heapIndex int

	// runImmediately is an internal flag set by WithRunImmediately().
	// When true, the entry is scheduled to run at the scheduler's current time when it is
	// first scheduled: at registration while running, otherwise when the scheduler starts.
	runImmediately bool

	// immediateDue is set while Next holds the run-immediately time, so the
	// fire at that time is reported as TriggerImmediate, not as a fire of
	// the schedule.
	immediateDue bool

	// fallBackRuns holds the scheduled times this entry fired in the first
	// copy of a DST fall-back hour. The fall-back guard skips the second copy
	// of exactly these times.
	fallBackRuns []time.Time

	// runOnce is an internal flag set by WithRunOnce().
	// When true, the entry will be automatically removed after its first execution.
	runOnce bool

	// MissedPolicy defines how to handle missed executions when the scheduler
	// starts or when an entry is added. See MissedPolicy constants.
	// Set via WithMissedPolicy(). Default is MissedSkip.
	MissedPolicy MissedPolicy

	// MissedGracePeriod defines the maximum age of a missed execution that
	// should be caught up. If zero, all missed executions (within safety limits)
	// are eligible for catch-up. Set via WithMissedGracePeriod().
	MissedGracePeriod time.Duration

	// Paused indicates whether this entry is temporarily suspended.
	// When true, the scheduler skips this entry during execution but keeps
	// it registered with its schedule intact. Use PauseEntry/ResumeEntry
	// to toggle. Visible in Entry snapshots.
	Paused bool

	// Triggered indicates whether this entry uses a TriggeredSchedule
	// (@triggered, @manual, @none). Triggered entries never fire automatically;
	// they must be executed via TriggerEntry or TriggerEntryByName.
	// Visible in Entry snapshots.
	Triggered bool

	// Priority is the optional priority of the submitted Job. It breaks ties
	// when multiple entries are due at the same time: the run loop starts
	// higher-priority job goroutines first. Higher is better; the default is 0.
	// The guarantee covers goroutine start order only — execution and completion
	// order is decided by the Go scheduler, and chain wrappers such as Jitter or
	// SkipIfStillRunning decouple it further. The dispatch order of entries due
	// at the same time with the same priority is undefined.
	Priority int

	// entryCtx is a per-entry context derived from the Cron's baseCtx.
	// It is canceled when the entry is removed or when its job is replaced
	// via UpdateEntry. Jobs implementing JobWithContext receive this context,
	// allowing per-entry cancellation without stopping the entire scheduler.
	entryCtx context.Context

	// cancelEntryCtx cancels entryCtx. Called on Remove or job replacement.
	cancelEntryCtx context.CancelFunc

	// running tracks in-flight job executions for this entry.
	// WaitForJob / WaitForJobByName block until the count reaches zero.
	// Uses jobTracker instead of sync.WaitGroup to avoid the documented race
	// between Add(positive) and Wait when the counter is zero.
	running *jobTracker
}

func (e Entry) copy() Entry {
	entryCopy := e
	entryCopy.Tags = slices.Clone(entryCopy.Tags)
	return entryCopy
}

// jobTracker tracks in-flight executions for a single entry.
// Safe for concurrent use by startJob (start/finish) and WaitForJob (wait).
//
// The done channel is made by the first waiter that finds executions in
// flight, not by start, so runs that nobody waits for allocate nothing.
type jobTracker struct {
	mu   sync.Mutex
	n    int
	done chan struct{} // closed when n reaches 0; nil when idle or nobody waits
}

func (t *jobTracker) start() {
	t.mu.Lock()
	t.n++
	t.mu.Unlock()
}

func (t *jobTracker) finish() {
	t.mu.Lock()
	t.n--
	if t.n == 0 && t.done != nil {
		close(t.done)
		t.done = nil
	}
	t.mu.Unlock()
}

// doneChan returns the channel that is closed when the executions in flight
// have finished, or nil if none are. The caller must hold t.mu.
func (t *jobTracker) doneChan() chan struct{} {
	if t.n > 0 && t.done == nil {
		t.done = make(chan struct{})
	}
	return t.done
}

func (t *jobTracker) isRunning() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.n > 0
}

func (t *jobTracker) wait() {
	t.mu.Lock()
	ch := t.doneChan() // nil if idle
	t.mu.Unlock()
	if ch != nil {
		<-ch
	}
}

// waitContext is wait bounded by ctx. It returns ctx.Err() if ctx is done
// before the in-flight executions have finished, nil otherwise.
func (t *jobTracker) waitContext(ctx context.Context) error {
	t.mu.Lock()
	ch := t.doneChan() // nil if idle
	t.mu.Unlock()
	if ch == nil {
		return nil
	}
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Valid returns true if this is not the zero entry.
func (e Entry) Valid() bool { return e.ID != 0 }

// Run executes the entry's job through the configured chain wrappers.
// This ensures that chain decorators like SkipIfStillRunning, DelayIfStillRunning,
// and Recover are properly applied. Use this method instead of Entry.Job.Run()
// when you need chain behavior to be respected.
// Fix for issue #551: Provides a proper way to run jobs with chain decorators.
func (e Entry) Run() {
	if e.WrappedJob != nil {
		e.WrappedJob.Run()
	}
}

// New returns a new Cron job runner, modified by the given options.
//
// Available Settings
//
//	Time Zone
//	  Description: The time zone in which schedules are interpreted
//	  Default:     time.Local
//
//	Parser
//	  Description: Parser converts cron spec strings into cron.Schedules.
//	  Default:     Accepts this spec: https://en.wikipedia.org/wiki/Cron
//
//	Chain
//	  Description: Wrap submitted jobs to customize behavior.
//	  Default:     A chain that recovers panics and logs them to stderr.
//
// See "cron.With*" to modify the default behavior.
func New(opts ...Option) *Cron {
	c := &Cron{
		entries:              nil,
		entryIndex:           make(map[EntryID]*Entry),
		nameIndex:            make(map[string]*Entry),
		chain:                NewChain(),
		add:                  make(chan request[scheduleJobRequest, scheduleJobResponse]),
		stop:                 make(chan struct{}),
		snapshot:             make(chan chan []Entry),
		entryLookup:          make(chan entryLookupRequest),
		nameLookup:           make(chan nameLookupRequest),
		remove:               make(chan request[EntryID, *jobTracker]),
		update:               make(chan request[updateScheduleRequest, error]),
		pause:                make(chan request[pauseRequest, error]),
		trigger:              make(chan request[triggerRequest, error]),
		running:              false,
		runningMu:            sync.Mutex{},
		logger:               DefaultLogger,
		location:             time.Local,
		parser:               standardParser,
		clock:                RealClock{},
		jobWaiter:            &sync.WaitGroup{},
		baseCtx:              context.Background(), // Default base context
		jobDone:              make(chan jobDoneEvent),
		parentToChildren:     make(map[EntryID][]EntryID),
		entryDeps:            make(map[EntryID][]Dependency),
		activeExecutions:     make(map[string]*activeWorkflow),
		workflowRetention:    100,
		addDep:               make(chan request[addDepRequest, error]),
		removeDep:            make(chan request[removeDepRequest, error]),
		queryDeps:            make(chan request[EntryID, []Dependency]),
		queryWorkflow:        make(chan request[string, *WorkflowExecution]),
		queryActiveWorkflows: make(chan chan []WorkflowExecution),
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.hooks != nil {
		c.hooks = c.hooks.withPanicRecovery(c.logger)
	}
	// Create cancellable context derived from baseCtx (which may have been set by WithContext).
	// cancelCtx is stored and called in Stop().
	parent := c.baseCtx
	c.newRunContext = func() (context.Context, context.CancelFunc) { return context.WithCancel(parent) }
	c.baseCtx, c.cancelCtx = c.newRunContext()
	return c
}

// FuncJob is a wrapper that turns a func() into a cron.Job.
type FuncJob func()

// Run calls the wrapped function.
func (f FuncJob) Run() { f() }

// FuncJobWithContext is a wrapper that turns a func(context.Context) into a JobWithContext.
// This enables context-aware jobs using simple functions.
//
// Example:
//
//	c.AddJob("@every 1m", cron.FuncJobWithContext(func(ctx context.Context) {
//	    select {
//	    case <-ctx.Done():
//	        return // Canceled
//	    default:
//	        // Do work
//	    }
//	}))
type FuncJobWithContext func(ctx context.Context)

// Run implements Job interface by calling RunWithContext with context.Background().
func (f FuncJobWithContext) Run() {
	f.RunWithContext(context.Background())
}

// RunWithContext implements JobWithContext interface.
func (f FuncJobWithContext) RunWithContext(ctx context.Context) {
	f(ctx)
}

// JobOption configures an Entry when adding a job to Cron.
type JobOption func(*Entry)

// WithName sets a unique name for the job entry.
// Names must be unique within a Cron instance; adding a job with a duplicate
// name will return ErrDuplicateName.
//
// Named jobs can be retrieved with EntryByName() or removed with RemoveByName().
//
// Example:
//
//	c.AddFunc("@every 1h", cleanup, cron.WithName("hourly-cleanup"))
func WithName(name string) JobOption {
	return func(e *Entry) {
		e.Name = name
	}
}

// WithTags sets tags for categorizing the job entry.
// Multiple entries can share the same tags, enabling group operations.
//
// Tagged jobs can be filtered with EntriesByTag() or removed with RemoveByTag().
//
// Example:
//
//	c.AddFunc("@every 1h", cleanup, cron.WithTags("maintenance", "hourly"))
func WithTags(tags ...string) JobOption {
	return func(e *Entry) {
		e.Tags = tags
	}
}

// WithPrev sets the previous execution time for an entry.
// This is useful for:
//   - Schedule migration: preserving execution history when moving jobs between schedulers
//   - Missed execution detection: combined with schedule analysis to detect missed runs
//   - Process restarts: preserving interval-based job continuity across restarts
//
// Only the instant of prev counts: catch-up times are computed in the cron
// location (or the spec's TZ=), so a last run time restored in UTC works as
// well.
//
// Example:
//
//	// Migrate job with preserved history
//	lastRun := loadLastRunFromDB()
//	c.AddFunc("@every 1h", cleanup, cron.WithPrev(lastRun))
func WithPrev(prev time.Time) JobOption {
	return func(e *Entry) {
		e.Prev = prev
	}
}

// WithRunImmediately causes the job's first run to happen as soon as the
// scheduler is running, then follow the normal schedule thereafter. A job
// added while the Cron is running is scheduled at registration; a job added
// before Start or Run is first scheduled when the scheduler starts. The run
// itself is asynchronous: AddFunc returns before the job starts, so a caller
// that needs the first run finished must synchronize with the job.
// This is useful for:
//   - Initial sync: running a sync job once at startup before regular schedule
//   - Health checks: ensuring service connectivity is verified immediately
//   - Cache warming: populating caches before the first scheduled refresh
//
// Example:
//
//	// Run immediately, then every hour
//	c.AddFunc("@every 1h", syncData, cron.WithRunImmediately())
func WithRunImmediately() JobOption {
	return func(e *Entry) {
		e.runImmediately = true
	}
}

// WithRunOnce causes the job to be automatically removed after its first execution.
// This is useful for:
//   - One-time scheduled tasks: "send reminder in 24 hours"
//   - Deferred execution: schedule a task for later without manual cleanup
//   - Temporary events: schedule something for a specific time, then forget it
//
// The job is removed from the scheduler after it is dispatched, regardless of
// whether the job succeeds or fails. The job's goroutine continues to run
// independently after the entry is removed.
//
// WithRunOnce works correctly with job wrappers like Recover and RetryWithBackoff:
// the entry is removed after dispatch, but retries happen within the job's goroutine.
//
// Can be combined with WithRunImmediately to run once immediately:
//
//	// Run once right now
//	c.AddFunc("@every 1h", task, cron.WithRunOnce(), cron.WithRunImmediately())
//
// Example:
//
//	// Send reminder in 24 hours, then remove from scheduler
//	c.AddFunc("@in 24h", sendReminder, cron.WithRunOnce())
//
//	// Run at specific time, then remove
//	c.AddFunc("0 9 25 12 *", sendChristmasGreeting, cron.WithRunOnce())
func WithRunOnce() JobOption {
	return func(e *Entry) {
		e.runOnce = true
	}
}

// WithMissedPolicy configures how the scheduler handles missed job executions.
// A job is considered "missed" if it was scheduled to run while the scheduler
// was not running (e.g., during application restart).
//
// This feature requires WithPrev() to provide the last run time. Without a known
// last run time, no catch-up will occur regardless of the policy.
//
// Available policies:
//   - MissedSkip (default): Do not catch up; wait for next scheduled time
//   - MissedRunOnce: Run once immediately if any executions were missed
//   - MissedRunAll: Run for every missed execution (use with caution)
//
// Example:
//
//	lastRun := loadFromDatabase("daily-report")
//	c.AddFunc("0 9 * * *", dailyReport,
//	    cron.WithPrev(lastRun),
//	    cron.WithMissedPolicy(cron.MissedRunOnce),
//	)
func WithMissedPolicy(policy MissedPolicy) JobOption {
	return func(e *Entry) {
		e.MissedPolicy = policy
	}
}

// WithMissedGracePeriod sets the maximum age of a missed execution that should
// be caught up. If zero (default), all missed executions are eligible for catch-up
// (subject to the safety limit of 100 executions for MissedRunAll).
//
// This is useful to avoid running very old missed jobs that are no longer relevant.
// For example, if a daily report job was missed 3 days ago, you might not want
// to generate reports for all those days.
//
// Example:
//
//	// Only catch up if missed within the last 2 hours
//	c.AddFunc("0 9 * * *", dailyReport,
//	    cron.WithPrev(lastRun),
//	    cron.WithMissedPolicy(cron.MissedRunOnce),
//	    cron.WithMissedGracePeriod(2*time.Hour),
//	)
func WithMissedGracePeriod(d time.Duration) JobOption {
	return func(e *Entry) {
		e.MissedGracePeriod = d
	}
}

// WithPaused causes the entry to be added in a paused state.
// Paused entries remain registered with their schedule intact but are
// skipped during execution. Use ResumeEntry to activate the entry later.
//
// This is useful for:
//   - Pre-registering jobs that should only run after explicit activation
//   - Maintenance windows: add jobs paused, resume when ready
//   - Feature flags: register jobs that are enabled externally
//
// Example:
//
//	id, _ := c.AddFunc("@every 5m", syncData, cron.WithPaused(), cron.WithName("sync"))
//	// Later, when ready:
//	c.ResumeEntry(id)
func WithPaused() JobOption {
	return func(e *Entry) {
		e.Paused = true
	}
}

// WithPriority sets the Priority of the entry. Priority breaks ties when
// several entries are due at the same time: the run loop starts
// higher-priority jobs first. Higher is better; the default is 0.
//
// The guarantee is limited to the order in which job goroutines are started.
// Actual execution and completion order is decided by the Go scheduler, and
// chain wrappers such as Jitter or SkipIfStillRunning decouple it further.
//
// Priority is applied at add time. UpdateEntry and UpdateSchedule preserve it;
// UpsertJob and DrainAndUpsertJob apply it on an update too, like every option.
//
// Example:
//
//	id1, _ := c.AddFunc("0 * * * *", criticalJob, cron.WithPriority(100))
//	id2, _ := c.AddFunc("0 * * * *", normalJob, cron.WithPriority(50))
//	id3, _ := c.AddFunc("0 * * * *", lowPriorityJob, cron.WithPriority(25))
//	id4, _ := c.AddFunc("0 * * * *", defaultJob) // Default priority: 0.
func WithPriority(p int) JobOption {
	return func(e *Entry) {
		e.Priority = p
	}
}

// ValidateSpec validates a cron expression using this Cron instance's configured parser.
// It returns nil if the spec is valid, or an error describing the problem.
//
// This is useful for pre-validating user input before calling AddFunc or AddJob,
// especially when the Cron instance uses a custom parser (e.g., with seconds or hash support).
//
// Example:
//
//	c := cron.New(cron.WithSeconds())
//	if err := c.ValidateSpec("0 30 * * * *"); err != nil {
//	    return fmt.Errorf("invalid cron expression: %w", err)
//	}
//
// A spec with H passes without a hash key if the parser is the built-in Parser
// with the Hash option, because a named job provides the key; it is checked with
// a stand-in key then. An unnamed job still needs the parser's key, and any other
// ScheduleParser needs its own key. With StrictDays, a spec whose
// validity depends on the chosen value can pass or fail for another key.
func (c *Cron) ValidateSpec(spec string) error {
	if c == nil {
		return errors.New("cron: called ValidateSpec on nil Cron instance")
	}
	if c.parser == nil {
		return errors.New("cron: parser is nil; ensure cron.New is not configured with a nil parser")
	}
	_, err := c.parser.Parse(spec)
	if errors.Is(err, errHashKeyRequired) {
		// The name of the job is unknown here, and AddFunc accepts this spec
		// for a named job.
		_, err = c.parseNamed(spec, "validate")
	}
	return err
}

// parseNamed parses spec for the entry called name. With the built-in Parser,
// the name is the hash key of a spec with an H expression; an unnamed entry
// uses the parser's own key. Any other ScheduleParser gets Parse: a type
// assertion on ParseWithHashKey would also match a wrapper that embeds Parser
// and bypass the wrapper's own Parse.
func (c *Cron) parseNamed(spec, name string) (Schedule, error) {
	if name == "" || !containsHashExpr(strings.Fields(spec)) {
		return c.parser.Parse(spec)
	}
	switch p := c.parser.(type) {
	case Parser:
		return p.ParseWithHashKey(spec, name)
	case *Parser:
		return p.ParseWithHashKey(spec, name)
	}
	return c.parser.Parse(spec)
}

// parseWithOptions parses spec for a job created with opts. A spec without an
// H expression needs no name, so its options are not evaluated here.
func (c *Cron) parseWithOptions(spec string, opts []JobOption) (Schedule, error) {
	if !containsHashExpr(strings.Fields(spec)) {
		return c.parser.Parse(spec)
	}
	return c.parseNamed(spec, extractName(opts))
}

// parseForEntry parses spec for the existing entry id.
// It returns ErrEntryNotFound if no entry with the given id exists.
func (c *Cron) parseForEntry(id EntryID, spec string) (Schedule, error) {
	e := c.Entry(id)
	if !e.Valid() {
		return nil, ErrEntryNotFound
	}
	return c.parseNamed(spec, e.Name)
}

// AddFunc adds a func to the Cron to be run on the given schedule.
// The spec is parsed using the time zone of this Cron instance as the default.
// An opaque ID is returned that can be used to later remove it.
//
// Optional JobOption arguments can be provided to set metadata like Name and Tags:
//
//	c.AddFunc("@every 1h", cleanup, cron.WithName("cleanup"), cron.WithTags("maintenance"))
//
// Returns ErrDuplicateName if a name is provided and already exists.
func (c *Cron) AddFunc(spec string, cmd func(), opts ...JobOption) (EntryID, error) {
	return c.AddJob(spec, FuncJob(cmd), opts...)
}

// AddOnceFunc adds a func to run once on the given schedule, then automatically remove itself.
// This is a convenience wrapper that combines AddFunc with WithRunOnce().
//
// Example:
//
//	// Send reminder in 24 hours
//	c.AddOnceFunc("@in 24h", sendReminder)
//
//	// Run at specific time
//	c.AddOnceFunc("0 9 25 12 *", sendChristmasGreeting, cron.WithName("christmas"))
func (c *Cron) AddOnceFunc(spec string, cmd func(), opts ...JobOption) (EntryID, error) {
	opts = append(opts, WithRunOnce())
	return c.AddFunc(spec, cmd, opts...)
}

// AddOnceJob adds a Job to run once on the given schedule, then automatically remove itself.
// This is a convenience wrapper that combines AddJob with WithRunOnce().
//
// Example:
//
//	c.AddOnceJob("@in 1h", myJob, cron.WithName("one-time-task"))
func (c *Cron) AddOnceJob(spec string, cmd Job, opts ...JobOption) (EntryID, error) {
	opts = append(opts, WithRunOnce())
	return c.AddJob(spec, cmd, opts...)
}

// AddJob adds a Job to the Cron to be run on the given schedule.
// The spec is parsed using the time zone of this Cron instance as the default.
// An opaque ID is returned that can be used to later remove it.
//
// Optional JobOption arguments can be provided to set metadata like Name and Tags:
//
//	c.AddJob("@every 1h", myJob, cron.WithName("my-job"), cron.WithTags("critical"))
//
// The name of a named job is the hash key of its H expressions, so named jobs
// with the same H spec are spread over the field. This needs the built-in
// Parser; another ScheduleParser gets Parse.
//
// Returns ErrMaxEntriesReached if the maximum entry limit has been reached.
// Returns ErrDuplicateName if a name is provided and already exists.
func (c *Cron) AddJob(spec string, cmd Job, opts ...JobOption) (EntryID, error) {
	schedule, err := c.parseWithOptions(spec, opts)
	if err != nil {
		return 0, err
	}
	id, err := c.ScheduleJob(schedule, cmd, opts...)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// Schedule adds a Job to the Cron to be run on the given schedule.
// The job is wrapped with the configured Chain.
//
// If a maximum entry limit is configured (via WithMaxEntries) and the limit
// has been reached, Schedule returns 0 (an invalid EntryID) and logs a warning.
// Use AddJob or AddFunc to get an error return when the limit is exceeded.
//
// Note: When the cron is running, the limit check is approximate due to
// concurrent entry additions. The actual count may briefly exceed the limit
// by the number of concurrent Schedule calls in flight.
//
// Deprecated: Use ScheduleJob instead for error handling and metadata support.
func (c *Cron) Schedule(schedule Schedule, cmd Job) EntryID {
	id, err := c.ScheduleJob(schedule, cmd)
	if err != nil {
		c.logger.Error(err, "schedule failed")
		return 0
	}
	return id
}

// ScheduleOnceJob adds a Job to run once on the given schedule, then automatically remove itself.
// This is a convenience wrapper that combines ScheduleJob with WithRunOnce().
//
// Example:
//
//	// Run once at a specific time
//	schedule := cron.Every(24 * time.Hour)
//	c.ScheduleOnceJob(schedule, myJob, cron.WithName("one-time"))
func (c *Cron) ScheduleOnceJob(schedule Schedule, cmd Job, opts ...JobOption) (EntryID, error) {
	opts = append(opts, WithRunOnce())
	return c.ScheduleJob(schedule, cmd, opts...)
}

// ScheduleJob adds a Job to the Cron to be run on the given schedule.
// The job is wrapped with the configured Chain.
//
// Optional JobOption arguments can be provided to set metadata like Name and Tags:
//
//	c.ScheduleJob(schedule, myJob, cron.WithName("my-job"), cron.WithTags("critical"))
//
// Returns ErrMaxEntriesReached if the maximum entry limit has been reached.
// Returns ErrDuplicateName if a name is provided and already exists.
//
// Note: When the cron is running, the limit check is approximate due to
// concurrent entry additions. The actual count may briefly exceed the limit
// by the number of concurrent ScheduleJob calls in flight.
func (c *Cron) ScheduleJob(schedule Schedule, cmd Job, opts ...JobOption) (EntryID, error) {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()

	if c.running {
		req := makeReq[scheduleJobRequest, scheduleJobResponse](scheduleJobRequest{
			schedule: schedule,
			job:      cmd,
			opts:     opts,
		})
		c.add <- req
		res := <-req.reply
		return res.entryID, res.err
	}

	return c.scheduleJob(schedule, cmd, opts...)
}

func (c *Cron) scheduleJob(schedule Schedule, cmd Job, opts ...JobOption) (EntryID, error) {
	// Atomically check and increment entry count to prevent race conditions.
	// Must be done before any other work to ensure we can decrement on error.
	if !c.tryIncrementEntryCount() {
		return 0, ErrMaxEntriesReached
	}
	// Track that we've incremented; must decrement on any error path
	countIncremented := true
	defer func() {
		if countIncremented {
			// Error path - decrement the count we incremented
			c.entryCount.Add(-1)
		}
	}()

	c.nextID++
	if c.nextID == 0 {
		c.nextID = 1 // Skip 0; Entry.Valid() uses 0 as invalid sentinel
	}
	entry := &Entry{
		ID:         c.nextID,
		Schedule:   schedule,
		WrappedJob: c.chain.Then(cmd),
		Job:        cmd,
		heapIndex:  -1,
		running:    &jobTracker{},
	}

	// Apply job options
	for _, opt := range opts {
		if opt != nil {
			opt(entry)
		}
	}

	// Mark entry as triggered if using a TriggeredSchedule
	entry.Triggered = IsTriggered(entry.Schedule)

	// Create per-entry context derived from the cron's base context.
	// This allows per-entry cancellation on Remove or job replacement.
	c.initEntryContext(entry)

	// Log info if both DOM and DOW are restricted (AND logic in effect)
	if spec, ok := schedule.(*SpecSchedule); ok {
		if spec.Dom&starBit == 0 && spec.Dow&starBit == 0 && !spec.DowOrDom {
			c.logger.Info("schedule uses AND logic for day matching",
				"reason", "both day-of-month and day-of-week are restricted",
				"hint", "use DowOrDom parser option for legacy OR behavior",
				"entry", entry.Name)
		}
	}

	// Check for duplicate name
	if entry.Name != "" {
		if _, exists := c.nameIndex[entry.Name]; exists {
			c.nextID-- // Revert ID allocation
			return 0, ErrDuplicateName
		}
		// Reserve name immediately to prevent TOCTOU race when running
		c.nameIndex[entry.Name] = entry
	}

	heap.Push(&c.entries, entry)
	c.entryIndex[entry.ID] = entry
	// Success - don't decrement count in deferred function
	countIncremented = false
	return entry.ID, nil
}

// Entries returns a snapshot of the cron entries.
func (c *Cron) Entries() []Entry {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if c.running {
		replyChan := make(chan []Entry, 1)
		c.snapshot <- replyChan
		return <-replyChan
	}
	return c.entrySnapshot()
}

// Location gets the time zone location.
func (c *Cron) Location() *time.Location {
	return c.location
}

// Entry returns a snapshot of the given entry, or nil if it couldn't be found.
// This operation is O(1) in all cases using the internal index map.
func (c *Cron) Entry(id EntryID) Entry {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if c.running {
		// When running, use dedicated lookup channel for O(1) access
		replyChan := make(chan Entry, 1)
		c.entryLookup <- entryLookupRequest{id: id, reply: replyChan}
		return <-replyChan
	}
	// When not running, use direct map lookup (O(1))
	entry, ok := c.entryIndex[id]
	if ok {
		return entry.copy()
	}
	return Entry{}
}

// Remove an entry from being run in the future.
func (c *Cron) Remove(id EntryID) {
	c.removeTracked(id)
}

// removeTracked removes the entry and returns its job tracker, or nil if no
// entry has the given ID. The tracker is taken in the same step that removes
// the entry, so it covers every invocation that started before the removal;
// no invocation of the entry can start after it.
func (c *Cron) removeTracked(id EntryID) *jobTracker {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if c.running {
		req := makeReq[EntryID, *jobTracker](id)
		c.remove <- req
		return <-req.reply
	}
	return c.removeEntry(id)
}

// RemoveAndWait removes the entry with the given ID and blocks until every
// invocation of it that was in flight at the removal has returned, or until
// ctx is done.
//
// Removing the entry cancels its per-entry context, so a job that implements
// JobWithContext sees the cancellation and can stop early. The wait happens
// outside the run loop and holds no lock, so other entries keep running.
//
// Returns ErrEntryNotFound if no entry has the given ID, ctx.Err() if ctx is
// done before the invocations have returned (the entry is removed either way),
// and nil otherwise. ErrEntryNotFound does not mean that nothing runs: a
// run-once entry leaves the schedule when it is dispatched, and an entry
// removed with Remove is gone too, while an invocation of either can still be
// running. Neither can be waited for.
//
//	if err := cr.RemoveAndWait(ctx, id); errors.Is(err, context.DeadlineExceeded) {
//	    // an invocation is still running after ctx expired
//	}
func (c *Cron) RemoveAndWait(ctx context.Context, id EntryID) error {
	tracker := c.removeTracked(id)
	if tracker == nil {
		return ErrEntryNotFound
	}
	return tracker.waitContext(ctx)
}

// RemoveByNameAndWait is the named variant of RemoveAndWait. It removes the
// entry with the given name and blocks until every invocation of it that was
// in flight at the removal has returned, or until ctx is done.
//
// Unlike RemoveByName followed by WaitForJobByName, it can wait: the removal
// deletes the name, so a lookup by name afterwards no longer finds the entry.
//
// Returns ErrEntryNotFound if no entry has the given name, with the same
// caveat as RemoveAndWait.
func (c *Cron) RemoveByNameAndWait(ctx context.Context, name string) error {
	entry := c.EntryByName(name)
	if !entry.Valid() {
		return ErrEntryNotFound
	}
	return c.RemoveAndWait(ctx, entry.ID)
}

// Start the cron scheduler in its own goroutine, or no-op if already started.
func (c *Cron) Start() {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if c.running {
		return
	}
	c.beginRun()
	go c.run()
}

// Run the cron scheduler, or no-op if already running.
func (c *Cron) Run() {
	c.runningMu.Lock()
	if c.running {
		c.runningMu.Unlock()
		return
	}
	c.beginRun()
	c.runningMu.Unlock()
	c.run()
}

func (c *Cron) initEntryContext(e *Entry) {
	e.entryCtx, e.cancelEntryCtx = context.WithCancel(c.baseCtx)
}

// beginRun initializes a new generation after Stop. Called with runningMu held.
func (c *Cron) beginRun() {
	if c.cancelCtx == nil {
		c.baseCtx, c.cancelCtx = c.newRunContext()
		c.jobWaiter = &sync.WaitGroup{}
		c.jobDone = make(chan jobDoneEvent, cap(c.jobDone))
		for _, e := range c.entries {
			c.initEntryContext(e)
		}
	}
	c.running = true
}

// run the scheduler.. this is private just due to the need to synchronize
// access to the 'running' state variable.

// scheduleEntryNext calculates and sets the next run time for an entry.
// If runImmediately is set, the entry runs at 'now'; otherwise it uses the schedule.
func (c *Cron) scheduleEntryNext(entry *Entry, now time.Time) {
	if entry.runImmediately {
		entry.Next = now
		entry.runImmediately = false // Clear flag after use
		entry.immediateDue = true
	} else {
		entry.immediateDue = false
		entry.Next = entry.Schedule.Next(now)
		c.skipFallBackRepeats(entry)
	}
}

// scheduleLocation returns the effective timezone for a schedule.
// When a schedule has an explicit TZ= override (ss.Location is a named timezone,
// not the time.Local sentinel set by the parser for specs without TZ=), use it.
// Otherwise fall back to the cron instance's configured location.
func (c *Cron) scheduleLocation(sched Schedule) *time.Location {
	if ss, ok := sched.(*SpecSchedule); ok && ss.Location != nil && ss.Location != time.Local {
		return ss.Location
	}
	return c.location
}

// isFallBackRepeat reports whether next repeats the wall-clock time of prev
// on a DST fall-back day. A UnionSchedule is checked per member, each in its
// own location: next is skipped only if every member that fires at next
// repeats there. A member in another zone, or without one, keeps its own
// guard, and a member whose regular time coincides with another member's
// repeat still runs.
//
// An interval (@every) is exempt: one interval after 01:30 EDT is 01:30 EST,
// a regular run that only shows the same wall-clock time.
//
// A spec that also matches the wall-clock time one repeat length before or
// after next runs in every such stretch of the day, for example every 5
// minutes or every hour. Its second copy is a regular run, so it is exempt
// too: "*/5 0-6 * * *" and "0 * * * *" keep their rhythm through both copies.
// Any other spec runs each wall-clock time once: it also skips next when the
// entry fired that time in the first copy (fired), so "0,30 1 * * *" runs
// 01:00 and 01:30 once each (issue #446) and "0 */2 * * *" keeps its two-hour
// spacing.
func (c *Cron) isFallBackRepeat(sched Schedule, fired []time.Time, prev, next time.Time) bool {
	var u *UnionSchedule
	switch s := sched.(type) {
	case ConstantDelaySchedule, *ConstantDelaySchedule, AlignedSchedule, *AlignedSchedule:
		return false
	case *SpecSchedule:
		loc := c.scheduleLocation(s)
		repeated := secondCopyRepeat(next, loc)
		if repeated == 0 || recursAcrossRepeat(s, next.In(loc), repeated) {
			return false
		}
		return isDSTFallBackDuplicate(prev, next, loc) || slices.ContainsFunc(fired, next.Add(-repeated).Equal)
	case *UnionSchedule:
		u = s
	default:
		return isDSTFallBackDuplicate(prev, next, c.scheduleLocation(sched))
	}
	repeat := false
	for _, s := range u.Schedules {
		if !firesAt(s, next) {
			continue
		}
		if !c.isFallBackRepeat(s, fired, prev, next) {
			return false
		}
		repeat = true
	}
	return repeat
}

// secondCopyRepeat returns how long the clock repeats when next lies in the
// second copy of a DST fall-back period in loc (one hour in most zones, 30
// minutes on Lord Howe Island, two hours on Antarctica/Troll), and zero
// otherwise.
func secondCopyRepeat(next time.Time, loc *time.Location) time.Duration {
	if next.IsZero() || loc == nil {
		return 0
	}
	tr, _ := next.In(loc).ZoneBounds()
	if tr.IsZero() {
		return 0
	}
	_, before := tr.Add(-time.Nanosecond).In(loc).Zone()
	_, after := tr.In(loc).Zone()
	repeated := time.Duration(before-after) * time.Second
	if repeated <= 0 || !next.Before(tr.Add(repeated)) {
		return 0
	}
	return repeated
}

// recursAcrossRepeat reports whether s also matches the wall-clock time of
// next shifted by repeated in either direction, on a calendar without DST.
// Such a spec runs at least once in every stretch of that length around next,
// so the second copy of the clock holds a regular run of it.
func recursAcrossRepeat(s *SpecSchedule, next time.Time, repeated time.Duration) bool {
	wall := time.Date(next.Year(), next.Month(), next.Day(), next.Hour(), next.Minute(), next.Second(), 0, time.UTC)
	return s.matchesWall(wall.Add(-repeated)) || s.matchesWall(wall.Add(repeated))
}

// inFallBackFirstCopy reports whether t lies in the first copy of a DST
// fall-back hour in loc: the wall-clock time t shows comes again after the
// next zone transition.
func inFallBackFirstCopy(t time.Time, loc *time.Location) bool {
	if t.IsZero() || loc == nil {
		return false
	}
	_, end := t.In(loc).ZoneBounds()
	if end.IsZero() {
		return false
	}
	_, before := t.In(loc).Zone()
	_, after := end.In(loc).Zone()
	repeated := time.Duration(before-after) * time.Second
	return repeated > 0 && !t.Before(end.Add(-repeated))
}

// recordFallBackRun adds the scheduled time e just fired (e.Prev) to
// e.fallBackRuns.
func (c *Cron) recordFallBackRun(e *Entry) {
	e.fallBackRuns = c.addFallBackRun(e.Schedule, e.fallBackRuns, e.Prev)
}

// addFallBackRun returns runs with the fired time t added when t lies in the
// first copy of a fall-back hour in the location of sched, or of any member
// of a union. Records from an earlier transition are dropped.
func (c *Cron) addFallBackRun(sched Schedule, runs []time.Time, t time.Time) []time.Time {
	locs := []*time.Location{c.scheduleLocation(sched)}
	if u, ok := sched.(*UnionSchedule); ok {
		locs = locs[:0]
		for _, s := range u.Schedules {
			locs = append(locs, c.scheduleLocation(s))
		}
	}
	if !slices.ContainsFunc(locs, func(loc *time.Location) bool { return inFallBackFirstCopy(t, loc) }) {
		return runs
	}
	// A repeated hour lasts at most two hours; older records belong to an
	// earlier transition.
	if len(runs) > 0 && runs[len(runs)-1].Before(t.Add(-3*time.Hour)) {
		runs = nil
	}
	return append(runs, t)
}

// firesAt reports whether s has an activation at exactly t.
func firesAt(s Schedule, t time.Time) bool {
	return !t.IsZero() && s.Next(t.Add(-time.Nanosecond)).Equal(t)
}

// isDSTFallBackDuplicate detects when the next scheduled time is the second
// occurrence of the same wall-clock time as the previous execution, which
// happens during DST fall-back transitions when clocks repeat an hour.
// Used by the fall-back guard, skipFallBackRepeats (see ADR-016).
func isDSTFallBackDuplicate(prev, next time.Time, loc *time.Location) bool {
	if prev.IsZero() || next.IsZero() || loc == nil {
		return false
	}
	p := prev.In(loc)
	n := next.In(loc)
	y1, m1, d1 := p.Date()
	y2, m2, d2 := n.Date()
	h1, min1, s1 := p.Clock()
	h2, min2, s2 := n.Clock()
	if y1 == y2 && m1 == m2 && d1 == d2 && h1 == h2 && min1 == min2 && s1 == s2 {
		_, pOff := p.Zone()
		_, nOff := n.Zone()
		return nOff < pOff // offset decreased = fall-back transition
	}
	return false
}

// handleTimeBackwards reschedules entries when system time moves backwards.
// This can happen due to NTP correction or VM snapshot restore.
func (c *Cron) handleTimeBackwards(now time.Time) {
	// Collect the affected entries before rescheduling them, since Update()
	// reorders the heap. Most wakes find none and allocate nothing.
	var moved []*Entry
	for _, e := range c.entries {
		if !e.Prev.IsZero() && e.Prev.After(now) {
			moved = append(moved, e)
		}
	}
	for _, e := range moved {
		e.immediateDue = false
		e.Next = e.Schedule.Next(now)
		c.skipFallBackRepeats(e)
		c.entries.Update(e)
		c.logger.Info("reschedule", "reason", "time moved backwards",
			"entry", e.ID, "prev", e.Prev, "now", now, "next", e.Next)
	}
}

// postDispatchScheduled handles run-once removal or rescheduling after a
// scheduled (timer-fired) job is dispatched.
func (c *Cron) postDispatchScheduled(e *Entry, now time.Time) {
	if e.runOnce {
		// Remove run-once entries after dispatching the job.
		// The job continues running in its own goroutine.
		// Preserve the entry context so the dispatched job isn't
		// canceled prematurely — it will be canceled when baseCtx
		// is canceled (Stop). Explicit Remove() still cancels.
		e.cancelEntryCtx = nil
		c.removeEntry(e.ID)
		c.logger.Info("run-once", "now", now, "entry", e.ID, "removed", true)
		return
	}

	c.recordFallBackRun(e)
	e.Next = e.Schedule.Next(now)
	c.skipFallBackRepeats(e)
	c.hooks.callOnSchedule(e.ID, e.Job, e.Next)
	c.entries.Update(e)
	if infoEnabled(c.logger) {
		c.logger.Info("run", "now", now, "entry", e.ID, "next", e.Next)
	}
}

// skipFallBackRepeats is the DST fall-back guard: while e.Next is the second
// occurrence of a wall-clock time that already ran, it advances e.Next, so a
// repeated hour does not run a job twice. A spec can have several such times
// in a row (*/20 1 * * *). See ADR-016.
func (c *Cron) skipFallBackRepeats(e *Entry) {
	if !c.isFallBackRepeat(e.Schedule, e.fallBackRuns, e.Prev, e.Next) {
		return
	}
	loc := c.scheduleLocation(e.Schedule)
	skipped, count := e.Next, 0
	for ; c.isFallBackRepeat(e.Schedule, e.fallBackRuns, e.Prev, e.Next); count++ {
		e.Next = e.Schedule.Next(e.Next)
	}
	c.logger.Info("skip-dst-duplicate", "entry", e.ID, "prev", e.Prev.In(loc),
		"skipped", skipped.In(loc), "count", count, "next", e.Next.In(loc))
	if e.Next.IsZero() {
		c.logger.Error(errors.New("schedule exhausted after DST skip"),
			"schedule-exhausted", "entry", e.ID, "skipped", skipped.In(loc))
	}
}

// postDispatchTriggered handles run-once removal after a manually triggered
// job is dispatched. Unlike postDispatchScheduled, this does not reschedule
// the entry since manual triggers don't affect the cron schedule.
func (c *Cron) postDispatchTriggered(e *Entry, now time.Time) {
	if e.runOnce {
		e.cancelEntryCtx = nil
		c.removeEntry(e.ID)
		c.logger.Info("triggered-once", "now", now, "entry", e.ID, "removed", true)
	} else {
		c.logger.Info("triggered", "now", now, "entry", e.ID)
	}
}

// processDueEntries runs all entries whose scheduled time has passed.
// Entries are processed in order from the heap and rescheduled for their next run.
// Run-once entries are removed after being dispatched.
func (c *Cron) processDueEntries(now time.Time) {
	for c.entries.Peek() != nil {
		e := c.entries.Peek()
		if e.Next.After(now) || e.Next.IsZero() {
			break
		}

		// Skip paused entries: reschedule without executing.
		if e.Paused {
			e.immediateDue = false
			e.Next = e.Schedule.Next(now)
			c.skipFallBackRepeats(e)
			c.hooks.callOnSchedule(e.ID, e.Job, e.Next)
			c.entries.Update(e)
			c.logger.Info("skipped-paused", "now", now, "entry", e.ID, "next", e.Next)
			continue
		}

		scheduledTime := e.Next
		kind := TriggerScheduled
		if e.immediateDue {
			kind = TriggerImmediate
			e.immediateDue = false
		}

		// If this entry has dependents, start a workflow execution.
		if len(c.parentToChildren[e.ID]) > 0 {
			c.startWorkflowExecution(e, scheduledTime, kind)
		} else {
			c.startJob(e.entryCtx, e.running, e.ID, e.Job, e.WrappedJob, RunInfo{ScheduledTime: scheduledTime, Trigger: kind})
		}
		e.Prev = e.Next
		c.postDispatchScheduled(e, now)
	}
}

func (c *Cron) run() {
	c.loopDone = make(chan struct{})
	defer close(c.loopDone)
	c.logger.Info("start")

	// Figure out the next activation times for each entry and initialize heap.
	now := c.now()
	for _, entry := range c.entries {
		// Check for missed executions before scheduling next run
		c.processMissedRuns(entry, now)
		c.scheduleEntryNext(entry, now)
		c.hooks.callOnSchedule(entry.ID, entry.Job, entry.Next)
		c.logger.Info("schedule", "now", now, "entry", entry.ID, "next", entry.Next)
	}
	heap.Init(&c.entries)

	for {
		// Determine the next entry to run using the heap (O(1) peek).
		var timer Timer
		next := c.entries.Peek()
		if next == nil || next.Next.IsZero() {
			// If there are no entries yet, just sleep - it still handles new entries
			// and stop requests.
			timer = c.clock.NewTimer(maxIdleDuration)
		} else {
			timer = c.clock.NewTimer(next.Next.Sub(now))
		}

		for {
			select {
			case now = <-timer.C():
				now = now.In(c.location)
				if infoEnabled(c.logger) {
					c.logger.Info("wake", "now", now)
				}

				// Handle system time moving backwards (NTP correction, VM snapshot restore).
				c.handleTimeBackwards(now)

				// Run every entry whose next time was less than now.
				c.processDueEntries(now)

			case req := <-c.add:
				newEntryID, err := c.scheduleJob(req.value.schedule, req.value.job, req.value.opts...)
				if err != nil {
					req.reply <- scheduleJobResponse{err: err}
					continue
				}

				newEntry := c.entryIndex[newEntryID]
				timer.Stop()
				now = c.now()
				// Check for missed executions before scheduling next run
				c.processMissedRuns(newEntry, now)
				c.scheduleEntryNext(newEntry, now)
				c.entries.Update(newEntry)
				req.reply <- scheduleJobResponse{entryID: newEntryID}
				// Note: nameIndex and entryCount already updated by scheduleJob
				c.hooks.callOnSchedule(newEntry.ID, newEntry.Job, newEntry.Next)
				c.logger.Info("added", "now", now, "entry", newEntry.ID, "next", newEntry.Next)

			case replyChan := <-c.snapshot:
				replyChan <- c.entrySnapshot()
				continue

			case req := <-c.entryLookup:
				// O(1) single-entry lookup using index map
				if entry, ok := c.entryIndex[req.id]; ok {
					req.reply <- entry.copy()
				} else {
					req.reply <- Entry{}
				}
				continue

			case req := <-c.nameLookup:
				// O(1) entry lookup by name using nameIndex
				if entry, ok := c.nameIndex[req.name]; ok {
					req.reply <- entry.copy()
				} else {
					req.reply <- Entry{}
				}
				continue

			case <-c.stop:
				timer.Stop()
				c.logger.Info("stop")
				return

			case req := <-c.remove:
				id := req.value
				timer.Stop()
				now = c.now()
				req.reply <- c.removeEntry(id)
				c.logger.Info("removed", "entry", id)

			case req := <-c.update:
				err := c.updateSchedule(&req.value)
				req.reply <- err
				if err != nil {
					continue
				}

				timer.Stop()
				now = c.now()
				c.logger.Info("updated", "entry", req.value.id)

			case req := <-c.pause:
				err := c.setPaused(&req.value)
				req.reply <- err
				if err == nil {
					action := "pause"
					if !req.value.pause {
						action = "resume"
					}
					c.logger.Info(action, "entry", req.value.id)
				}
				continue // no timer reset needed

			case req := <-c.trigger:
				err := c.triggerEntry(req.value)
				req.reply <- err
				continue // no timer reset needed

			case event := <-c.jobDone:
				c.processWorkflowEvent(event)
				continue

			case req := <-c.addDep:
				req.reply <- c.addDependencyDirect(req.value.childID, req.value.parentID, req.value.condition)
				continue

			case req := <-c.removeDep:
				c.removeDependencyDirect(req.value.childID, req.value.parentID)
				req.reply <- nil
				continue

			case req := <-c.queryDeps:
				req.reply <- slices.Clone(c.entryDeps[req.value])
				continue

			case req := <-c.queryWorkflow:
				if exec, ok := c.activeExecutions[req.value]; ok {
					req.reply <- exec.clone()
				} else {
					var found *WorkflowExecution
					for _, exec := range c.completedExecutions {
						if exec.ID == req.value {
							found = exec.clone()
							break
						}
					}
					req.reply <- found
				}
				continue

			case replyChan := <-c.queryActiveWorkflows:
				result := make([]WorkflowExecution, 0, len(c.activeExecutions))
				for _, exec := range c.activeExecutions {
					result = append(result, *exec.clone())
				}
				replyChan <- result
				continue
			}

			break
		}
	}
}

// startJob runs the given job in a new goroutine with observability hooks.
// The originalJob is used for name extraction, wrappedJob is the actual job to run.
//
// If wrappedJob implements JobWithContext, RunWithContext is called with the entry's
// per-entry context, allowing the job to receive cancellation signals when the entry
// is removed, its job is replaced, or Stop() is called (which cancels baseCtx,
// cascading to all entry contexts).
func (c *Cron) startJob(entryCtx context.Context, entryRunning *jobTracker, entryID EntryID, originalJob, wrappedJob Job, info RunInfo) {
	c.startJobWithExecution(entryCtx, entryRunning, entryID, originalJob, wrappedJob, info, "")
}

func (c *Cron) startJobWithExecution(entryCtx context.Context, entryRunning *jobTracker, entryID EntryID, originalJob, wrappedJob Job, info RunInfo, executionID string) {
	waiter := c.jobWaiter
	completions := c.jobDone
	waiter.Add(1)
	entryRunning.start()

	loopDone := c.loopDone
	runCtx := context.WithValue(entryCtx, runInfoContextKey{}, info)
	var skipped atomic.Bool
	if executionID != "" {
		runCtx = context.WithValue(runCtx, workflowContextKey{}, executionID)
		runCtx = context.WithValue(runCtx, runSkippedKey{}, &skipped)
	}

	go func() {
		defer waiter.Done()
		defer entryRunning.finish()

		c.hooks.callOnJobStart(entryID, originalJob, info.ScheduledTime)

		start := c.clock.Now()
		var recovered any
		func() {
			defer func() {
				recovered = recover()
			}()
			RunJob(runCtx, wrappedJob)
		}()
		duration := c.clock.Now().Sub(start)

		c.hooks.callOnJobComplete(entryID, originalJob, duration, recovered)

		// Send completion event for workflow orchestration.
		// Keep reporting removed or replaced entries until this run loop exits.
		if executionID != "" {
			select {
			case completions <- jobDoneEvent{
				EntryID:     entryID,
				Panicked:    recovered != nil,
				Skipped:     skipped.Load(),
				PanicValue:  recovered,
				ExecutionID: executionID,
			}:
			case <-loopDone:
				// Scheduler stopped; don't block on jobDone
			}
			return // Don't re-panic for workflow jobs
		}

		// Re-panic if the job panicked and wasn't handled by a wrapper
		if recovered != nil {
			panic(recovered)
		}
	}()
}

// processWorkflowEvent handles a job completion within a workflow execution.
func (c *Cron) processWorkflowEvent(event jobDoneEvent) {
	exec, ok := c.activeExecutions[event.ExecutionID]
	if !ok {
		return
	}

	delete(exec.inFlight, event.EntryID)
	switch {
	case event.Panicked:
		exec.Results[event.EntryID] = ResultFailure
	case event.Skipped:
		exec.Results[event.EntryID] = ResultSkipped
	default:
		exec.Results[event.EntryID] = ResultSuccess
	}

	c.evaluateChildren(exec, event.EntryID)

	if len(exec.inFlight) != 0 {
		return
	}
	// Graph edits may have removed the edge that would wake a pending step.
	// Visit its remaining parents first, so OnSkipped and OnComplete still fire.
	visited := make(map[EntryID]bool)
	for id, result := range exec.Results {
		if result == ResultPending {
			c.settlePending(exec, id, visited)
		}
	}
	if len(exec.inFlight) == 0 {
		c.completeWorkflowExecution(exec)
	}
}

// settlePending reconciles the acyclic live graph when no job can report a
// completion. A parent outside this execution cannot satisfy its condition.
func (c *Cron) settlePending(exec *activeWorkflow, id EntryID, visited map[EntryID]bool) {
	if visited[id] || exec.inFlight[id] || exec.Results[id] != ResultPending {
		return
	}
	visited[id] = true
	for _, dep := range c.entryDeps[id] {
		if result, ok := exec.Results[dep.ParentID]; ok && result == ResultPending {
			c.settlePending(exec, dep.ParentID, visited)
			if exec.Results[dep.ParentID] == ResultPending {
				return
			}
		}
	}
	if c.shouldTriggerChild(exec.WorkflowExecution, id) {
		c.triggerWorkflowChild(exec, id)
		return
	}
	exec.Results[id] = ResultSkipped
}

// evaluateChildren checks each child of parentID and either triggers or skips it.
func (c *Cron) evaluateChildren(exec *activeWorkflow, parentID EntryID) {
	children := c.parentToChildren[parentID]
	for _, childID := range children {
		result, ok := exec.Results[childID]
		if !ok || result != ResultPending || exec.inFlight[childID] {
			continue
		}

		if c.shouldTriggerChild(exec.WorkflowExecution, childID) {
			c.triggerWorkflowChild(exec, childID)
		} else if c.allParentsResolved(exec.WorkflowExecution, childID) {
			exec.Results[childID] = ResultSkipped
		}
		if exec.Results[childID] == ResultSkipped {
			c.evaluateChildren(exec, childID)
		}
	}
}

// shouldTriggerChild checks if all parents of childID are resolved and conditions met.
func (c *Cron) shouldTriggerChild(exec *WorkflowExecution, childID EntryID) bool {
	deps := c.entryDeps[childID]
	for _, dep := range deps {
		result, ok := exec.Results[dep.ParentID]
		if !ok || !result.IsTerminal() {
			return false
		}
		if !dep.Condition.Matches(result) {
			return false
		}
	}
	return len(deps) > 0
}

// allParentsResolved checks if all parents of childID have terminal results.
func (c *Cron) allParentsResolved(exec *WorkflowExecution, childID EntryID) bool {
	deps := c.entryDeps[childID]
	for _, dep := range deps {
		result, ok := exec.Results[dep.ParentID]
		if !ok || !result.IsTerminal() {
			return false
		}
	}
	return true
}

// triggerWorkflowChild triggers a child entry within a workflow execution.
func (c *Cron) triggerWorkflowChild(exec *activeWorkflow, childID EntryID) {
	entry, ok := c.entryIndex[childID]
	if !ok || entry.Paused {
		exec.Results[childID] = ResultSkipped
		return
	}

	now := c.now()
	exec.inFlight[childID] = true
	c.startJobWithExecution(entry.entryCtx, entry.running, entry.ID, entry.Job, entry.WrappedJob, RunInfo{ScheduledTime: now, Trigger: TriggerDependency}, exec.ID)
	entry.Prev = now
}

// completeWorkflowExecution moves an execution from active to completed.
func (c *Cron) completeWorkflowExecution(exec *activeWorkflow) {
	for id, result := range exec.Results {
		if result == ResultPending {
			if exec.inFlight[id] {
				exec.Results[id] = ResultCanceled
			} else {
				exec.Results[id] = ResultSkipped
			}
		}
	}
	delete(c.activeExecutions, exec.ID)
	c.completedExecutions = append(c.completedExecutions, exec.WorkflowExecution)

	if c.workflowRetention > 0 && len(c.completedExecutions) > c.workflowRetention {
		excess := len(c.completedExecutions) - c.workflowRetention
		c.completedExecutions = c.completedExecutions[excess:]
	}

	c.hooks.callOnWorkflowComplete(exec.ID, exec.RootID, exec.Results)
}

// startWorkflowExecution creates a new WorkflowExecution for a root entry.
func (c *Cron) startWorkflowExecution(entry *Entry, scheduledTime time.Time, trigger TriggerKind) {
	execID := generateExecutionID()
	participants := c.collectWorkflowParticipants(entry.ID)

	exec := &WorkflowExecution{
		ID:        execID,
		RootID:    entry.ID,
		StartTime: scheduledTime,
		Results:   make(map[EntryID]JobResult, len(participants)),
	}
	for _, id := range participants {
		exec.Results[id] = ResultPending
	}

	c.activeExecutions[execID] = &activeWorkflow{WorkflowExecution: exec, inFlight: map[EntryID]bool{entry.ID: true}}
	c.startJobWithExecution(entry.entryCtx, entry.running, entry.ID, entry.Job, entry.WrappedJob, RunInfo{ScheduledTime: scheduledTime, Trigger: trigger}, execID)
}

// collectWorkflowParticipants returns all entry IDs reachable from rootID via parentToChildren (BFS).
func (c *Cron) collectWorkflowParticipants(rootID EntryID) []EntryID {
	var result []EntryID
	visited := map[EntryID]bool{rootID: true}
	queue := []EntryID{rootID}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		result = append(result, current)

		for _, childID := range c.parentToChildren[current] {
			if !visited[childID] {
				visited[childID] = true
				queue = append(queue, childID)
			}
		}
	}
	return result
}

// updateSchedule updates the schedule (and optionally the job) of an existing
// entry. When req.job is non-nil the entry's Job and WrappedJob are replaced;
// WrappedJob is re-wrapped through the configured Chain so middleware is applied.
// When the scheduler is running, it also recalculates the entry's next
// activation time relative to the current clock and fixes the heap to maintain
// ordering. When the scheduler is stopped, only the schedule (and job, if
// provided) are updated; the next activation time will be recomputed when
// scheduling resumes. Returns ErrEntryNotFound if the entry ID is unknown.
//
// Concurrency: Must be called only from the scheduler's run loop (when
// c.running is true) which owns the data exclusively, or from UpdateSchedule /
// UpdateEntry when the scheduler is stopped (caller holds runningMu).
// Complexity: O(log n) while running due to heap.Fix, O(1) when stopped.
func (c *Cron) updateSchedule(req *updateScheduleRequest) error {
	entry, found := c.entryIndex[req.id]
	if !found {
		return ErrEntryNotFound
	}

	entry.Schedule = req.schedule
	entry.Triggered = IsTriggered(req.schedule)
	if req.job != nil {
		// Cancel the old entry context so running jobs for the old closure
		// receive a cancellation signal, then create a fresh context for
		// the replacement job.
		if entry.cancelEntryCtx != nil {
			entry.cancelEntryCtx()
		}
		c.initEntryContext(entry)
		entry.Job = req.job
		entry.WrappedJob = c.chain.Then(req.job)
	}
	// Resume before the options run, so an option such as WithPaused decides
	// the final paused state.
	if req.resume {
		entry.Paused = false
	}
	if len(req.opts) > 0 {
		// The name keys the name index, so an option cannot change it here.
		name := entry.Name
		for _, opt := range req.opts {
			if opt != nil {
				opt(entry)
			}
		}
		entry.Name = name
	}
	if c.running {
		c.scheduleEntryNext(entry, c.now())
		c.entries.Update(entry)
		c.hooks.callOnSchedule(entry.ID, entry.Job, entry.Next)
	}
	return nil
}

// setPaused sets the Paused flag on an existing entry.
// No heap fix is needed because pausing doesn't change scheduling times.
//
// Concurrency: Must be called only from the scheduler's run loop (when
// c.running is true) which owns the data exclusively, or from PauseEntry /
// ResumeEntry when the scheduler is stopped (caller holds runningMu).
func (c *Cron) setPaused(req *pauseRequest) error {
	entry, found := c.entryIndex[req.id]
	if !found {
		return ErrEntryNotFound
	}
	entry.Paused = req.pause
	return nil
}

// UpdateJob updates the schedule of an existing entry identified by id,
// parsing the provided cron spec string using this Cron's configured parser.
//
// If the scheduler is running, the update is applied safely via the run loop
// and takes effect immediately for next-run computation. If stopped, the
// schedule is updated directly in place.
//
// Returns ErrEntryNotFound if the id does not correspond to an existing entry.
// Returns a parse error if spec is invalid for the configured parser.
func (c *Cron) UpdateJob(id EntryID, spec string) error {
	schedule, err := c.parseForEntry(id, spec)
	if err != nil {
		return err
	}

	return c.UpdateSchedule(id, schedule)
}

// UpdateSchedule updates the Schedule of an existing entry identified by id.
//
// Concurrency semantics:
//   - If the scheduler is running, the change is routed through the run loop
//     to avoid races, and the heap is adjusted atomically. The new schedule is
//     used to recompute the entry's next run immediately.
//   - If the scheduler is stopped, the schedule is updated directly.
//
// Returns ErrEntryNotFound if no entry with the given id exists.
func (c *Cron) UpdateSchedule(id EntryID, schedule Schedule) error {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	request := updateScheduleRequest{id: id, schedule: schedule}
	if c.running {
		req := makeReq[updateScheduleRequest, error](request)
		c.update <- req
		return <-req.reply
	}

	return c.updateSchedule(&request)
}

// UpdateScheduleByName updates the Schedule of an existing entry identified by
// its Name. Lookup is O(1) via the internal name index. If the scheduler is
// running, the actual update is delegated to UpdateSchedule which routes through
// the run loop safely.
//
// Returns ErrEntryNotFound if no entry with the given name exists.
func (c *Cron) UpdateScheduleByName(name string, schedule Schedule) error {
	e := c.EntryByName(name)
	if !e.Valid() {
		return ErrEntryNotFound
	}
	return c.UpdateSchedule(e.ID, schedule)
}

// UpdateJobByName updates the schedule of an existing entry identified by its
// Name, parsing the provided cron spec using this Cron's configured parser.
//
// Returns ErrEntryNotFound if the name does not correspond to an existing
// entry. Returns a parse error if the spec is invalid for the configured
// parser.
func (c *Cron) UpdateJobByName(name, spec string) error {
	schedule, err := c.parseNamed(spec, name)
	if err != nil {
		return err
	}
	return c.UpdateScheduleByName(name, schedule)
}

// ErrNilJob is returned by UpdateEntry and UpdateEntryByName when a nil job
// is passed. Use UpdateSchedule to update only the schedule.
var ErrNilJob = errors.New("cron: job must not be nil; use UpdateSchedule to update only the schedule")

// UpdateEntry atomically replaces both the Schedule and the Job of an existing
// entry identified by id. The new job is re-wrapped through the configured
// Chain, so middleware (Recover, SkipIfStillRunning, etc.) is applied to the
// replacement job. The job parameter must not be nil; to update only the
// schedule, use UpdateSchedule instead.
//
// This is useful when rescheduling requires a new closure—for example, a fresh
// context.WithCancel per schedule change (the weaviate pattern).
//
// Concurrency semantics are the same as UpdateSchedule.
//
// Returns ErrEntryNotFound if no entry with the given id exists.
// Returns ErrNilJob if job is nil.
func (c *Cron) UpdateEntry(id EntryID, schedule Schedule, job Job) error {
	return c.updateEntry(updateScheduleRequest{id: id, schedule: schedule, job: job})
}

// updateEntry implements UpdateEntry. The upsert methods call it with the job
// options to apply and, for DrainAndUpsertJob, the resume flag.
func (c *Cron) updateEntry(request updateScheduleRequest) error {
	if request.job == nil {
		return ErrNilJob
	}
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if c.running {
		req := makeReq[updateScheduleRequest, error](request)
		c.update <- req
		return <-req.reply
	}

	return c.updateSchedule(&request)
}

// UpdateEntryByName atomically replaces both the Schedule and the Job of an
// existing entry identified by its Name. Lookup is O(1) via the internal name
// index. Delegates to UpdateEntry for the actual update.
//
// Returns ErrEntryNotFound if no entry with the given name exists.
func (c *Cron) UpdateEntryByName(name string, schedule Schedule, job Job) error {
	e := c.EntryByName(name)
	if !e.Valid() {
		return ErrEntryNotFound
	}
	return c.UpdateEntry(e.ID, schedule, job)
}

// UpdateEntryJob parses spec with the Cron's configured parser, then atomically
// replaces both schedule and job. This eliminates the need for callers to
// construct their own parser matching the Cron's configuration.
//
// Returns a parse error if spec is invalid for the configured parser.
// Returns ErrEntryNotFound if the id does not correspond to an existing entry.
// Returns ErrNilJob if job is nil.
func (c *Cron) UpdateEntryJob(id EntryID, spec string, job Job) error {
	schedule, err := c.parseForEntry(id, spec)
	if err != nil {
		return err
	}
	return c.UpdateEntry(id, schedule, job)
}

// UpdateEntryJobByName is the name-based variant of UpdateEntryJob.
// It parses spec with the Cron's configured parser, then atomically replaces
// both schedule and job of the entry identified by name.
//
// Returns a parse error if spec is invalid for the configured parser.
// Returns ErrEntryNotFound if the name does not correspond to an existing entry.
// Returns ErrNilJob if job is nil.
func (c *Cron) UpdateEntryJobByName(name, spec string, job Job) error {
	schedule, err := c.parseNamed(spec, name)
	if err != nil {
		return err
	}
	return c.UpdateEntryByName(name, schedule, job)
}

// PauseEntry temporarily suspends the entry identified by id.
// While paused, the entry remains registered and its schedule advances,
// but execution is skipped. Use ResumeEntry to re-enable execution.
//
// Pausing an already-paused entry is a no-op (returns nil).
//
// Returns ErrEntryNotFound if no entry with the given id exists.
func (c *Cron) PauseEntry(id EntryID) error {
	return c.setPausedState(id, true)
}

// PauseEntryByName temporarily suspends the entry identified by its Name.
// Lookup is O(1) via the internal name index.
//
// Returns ErrEntryNotFound if no entry with the given name exists.
func (c *Cron) PauseEntryByName(name string) error {
	e := c.EntryByName(name)
	if !e.Valid() {
		return ErrEntryNotFound
	}
	return c.setPausedState(e.ID, true)
}

// ResumeEntry re-enables execution of a previously paused entry.
// The entry's schedule is preserved; it will execute at its next scheduled time.
//
// Resuming an already-active entry is a no-op (returns nil).
//
// Returns ErrEntryNotFound if no entry with the given id exists.
func (c *Cron) ResumeEntry(id EntryID) error {
	return c.setPausedState(id, false)
}

// ResumeEntryByName re-enables execution of a previously paused entry
// identified by its Name. Lookup is O(1) via the internal name index.
//
// Returns ErrEntryNotFound if no entry with the given name exists.
func (c *Cron) ResumeEntryByName(name string) error {
	e := c.EntryByName(name)
	if !e.Valid() {
		return ErrEntryNotFound
	}
	return c.setPausedState(e.ID, false)
}

// setPausedState sends a pause/resume request through the run loop (when
// running) or applies it directly (when stopped). This is the shared
// implementation for PauseEntry and ResumeEntry.
func (c *Cron) setPausedState(id EntryID, pause bool) error {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	request := pauseRequest{id: id, pause: pause}
	if c.running {
		req := makeReq[pauseRequest, error](request)
		c.pause <- req
		return <-req.reply
	}
	return c.setPaused(&request)
}

// triggerEntry immediately executes the entry with the given ID.
// Must be called only from the run loop.
func (c *Cron) triggerEntry(req triggerRequest) error {
	entry, found := c.entryIndex[req.id]
	if !found {
		return ErrEntryNotFound
	}
	if entry.Paused {
		return ErrEntryPaused
	}

	now := c.now()
	info := RunInfo{ScheduledTime: now, Trigger: TriggerManual}
	if req.info != nil {
		info = *req.info
	}

	// If this entry has dependents, start a workflow execution.
	if len(c.parentToChildren[entry.ID]) > 0 {
		c.startWorkflowExecution(entry, info.ScheduledTime, info.Trigger)
	} else {
		c.startJob(entry.entryCtx, entry.running, entry.ID, entry.Job, entry.WrappedJob, info)
	}
	entry.Prev = now
	c.postDispatchTriggered(entry, now)
	return nil
}

// TriggerEntry immediately executes the entry with the given ID, regardless
// of its schedule. The entry's middleware chain (Recover, SkipIfStillRunning,
// etc.) is applied as usual. This works on both triggered (@triggered) and
// regularly scheduled entries — providing a "run now" capability for any entry.
//
// The scheduler must be running; returns ErrNotRunning otherwise.
// Returns ErrEntryPaused if the entry is paused.
// Returns ErrEntryNotFound if no entry with the given ID exists.
//
// Example:
//
//	id, _ := c.AddFunc("@triggered", deploy, cron.WithName("deploy"))
//	c.Start()
//	c.TriggerEntry(id) // Run on demand
func (c *Cron) TriggerEntry(id EntryID) error {
	return c.sendTrigger(triggerRequest{id: id})
}

// TriggerEntryWithInfo immediately executes the entry with the given ID, like
// TriggerEntry, but the invocation carries the given RunInfo instead of
// TriggerManual and the current time: RunInfoFromContext and the OnJobStart
// hook report info.ScheduledTime and info.Trigger.
//
// It lets a caller that keeps its own schedule state start a run for a time
// it decided on, such as a catch-up for a fire missed while the process was
// down, and recognize that run when it arrives. A zero ScheduledTime means the
// current time.
//
// Returns ErrInvalidRunInfo if info.Trigger is not a valid TriggerKind, and
// otherwise the errors of TriggerEntry.
//
//	missed := time.Date(2026, 10, 25, 2, 0, 0, 0, time.UTC)
//	err := c.TriggerEntryWithInfo(id, cron.RunInfo{ScheduledTime: missed, Trigger: cron.TriggerCatchUp})
func (c *Cron) TriggerEntryWithInfo(id EntryID, info RunInfo) error {
	if !info.Trigger.Valid() {
		return fmt.Errorf("%w: trigger kind %v", ErrInvalidRunInfo, info.Trigger)
	}
	if info.ScheduledTime.IsZero() {
		info.ScheduledTime = c.now()
	}
	return c.sendTrigger(triggerRequest{id: id, info: &info})
}

// sendTrigger hands a trigger request to the run loop.
func (c *Cron) sendTrigger(tr triggerRequest) error {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if !c.running {
		return ErrNotRunning
	}
	req := makeReq[triggerRequest, error](tr)
	c.trigger <- req
	return <-req.reply
}

// TriggerEntryByName immediately executes the entry identified by its Name.
// Lookup is O(1) via the internal name index.
//
// Returns ErrNotRunning if the scheduler is not running.
// Returns ErrEntryPaused if the entry is paused.
// Returns ErrEntryNotFound if no entry with the given name exists.
//
// Example:
//
//	c.AddFunc("@triggered", deploy, cron.WithName("deploy"))
//	c.Start()
//	c.TriggerEntryByName("deploy") // Run on demand
func (c *Cron) TriggerEntryByName(name string) error {
	e := c.EntryByName(name)
	if !e.Valid() {
		return ErrEntryNotFound
	}
	return c.TriggerEntry(e.ID)
}

// TriggerEntryWithInfoByName is the named variant of TriggerEntryWithInfo.
// Returns ErrEntryNotFound if no entry with the given name exists.
func (c *Cron) TriggerEntryWithInfoByName(name string, info RunInfo) error {
	e := c.EntryByName(name)
	if !e.Valid() {
		return ErrEntryNotFound
	}
	return c.TriggerEntryWithInfo(e.ID, info)
}

// extractName applies JobOptions to a temporary Entry and returns the Name.
func extractName(opts []JobOption) string {
	var e Entry
	for _, opt := range opts {
		probeOption(opt, &e)
	}
	return e.Name
}

// probeOption applies opt to the temporary Entry of extractName. That Entry has
// no Schedule yet, so an option that reads one panics here. It ignores the panic,
// and a nil option's too: the option runs again on the real Entry.
func probeOption(opt JobOption, e *Entry) {
	defer func() { _ = recover() }()
	opt(e)
}

// UpsertJob creates or updates a named job entry. If an entry with the given
// name already exists, its schedule and job are atomically replaced via
// UpdateEntry. If no entry with that name exists, a new one is created via
// AddJob. The name is determined from the opts; a WithName option is required.
//
// On an update, the options passed are applied to the existing entry in the
// same step, as on a create. A field whose option is not passed keeps its
// value: an update with only WithName leaves the tags, priority, Prev and
// paused state as they are. An option takes effect where the scheduler reads
// it: WithRunImmediately runs the job once more as soon as the scheduler is
// running, WithPaused pauses the entry, and WithMissedPolicy and WithPrev
// matter for the catch-up when the scheduler starts.
//
// This eliminates the common "try update, fallback to add" boilerplate pattern:
//
//	// Before (manual upsert):
//	if err := c.UpdateEntryJobByName(name, spec, job); errors.Is(err, cron.ErrEntryNotFound) {
//	    c.AddJob(spec, job, cron.WithName(name))
//	}
//
//	// After:
//	c.UpsertJob(spec, job, cron.WithName(name))
//
// Returns:
//   - ErrNameRequired if no WithName option is provided
//   - Parse errors if spec is invalid for the configured parser
//   - ErrMaxEntriesReached if creating a new entry would exceed the limit
func (c *Cron) UpsertJob(spec string, cmd Job, opts ...JobOption) (EntryID, error) {
	name := extractName(opts)
	if name == "" {
		return 0, ErrNameRequired
	}

	schedule, err := c.parseNamed(spec, name)
	if err != nil {
		return 0, err
	}

	return c.upsertScheduled(name, schedule, cmd, opts)
}

// upsertScheduled implements the create-or-update logic for UpsertJob.
// It first attempts to update an existing entry; on ErrEntryNotFound it
// falls through to create.
func (c *Cron) upsertScheduled(name string, schedule Schedule, cmd Job, opts []JobOption) (EntryID, error) {
	// Try update first (entry exists)
	e := c.EntryByName(name)
	if e.Valid() {
		err := c.updateEntry(updateScheduleRequest{id: e.ID, schedule: schedule, job: cmd, opts: opts})
		if !errors.Is(err, ErrEntryNotFound) {
			return e.ID, err
		}
		// Entry was removed between lookup and update — fall through to add
	}

	// Entry doesn't exist — create it
	return c.ScheduleJob(schedule, cmd, opts...)
}

// DrainAndUpsertJob is the windowless variant of UpsertJob. For an existing
// named entry it pauses the entry, waits for any in-flight invocation to
// finish, replaces the schedule and job, then restores the entry's prior
// paused state. Pausing before the drain guarantees the old schedule cannot
// fire again between the wait and the replacement — closing the stale-fire
// window that exists with the two-step WaitForJobByName + UpsertJob sequence:
//
//	// Two-step: a tick can still fire the OLD schedule between these calls.
//	c.WaitForJobByName(name)
//	c.UpsertJob(spec, job, cron.WithName(name))
//
//	// Windowless: no invocation can start under the stale schedule.
//	c.DrainAndUpsertJob(spec, job, cron.WithName(name))
//
// If no entry with the given name exists, the job is created via ScheduleJob;
// with no stale schedule there is no window to close.
//
// On an update, the options passed are applied as described for UpsertJob.
// The entry stays paused afterwards if it was paused before the call or if
// the options include WithPaused.
//
// The call blocks for as long as the in-flight invocation runs. It does not
// hold any cron lock while draining, so it never blocks the run loop or other
// mutators. It is NOT atomic against other concurrent mutators of the same
// entry (Remove, Resume, Trigger): those are handled gracefully but fall
// outside the no-stale-fire guarantee.
//
// Returns:
//   - ErrNameRequired if no WithName option is provided
//   - ErrNilJob if cmd is nil and a matching entry exists (use UpdateSchedule
//     to change only the schedule)
//   - Parse errors if spec is invalid for the configured parser
//   - ErrMaxEntriesReached if creating a new entry would exceed the limit
func (c *Cron) DrainAndUpsertJob(spec string, cmd Job, opts ...JobOption) (EntryID, error) {
	name := extractName(opts)
	if name == "" {
		return 0, ErrNameRequired
	}

	schedule, err := c.parseNamed(spec, name)
	if err != nil {
		return 0, err
	}

	// Resolve the existing entry once: capture its ID — the swap targets the ID
	// rather than the name, so a name reused by another entry cannot cause an
	// ABA — and its prior paused state, so the restore respects caller intent.
	e := c.EntryByName(name)
	if !e.Valid() {
		// No existing entry => no stale schedule => no window. Just create.
		return c.ScheduleJob(schedule, cmd, opts...)
	}
	// Fail fast: with an existing entry, a nil job would only fail at the swap
	// (UpdateEntry => ErrNilJob) — after needlessly pausing and draining it.
	if cmd == nil {
		return 0, ErrNilJob
	}
	id := e.ID
	wasPaused := e.Paused

	// (1) Pause atomically with respect to the run loop. Once this returns,
	// every subsequent run-loop iteration observes Paused and launches no
	// further invocation under the stale schedule. PauseEntry's only failure
	// mode is ErrEntryNotFound (the entry was removed concurrently) — there is
	// then no stale schedule to replace, so create instead.
	if c.PauseEntry(id) != nil {
		return c.ScheduleJob(schedule, cmd, opts...)
	}

	// (2) Drain the invocation that may already be in flight. The only one
	// possible is a fire the run loop launched in the same iteration just
	// before it read the pause request; its tracker was incremented
	// synchronously before the job goroutine started, so this wait observes and
	// joins it. The run loop never blocks on this wait, so there is no deadlock.
	// Wait by ID (not name) so we drain the exact entry we paused and will swap,
	// even if the name is concurrently reused by a different entry.
	c.WaitForJob(id)

	// (3) Replace schedule and job, restore the prior paused state and apply
	// the options in one run-loop step, so no fire can occur under the stale
	// schedule. The entry is resumed only if the caller had not already paused
	// it; the options run after the resume, so WithPaused keeps it paused.
	// Resuming in the same step keeps a WithRunImmediately run: a separate
	// resume would let the run loop skip that run while the entry is still
	// paused. With a non-nil cmd the only failure mode is ErrEntryNotFound
	// (removed during the drain); create instead, matching the pause path.
	if c.updateEntry(updateScheduleRequest{id: id, schedule: schedule, job: cmd, opts: opts, resume: !wasPaused}) != nil {
		return c.ScheduleJob(schedule, cmd, opts...)
	}
	return id, nil
}

// now returns current time in c location.
// Uses the configured clock (defaults to RealClock).
func (c *Cron) now() time.Time {
	return c.clock.Now().In(c.location)
}

// Stop stops the cron scheduler if it is running; otherwise it does nothing.
// A context is returned so the caller can wait for running jobs to complete.
//
// When Stop is called, the base context is canceled, signaling all running jobs
// that implement JobWithContext to shut down gracefully. Jobs should check
// ctx.Done() and return promptly when canceled.
func (c *Cron) Stop() context.Context {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if c.running {
		c.stop <- struct{}{}
		for _, exec := range c.activeExecutions {
			c.completeWorkflowExecution(exec)
		}
		c.running = false
	}
	// Cancel the base context to signal running jobs to stop
	if c.cancelCtx != nil {
		c.cancelCtx()
		c.cancelCtx = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	waiter := c.jobWaiter
	go func() {
		waiter.Wait()
		cancel()
	}()
	return ctx
}

// IsRunning returns true if the cron scheduler is currently running.
// This can be used for health checks, conditional starts, or debugging.
func (c *Cron) IsRunning() bool {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	return c.running
}

// StopAndWait stops the cron scheduler and blocks until all running jobs complete.
// This is a convenience method equivalent to:
//
//	ctx := c.Stop()
//	<-ctx.Done()
//
// For timeout-based shutdown, use StopWithTimeout() or use Stop() directly:
//
//	ctx := c.Stop()
//	select {
//	case <-ctx.Done():
//	    // All jobs completed
//	case <-time.After(5 * time.Second):
//	    // Timeout - some jobs may still be running
//	}
func (c *Cron) StopAndWait() {
	<-c.Stop().Done()
}

// StopWithTimeout stops the cron scheduler and waits for running jobs to complete
// with a timeout. Returns true if all jobs completed within the timeout,
// false if the timeout was reached and some jobs may still be running.
//
// When the timeout is reached, jobs that implement JobWithContext should already
// have received context cancellation and should be in the process of shutting down.
// Jobs that don't check their context may continue running in the background.
//
// A timeout of zero or negative waits indefinitely (equivalent to StopAndWait).
//
// Example:
//
//	if !c.StopWithTimeout(30 * time.Second) {
//	    log.Println("Warning: some jobs did not complete within 30s")
//	}
func (c *Cron) StopWithTimeout(timeout time.Duration) bool {
	ctx := c.Stop()
	if timeout <= 0 {
		<-ctx.Done()
		return true
	}
	select {
	case <-ctx.Done():
		return true
	case <-time.After(timeout):
		return false
	}
}

// entrySnapshot returns a copy of the current cron entry list, sorted by next execution time.
func (c *Cron) entrySnapshot() []Entry {
	entries := make([]Entry, len(c.entries))
	for i, e := range c.entries {
		entries[i] = e.copy()
	}
	// Sort the snapshot by next execution time (heap internal order is not sorted).
	sortEntriesByTime(entries)
	return entries
}

// sortEntriesByTime sorts entries in place by their Next scheduled execution time.
// Entries with zero time (not scheduled or schedule exhausted) are moved to the
// end of the slice to keep active entries at the front for efficient iteration.
// Entries scheduled for the same time are sorted by their Priority.
func sortEntriesByTime(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		// Zero times sort to the end (highest priority = earliest time)
		if entries[i].Next.IsZero() {
			return false
		}
		if entries[j].Next.IsZero() {
			return true
		}
		if entries[i].Next.Equal(entries[j].Next) {
			// Higher priority entries sort first
			return entries[i].Priority > entries[j].Priority
		}
		return entries[i].Next.Before(entries[j].Next)
	})
}

// tryIncrementEntryCount atomically checks and increments the entry count.
// Returns true if the increment was successful (under limit or unlimited),
// false if the limit has been reached.
// This uses Compare-And-Swap to prevent race conditions where multiple
// concurrent ScheduleJob calls could exceed the maxEntries limit.
func (c *Cron) tryIncrementEntryCount() bool {
	if c.maxEntries <= 0 {
		return true // unlimited
	}
	for {
		current := c.entryCount.Load()
		if int(current) >= c.maxEntries {
			return false
		}
		if c.entryCount.CompareAndSwap(current, current+1) {
			return true
		}
		// CAS failed, another goroutine modified count - retry
	}
}

// removeEntry removes the entry with the given ID from the scheduler.
// It removes the entry from the heap, both index maps, and decrements the entry count.
// If the entry has a name, it is also removed from the nameIndex.
// After removal, it may trigger index map compaction to reclaim memory.
// If the ID is not found, the function returns without error.
//
// IMPORTANT: This function must ONLY be called from:
//   - The run loop (when c.running is true) - owns the data exclusively
//   - Remove() when not running - caller already holds runningMu
//
// This avoids a deadlock where ScheduleJob holds runningMu while sending to c.add,
// and a concurrent run-once job completion tries to acquire runningMu here.
func (c *Cron) removeEntry(id EntryID) *jobTracker {
	entry, ok := c.entryIndex[id]
	if !ok {
		return nil
	}

	// Cancel the per-entry context to signal running jobs for this entry.
	if entry.cancelEntryCtx != nil {
		entry.cancelEntryCtx()
	}

	c.entries.RemoveAt(entry)
	delete(c.entryIndex, id)

	// Remove from nameIndex. No mutex needed:
	// - When running: run loop owns all data exclusively, no concurrent access
	// - When not running: caller (Remove) already holds runningMu
	if entry.Name != "" {
		delete(c.nameIndex, entry.Name)
	}
	c.entryCount.Add(-1)

	c.removeEntryDependencies(id)

	// Track deletions and compact maps when threshold is met.
	// Go maps don't release memory on delete, so we rebuild periodically.
	c.indexDeletions++
	c.maybeCompactIndexes()
	return entry.running
}

// removeEntryDependencies drops every workflow dependency edge in which id is
// the child or a parent. Must be called only where removeEntry may be called.
func (c *Cron) removeEntryDependencies(id EntryID) {
	c.removeEdgesAsChild(id)
	c.removeEdgesAsParent(id)
}

// removeEdgesAsChild drops the edges from id's parents to id.
func (c *Cron) removeEdgesAsChild(id EntryID) {
	deps, ok := c.entryDeps[id]
	if !ok {
		return
	}
	for _, dep := range deps {
		children := c.parentToChildren[dep.ParentID]
		if i := slices.Index(children, id); i >= 0 {
			c.parentToChildren[dep.ParentID] = slices.Delete(children, i, i+1)
		}
		if len(c.parentToChildren[dep.ParentID]) == 0 {
			delete(c.parentToChildren, dep.ParentID)
		}
	}
	delete(c.entryDeps, id)
}

// removeEdgesAsParent drops the edges from id to its children.
func (c *Cron) removeEdgesAsParent(id EntryID) {
	children, ok := c.parentToChildren[id]
	if !ok {
		return
	}
	for _, childID := range children {
		// Remove ALL edges referencing this parent (may have multiple conditions).
		c.entryDeps[childID] = slices.DeleteFunc(c.entryDeps[childID], func(dep Dependency) bool {
			return dep.ParentID == id
		})
		if len(c.entryDeps[childID]) == 0 {
			delete(c.entryDeps, childID)
		}
	}
	delete(c.parentToChildren, id)
}

// indexCompactionThreshold is the minimum number of deletions before considering compaction.
// This avoids compacting maps for low-churn use cases.
const indexCompactionThreshold = 1000

// maybeCompactIndexes rebuilds index maps if deletion count exceeds threshold
// and is proportional to current map size. This reclaims memory from Go's
// map implementation which doesn't shrink on delete.
//
// IMPORTANT: This function must ONLY be called from:
//   - The run loop (when c.running is true) - owns the data exclusively
//   - Remove() when not running - caller already holds runningMu
//
// This avoids a deadlock where ScheduleJob holds runningMu while sending to c.add,
// and a concurrent compaction tries to acquire runningMu here.
func (c *Cron) maybeCompactIndexes() {
	// Only compact if we've deleted enough entries AND the deletion count
	// is significant relative to remaining entries. This avoids rebuilding
	// huge maps for small numbers of deletions.
	if c.indexDeletions < indexCompactionThreshold {
		return
	}
	currentSize := len(c.entryIndex)
	if currentSize > 0 && c.indexDeletions <= currentSize {
		return
	}

	// Rebuild entryIndex
	newEntryIndex := make(map[EntryID]*Entry, currentSize)
	maps.Copy(newEntryIndex, c.entryIndex)
	c.entryIndex = newEntryIndex

	// Rebuild nameIndex. No mutex needed:
	// - When running: run loop owns all data exclusively, no concurrent access
	// - When not running: caller (Remove) already holds runningMu
	newNameIndex := make(map[string]*Entry, len(c.nameIndex))
	maps.Copy(newNameIndex, c.nameIndex)
	c.nameIndex = newNameIndex

	c.indexDeletions = 0
}

// addDependencyDirect adds a dependency edge directly.
// Caller must hold runningMu or be in the run loop.
func (c *Cron) addDependencyDirect(child, parent EntryID, condition TriggerCondition) error {
	if !condition.Valid() {
		return ErrInvalidCondition
	}
	if _, ok := c.entryIndex[child]; !ok {
		return ErrEntryNotFound
	}
	if _, ok := c.entryIndex[parent]; !ok {
		return ErrEntryNotFound
	}
	if hasCycle(c.entryDeps, child, parent) {
		return ErrCycleDetected
	}
	// Idempotent: skip if edge already exists.
	for _, dep := range c.entryDeps[child] {
		if dep.ParentID == parent && dep.Condition == condition {
			return nil
		}
	}
	c.entryDeps[child] = append(c.entryDeps[child], Dependency{ParentID: parent, Condition: condition})
	// Ensure each child appears at most once per parent in parentToChildren.
	children := c.parentToChildren[parent]
	if !slices.Contains(children, child) {
		c.parentToChildren[parent] = append(children, child)
	}
	return nil
}

// removeDependencyDirect removes a dependency edge directly.
// Caller must hold runningMu or be in the run loop.
func (c *Cron) removeDependencyDirect(child, parent EntryID) {
	// Remove ALL dependency edges between child and parent (there may be
	// multiple conditions, e.g. OnSuccess + OnFailure).
	c.entryDeps[child] = slices.DeleteFunc(c.entryDeps[child], func(dep Dependency) bool {
		return dep.ParentID == parent
	})
	if len(c.entryDeps[child]) == 0 {
		delete(c.entryDeps, child)
	}
	// Remove child from parentToChildren since all edges are gone.
	children := c.parentToChildren[parent]
	for i, cid := range children {
		if cid == child {
			c.parentToChildren[parent] = slices.Delete(children, i, i+1)
			break
		}
	}
	if len(c.parentToChildren[parent]) == 0 {
		delete(c.parentToChildren, parent)
	}
}

// AddDependency adds a dependency edge: child waits for parent with the given condition.
func (c *Cron) AddDependency(child, parent EntryID, condition TriggerCondition) error {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if !c.running {
		return c.addDependencyDirect(child, parent, condition)
	}
	req := makeReq[addDepRequest, error](addDepRequest{childID: child, parentID: parent, condition: condition})
	c.addDep <- req
	return <-req.reply
}

// AddDependencyByName is the name-based variant of AddDependency.
func (c *Cron) AddDependencyByName(child, parent string, condition TriggerCondition) error {
	ce := c.EntryByName(child)
	if !ce.Valid() {
		return ErrEntryNotFound
	}
	pe := c.EntryByName(parent)
	if !pe.Valid() {
		return ErrEntryNotFound
	}
	return c.AddDependency(ce.ID, pe.ID, condition)
}

// RemoveDependency removes a dependency edge between child and parent.
func (c *Cron) RemoveDependency(child, parent EntryID) error {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if !c.running {
		c.removeDependencyDirect(child, parent)
		return nil
	}
	req := makeReq[removeDepRequest, error](removeDepRequest{childID: child, parentID: parent})
	c.removeDep <- req
	return <-req.reply
}

// RemoveDependencyByName is the name-based variant of RemoveDependency.
func (c *Cron) RemoveDependencyByName(child, parent string) error {
	ce := c.EntryByName(child)
	if !ce.Valid() {
		return ErrEntryNotFound
	}
	pe := c.EntryByName(parent)
	if !pe.Valid() {
		return ErrEntryNotFound
	}
	return c.RemoveDependency(ce.ID, pe.ID)
}

// Dependencies returns the dependency edges for an entry.
func (c *Cron) Dependencies(id EntryID) []Dependency {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if !c.running {
		return slices.Clone(c.entryDeps[id])
	}
	req := makeReq[EntryID, []Dependency](id)
	c.queryDeps <- req
	return <-req.reply
}

// DependenciesByName is the name-based variant of Dependencies.
func (c *Cron) DependenciesByName(name string) []Dependency {
	e := c.EntryByName(name)
	if !e.Valid() {
		return []Dependency{}
	}
	return c.Dependencies(e.ID)
}

// WorkflowStatus returns the execution state for the given workflow execution ID.
// It searches active executions first, then completed executions.
// Returns nil if no execution with the given ID exists.
func (c *Cron) WorkflowStatus(executionID string) *WorkflowExecution {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if !c.running {
		for _, exec := range c.completedExecutions {
			if exec.ID == executionID {
				return exec.clone()
			}
		}
		return nil
	}
	req := makeReq[string, *WorkflowExecution](executionID)
	c.queryWorkflow <- req
	return <-req.reply
}

// ActiveWorkflows returns copies of all in-progress workflow executions.
// Returns an empty slice if no workflows are currently executing.
func (c *Cron) ActiveWorkflows() []WorkflowExecution {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if !c.running {
		// Stop archives every active execution before releasing runningMu.
		return []WorkflowExecution{}
	}
	replyChan := make(chan []WorkflowExecution, 1)
	c.queryActiveWorkflows <- replyChan
	return <-replyChan
}

// AddWorkflow validates and registers all steps of a Workflow atomically.
// It parses all specs, checks for duplicate names, validates the DAG structure
// (no cycles, at most one final step, all After references exist), and then
// registers all entries via AddJob and wires dependency edges via AddDependency.
// On any failure, already-registered entries are rolled back.
//
// Failure model: the workflow engine detects job failure via panics. Since
// Job.Run() has no return value, steps that need to signal errors should use
// FuncErrorJob (which converts errors to panics) or wrappers like RetryOnError
// / RetryWithBackoff. The Recover wrapper is workflow-aware and re-panics in
// workflow context so failures propagate correctly.
//
// Returns:
//   - ErrEmptyWorkflow if the workflow has no steps
//   - ErrMultipleFinalSteps if more than one step is marked Final
//   - ErrUnknownStep if a step references an unknown parent via After
//   - ErrCycleDetected if the step dependencies form a cycle
//   - ErrDuplicateName if a step name conflicts with an existing entry
//   - Parse errors if any spec is invalid for the configured parser
func (c *Cron) AddWorkflow(w *Workflow) error {
	if err := w.validate(); err != nil {
		return err
	}

	// Validate all specs parse with this Cron's parser.
	for _, s := range w.steps {
		if _, err := c.parseNamed(s.spec, s.name); err != nil {
			return err
		}
	}

	// Check for duplicate names against existing entries.
	for _, s := range w.steps {
		if e := c.EntryByName(s.name); e.Valid() {
			return ErrDuplicateName
		}
	}

	return c.registerWorkflowSteps(w)
}

// registerWorkflowSteps registers all workflow entries and wires dependency edges.
// On any failure, already-registered entries are rolled back.
func (c *Cron) registerWorkflowSteps(w *Workflow) error {
	registeredIDs := make(map[string]EntryID, len(w.steps))
	registeredOrder := make([]string, 0, len(w.steps))

	rollback := func() {
		for _, name := range registeredOrder {
			c.Remove(registeredIDs[name])
		}
	}

	for _, s := range w.steps {
		id, err := c.AddJob(s.spec, s.job, WithName(s.name))
		if err != nil {
			rollback()
			return err
		}
		registeredIDs[s.name] = id
		registeredOrder = append(registeredOrder, s.name)
	}

	for _, s := range w.steps {
		for _, dep := range s.deps {
			if err := c.AddDependency(registeredIDs[s.name], registeredIDs[dep.parentName], dep.condition); err != nil {
				rollback()
				return err
			}
		}
	}

	return nil
}

// EntryByName returns a snapshot of the entry with the given name,
// or an invalid Entry (Entry.Valid() == false) if not found.
//
// This operation is O(1) in all cases using the internal name index.
func (c *Cron) EntryByName(name string) Entry {
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	if c.running {
		// When running, use dedicated lookup channel for O(1) access
		replyChan := make(chan Entry, 1)
		c.nameLookup <- nameLookupRequest{name: name, reply: replyChan}
		return <-replyChan
	}
	// When not running, use direct map lookup (O(1))
	entry, ok := c.nameIndex[name]
	if ok {
		return entry.copy()
	}
	return Entry{}
}

// EntriesByTag returns snapshots of all entries that have the given tag.
// Returns an empty slice if no entries match.
func (c *Cron) EntriesByTag(tag string) []Entry {
	var result []Entry
	for _, entry := range c.Entries() {
		if slices.Contains(entry.Tags, tag) {
			result = append(result, entry)
		}
	}
	return result
}

// RemoveByName removes the entry with the given name.
// Returns true if an entry was removed, false if no entry had that name.
func (c *Cron) RemoveByName(name string) bool {
	entry := c.EntryByName(name)
	if !entry.Valid() {
		return false
	}
	c.Remove(entry.ID)
	return true
}

// RemoveByTag removes all entries that have the given tag.
// Returns the number of entries removed.
func (c *Cron) RemoveByTag(tag string) int {
	entries := c.EntriesByTag(tag)
	for _, entry := range entries {
		c.Remove(entry.ID)
	}
	return len(entries)
}

// WaitForJob blocks until all currently-running invocations of the given
// entry complete. Returns immediately if the entry is not currently running
// or if the entry does not exist.
//
// This is useful for graceful job replacement: callers can wait for the
// current execution to finish before replacing the job via UpsertJob or
// UpdateEntry.
//
//	cr.WaitForJob(id)
//	cr.UpsertJob(newSpec, newJob, WithName("my-job"))
func (c *Cron) WaitForJob(id EntryID) {
	e := c.Entry(id)
	if !e.Valid() || e.running == nil {
		return
	}
	e.running.wait()
}

// WaitForJobByName blocks until all currently-running invocations of the
// named entry complete. Returns immediately if the entry is not currently
// running or if no entry has the given name.
//
//	cr.WaitForJobByName("my-job")
//	cr.UpsertJob(newSpec, newJob, WithName("my-job"))
func (c *Cron) WaitForJobByName(name string) {
	e := c.EntryByName(name)
	if !e.Valid() || e.running == nil {
		return
	}
	e.running.wait()
}

// IsJobRunning reports whether the entry with the given ID has any
// invocations currently in flight. Returns false if the entry does not exist.
func (c *Cron) IsJobRunning(id EntryID) bool {
	e := c.Entry(id)
	if !e.Valid() || e.running == nil {
		return false
	}
	return e.running.isRunning()
}

// IsJobRunningByName reports whether the named entry has any invocations
// currently in flight. Returns false if no entry has the given name.
func (c *Cron) IsJobRunningByName(name string) bool {
	e := c.EntryByName(name)
	if !e.Valid() || e.running == nil {
		return false
	}
	return e.running.isRunning()
}

// IsEntryPaused reports whether the entry with the given ID is currently paused.
// Returns false if the entry does not exist.
func (c *Cron) IsEntryPaused(id EntryID) bool {
	return c.Entry(id).Paused
}

// IsEntryPausedByName reports whether the named entry is currently paused.
// Returns false if no entry has the given name.
func (c *Cron) IsEntryPausedByName(name string) bool {
	return c.EntryByName(name).Paused
}
