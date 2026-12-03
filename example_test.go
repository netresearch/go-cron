// Copyright (c) 2025-2026 Netresearch DTT GmbH
// SPDX-License-Identifier: MIT

package cron_test

import (
	"context"
	"fmt"
	"log"
	"time"

	cron "github.com/lufox-digital/go-cron"
)

// This example demonstrates basic cron usage.
func Example() {
	c := cron.New()

	// Add a job that runs every minute
	c.AddFunc("* * * * *", func() {
		fmt.Println("Every minute")
	})

	// Start the scheduler
	c.Start()

	// Stop the scheduler when done
	c.Stop()
	// Output:
}

// This example demonstrates creating a new Cron instance with default settings.
func ExampleNew() {
	c := cron.New()

	c.AddFunc("@hourly", func() {
		fmt.Println("Every hour")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates using WithSeconds to enable second-granularity scheduling.
func ExampleNew_withSeconds() {
	// Enable seconds field (Quartz-style 6-field expressions)
	c := cron.New(cron.WithSeconds())

	// Run every 30 seconds
	c.AddFunc("*/30 * * * * *", func() {
		fmt.Println("Every 30 seconds")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates timezone-aware scheduling.
func ExampleNew_withLocation() {
	nyc, _ := time.LoadLocation("America/New_York")
	c := cron.New(cron.WithLocation(nyc))

	// Run at 9 AM New York time
	c.AddFunc("0 9 * * *", func() {
		fmt.Println("Good morning, New York!")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates adding a function to the cron scheduler.
func ExampleCron_AddFunc() {
	c := cron.New()

	// Standard 5-field cron expression
	_, err := c.AddFunc("30 * * * *", func() {
		fmt.Println("Every hour at minute 30")
	})
	if err != nil {
		log.Fatal(err)
	}

	// Using predefined schedule
	_, err = c.AddFunc("@daily", func() {
		fmt.Println("Once a day at midnight")
	})
	if err != nil {
		log.Fatal(err)
	}

	// Using interval
	_, err = c.AddFunc("@every 1h30m", func() {
		fmt.Println("Every 1.5 hours")
	})
	if err != nil {
		log.Fatal(err)
	}

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates inline timezone specification.
func ExampleCron_AddFunc_timezone() {
	c := cron.New()

	// Specify timezone inline with CRON_TZ prefix
	c.AddFunc("CRON_TZ=Asia/Tokyo 0 9 * * *", func() {
		fmt.Println("Good morning, Tokyo!")
	})

	// Legacy TZ prefix is also supported
	c.AddFunc("TZ=Europe/London 0 17 * * *", func() {
		fmt.Println("Good evening, London!")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates implementing the Job interface for complex job logic.
func ExampleCron_AddJob() {
	c := cron.New()

	// Define a job type
	type cleanupJob struct {
		name string
	}

	// Implement the Job interface
	job := &cleanupJob{name: "temp files"}

	// AddJob accepts any type implementing cron.Job
	_, err := c.AddJob("0 0 * * *", cron.FuncJob(func() {
		fmt.Printf("Cleaning up %s\n", job.name)
	}))
	if err != nil {
		log.Fatal(err)
	}

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates using job wrappers (middleware) with WithChain.
func ExampleWithChain() {
	// Create cron with job wrappers applied to all jobs
	c := cron.New(
		cron.WithChain(
			// Recover from panics and log them
			cron.Recover(cron.DefaultLogger),
			// Skip job execution if the previous run hasn't completed
			cron.SkipIfStillRunning(cron.DefaultLogger),
		),
	)

	c.AddFunc("* * * * *", func() {
		fmt.Println("This job is protected by Recover and SkipIfStillRunning")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates wrapping individual jobs with chains.
func ExampleNewChain() {
	c := cron.New()

	// Create a chain for specific jobs
	chain := cron.NewChain(
		cron.DelayIfStillRunning(cron.DefaultLogger),
	)

	// Wrap a job with the chain
	wrappedJob := chain.Then(cron.FuncJob(func() {
		fmt.Println("This job will queue if still running")
	}))

	c.Schedule(cron.Every(time.Minute), wrappedJob)
	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates checking if the scheduler is running.
func ExampleCron_IsRunning() {
	c := cron.New()

	fmt.Printf("Before Start: %v\n", c.IsRunning())
	c.Start()
	fmt.Printf("After Start: %v\n", c.IsRunning())
	c.Stop()
	fmt.Printf("After Stop: %v\n", c.IsRunning())
	// Output:
	// Before Start: false
	// After Start: true
	// After Stop: false
}

// This example demonstrates WithPrev to preserve previous execution time.
// This is useful for schedule migration or detecting missed executions.
func ExampleWithPrev() {
	c := cron.New()
	defer c.Stop()

	// Simulate migrating a job from another scheduler
	// Set the previous execution time to preserve history
	lastRun := time.Date(2025, 1, 1, 9, 0, 0, 0, time.UTC)
	id, _ := c.AddFunc("@hourly", func() {
		fmt.Println("Running hourly job")
	}, cron.WithPrev(lastRun))

	entry := c.Entry(id)
	fmt.Printf("Previous run preserved: %v\n", entry.Prev.Equal(lastRun))
	// Output: Previous run preserved: true
}

// This example demonstrates WithRunImmediately to run a job once at registration.
// The job runs immediately, then follows the normal schedule.
func ExampleWithRunImmediately() {
	c := cron.New()

	done := make(chan struct{})
	c.AddFunc("@hourly", func() {
		fmt.Println("Job executed immediately")
		close(done)
	}, cron.WithRunImmediately())

	c.Start()
	<-done // Wait for job to complete
	c.Stop()

	fmt.Println("Done")
	// Output:
	// Job executed immediately
	// Done
}

// This example demonstrates combining WithPrev and WithRunImmediately.
// This is useful for process restarts where you want to preserve history
// but also ensure the job runs immediately after restart.
func ExampleWithPrev_combinedWithRunImmediately() {
	c := cron.New()

	lastRun := time.Date(2025, 1, 1, 9, 0, 0, 0, time.UTC)
	done := make(chan struct{})
	id, _ := c.AddFunc("@hourly", func() {
		fmt.Println("Job ran")
		close(done)
	}, cron.WithPrev(lastRun), cron.WithRunImmediately())

	entry := c.Entry(id)
	fmt.Printf("Prev preserved: %v\n", entry.Prev.Equal(lastRun))

	c.Start()
	<-done // Wait for job to complete
	c.Stop()

	fmt.Println("Both options work together")
	// Output:
	// Prev preserved: true
	// Job ran
	// Both options work together
}

// This example demonstrates retrieving all scheduled entries.
func ExampleCron_Entries() {
	c := cron.New()

	c.AddFunc("0 * * * *", func() { fmt.Println("hourly") })
	c.AddFunc("0 0 * * *", func() { fmt.Println("daily") })

	c.Start()
	defer c.Stop()

	// Get all entries
	entries := c.Entries()
	fmt.Printf("Number of jobs: %d\n", len(entries))
	// Output: Number of jobs: 2
}

// This example demonstrates removing a scheduled job.
func ExampleCron_Remove() {
	c := cron.New()

	// AddFunc returns an entry ID
	entryID, _ := c.AddFunc("* * * * *", func() {
		fmt.Println("This will be removed")
	})

	c.Start()
	defer c.Stop()

	// Remove the job using its ID
	c.Remove(entryID)

	fmt.Printf("Jobs after removal: %d\n", len(c.Entries()))
	// Output: Jobs after removal: 0
}

// This example demonstrates graceful shutdown with job completion.
func ExampleCron_Stop() {
	c := cron.New()

	c.AddFunc("* * * * *", func() {
		time.Sleep(time.Second)
		fmt.Println("Job completed")
	})

	c.Start()

	// Stop returns a context that completes when all running jobs finish
	ctx := c.Stop()

	// Wait for running jobs to complete
	<-ctx.Done()
	fmt.Println("All jobs completed")
	// Output: All jobs completed
}

// This example demonstrates creating a constant delay schedule.
func ExampleEvery() {
	c := cron.New()

	// Run every 5 minutes
	c.Schedule(cron.Every(5*time.Minute), cron.FuncJob(func() {
		fmt.Println("Every 5 minutes")
	}))

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates parsing a cron expression.
func ExampleParseStandard() {
	schedule, err := cron.ParseStandard("0 9 * * MON-FRI")
	if err != nil {
		log.Fatal(err)
	}

	// Get the next scheduled time
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) // Wednesday
	next := schedule.Next(now)
	fmt.Printf("Next run: %s\n", next.Format("Mon 15:04"))
	// Output: Next run: Wed 09:00
}

// This example demonstrates that Sunday can be specified as either 0 or 7
// in the day-of-week field, matching traditional cron behavior.
func ExampleParseStandard_sundayFormats() {
	// Both "0" and "7" represent Sunday
	schedSun0, _ := cron.ParseStandard("0 9 * * 0") // Sunday as 0
	schedSun7, _ := cron.ParseStandard("0 9 * * 7") // Sunday as 7

	// Start from Saturday
	saturday := time.Date(2025, 1, 4, 0, 0, 0, 0, time.UTC) // Saturday

	// Both find the same Sunday
	next0 := schedSun0.Next(saturday)
	next7 := schedSun7.Next(saturday)

	fmt.Printf("Using 0: %s\n", next0.Format("Mon Jan 2"))
	fmt.Printf("Using 7: %s\n", next7.Format("Mon Jan 2"))
	fmt.Printf("Same day: %v\n", next0.Equal(next7))
	// Output:
	// Using 0: Sun Jan 5
	// Using 7: Sun Jan 5
	// Same day: true
}

// This example demonstrates using 7 in day-of-week ranges.
// The range "5-7" means Friday through Sunday.
func ExampleParseStandard_weekendRange() {
	// "5-7" covers Friday(5), Saturday(6), Sunday(7->0)
	schedule, _ := cron.ParseStandard("0 10 * * 5-7")

	// Start from Wednesday
	wednesday := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	next := schedule.Next(wednesday)
	fmt.Printf("Next after Wed: %s\n", next.Format("Mon"))

	next = schedule.Next(next)
	fmt.Printf("Then: %s\n", next.Format("Mon"))

	next = schedule.Next(next)
	fmt.Printf("Then: %s\n", next.Format("Mon"))
	// Output:
	// Next after Wed: Fri
	// Then: Sat
	// Then: Sun
}

// This example demonstrates verbose logging for debugging.
func ExampleVerbosePrintfLogger() {
	logger := cron.VerbosePrintfLogger(log.Default())

	c := cron.New(cron.WithLogger(logger))

	c.AddFunc("@hourly", func() {
		fmt.Println("hourly job")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates the Timeout wrapper and its limitations.
// Note: Timeout uses an "abandonment model" - the job continues running
// in the background even after the timeout is reached.
func ExampleTimeout() {
	logger := cron.DefaultLogger

	c := cron.New(cron.WithChain(
		// Jobs that exceed 30 seconds will be "abandoned" (wrapper returns,
		// but the goroutine keeps running until the job completes naturally)
		cron.Timeout(logger, 30*time.Second),
		// Recover panics from timed-out jobs
		cron.Recover(logger),
	))

	c.AddFunc("@hourly", func() {
		// This job may run longer than 30 seconds.
		// If it does, the timeout wrapper will return early and log an error,
		// but this goroutine continues until completion.
		fmt.Println("Starting long job")
		time.Sleep(45 * time.Second) // Exceeds timeout
		fmt.Println("Job completed (even after timeout)")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates a job pattern that supports true cancellation
// using channels. This approach works well for simple cancellation needs.
func ExampleTimeout_cancellable() {
	// CancellableWorker demonstrates a job that can be cleanly canceled
	type CancellableWorker struct {
		cancel chan struct{}
		done   chan struct{}
	}

	worker := &CancellableWorker{
		cancel: make(chan struct{}),
		done:   make(chan struct{}),
	}

	c := cron.New()

	// Wrap the worker in a FuncJob
	c.Schedule(cron.Every(time.Minute), cron.FuncJob(func() {
		defer close(worker.done)
		for range 100 {
			select {
			case <-worker.cancel:
				fmt.Println("Job canceled cleanly")
				return
			default:
				// Do a small chunk of work
				time.Sleep(100 * time.Millisecond)
			}
		}
		fmt.Println("Job completed normally")
	}))

	c.Start()

	// Later, to cancel the job:
	// close(worker.cancel)
	// <-worker.done  // Wait for clean shutdown

	defer c.Stop()
	// Output:
}

// This example demonstrates the recommended pattern for cancellable jobs
// using context.Context. This is the idiomatic Go approach for jobs that
// need to respect cancellation signals, especially when calling external
// services or performing long-running operations.
func ExampleTimeout_withContext() {
	// ContextAwareJob wraps job execution with context-based cancellation.
	// This pattern is recommended when jobs make external calls (HTTP, DB, etc.)
	// that accept context for cancellation.
	type ContextAwareJob struct {
		ctx    context.Context
		cancel context.CancelFunc
	}

	// Create a job with its own cancellation context
	ctx, cancel := context.WithCancel(context.Background())
	job := &ContextAwareJob{ctx: ctx, cancel: cancel}

	c := cron.New()

	c.Schedule(cron.Every(time.Minute), cron.FuncJob(func() {
		// Create a timeout context for this execution
		execCtx, execCancel := context.WithTimeout(job.ctx, 30*time.Second)
		defer execCancel()

		// Use NewTimer instead of time.After to avoid timer leak on early return
		workTimer := time.NewTimer(10 * time.Second)
		defer workTimer.Stop()

		// Simulate work that respects context cancellation
		select {
		case <-execCtx.Done():
			if execCtx.Err() == context.DeadlineExceeded {
				fmt.Println("Job timed out")
			} else {
				fmt.Println("Job canceled")
			}
			return
		case <-workTimer.C:
			// Simulated work completed
			fmt.Println("Job completed successfully")
		}
	}))

	c.Start()

	// To gracefully shutdown:
	// job.cancel()  // Signal cancellation to all running jobs
	// c.Stop()      // Stop scheduling new jobs

	defer c.Stop()
	// Output:
}

// This example demonstrates using observability hooks for metrics collection.
// In production, you would integrate with Prometheus, StatsD, or similar systems.
func ExampleWithObservability() {
	var jobsStarted, jobsCompleted int

	hooks := cron.ObservabilityHooks{
		OnJobStart: func(id cron.EntryID, name string, scheduled time.Time) {
			// In production: prometheus.Counter.Inc()
			jobsStarted++
		},
		OnJobComplete: func(id cron.EntryID, name string, duration time.Duration, recovered any) {
			// In production: prometheus.Histogram.Observe(duration.Seconds())
			jobsCompleted++
		},
		OnSchedule: func(id cron.EntryID, name string, nextRun time.Time) {
			// In production: prometheus.Gauge.Set(nextRun.Unix())
		},
	}

	c := cron.New(cron.WithObservability(hooks))

	c.AddFunc("@hourly", func() {
		// Job logic here
	})

	c.Start()
	c.Stop()

	fmt.Println("Hooks configured successfully")
	// Output: Hooks configured successfully
}

// This example demonstrates implementing NamedJob for better observability.
// Named jobs have their name passed to observability hooks, which is useful
// for metrics labeling (e.g., Prometheus labels).
func ExampleNamedJob() {
	// myJob implements both Job and NamedJob interfaces
	type myJob struct {
		name string
	}

	// Run implements cron.Job
	run := func(j *myJob) {
		fmt.Printf("Running %s\n", j.name)
	}
	_ = run

	// Name implements cron.NamedJob
	name := func(j *myJob) string {
		return j.name
	}
	_ = name

	// When used with observability hooks, the name is passed to callbacks:
	// OnJobStart(id, "my-job-name", scheduledTime)
	// OnJobComplete(id, "my-job-name", duration, recovered)
	fmt.Println("NamedJob provides names for observability hooks")
	// Output: NamedJob provides names for observability hooks
}

// This example demonstrates using EveryWithMin to create schedules with custom
// minimum intervals. This is useful for testing (sub-second) or rate limiting.
func ExampleEveryWithMin() {
	c := cron.New()

	// Allow sub-second intervals (useful for testing)
	// The second parameter (0) disables the minimum interval check
	schedule := cron.EveryWithMin(100*time.Millisecond, 0)
	c.Schedule(schedule, cron.FuncJob(func() {
		fmt.Println("Running every 100ms")
	}))

	// Enforce minimum 1-minute intervals (useful for rate limiting)
	// If duration < minInterval, it's rounded up to minInterval
	rateLimited := cron.EveryWithMin(30*time.Second, time.Minute)
	c.Schedule(rateLimited, cron.FuncJob(func() {
		fmt.Println("Running every minute (30s was rounded up)")
	}))

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates using WithMinEveryInterval to configure
// the minimum interval for @every expressions at the cron level.
func ExampleWithMinEveryInterval() {
	// Allow sub-second @every intervals (useful for testing)
	c := cron.New(cron.WithMinEveryInterval(0))

	_, err := c.AddFunc("@every 100ms", func() {
		fmt.Println("Running every 100ms")
	})
	if err != nil {
		log.Fatal(err)
	}

	// With default settings, sub-second would fail:
	// c := cron.New() // default minimum is 1 second
	// _, err := c.AddFunc("@every 100ms", ...) // returns error

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates using WithMinEveryInterval to enforce
// longer minimum intervals for rate limiting purposes.
func ExampleWithMinEveryInterval_rateLimit() {
	// Enforce minimum 1-minute intervals
	c := cron.New(cron.WithMinEveryInterval(time.Minute))

	// This will fail because 30s < 1m minimum
	_, err := c.AddFunc("@every 30s", func() {
		fmt.Println("This won't be added")
	})
	if err != nil {
		fmt.Println("Error:", err)
	}

	// This will succeed because 2m >= 1m minimum
	_, err = c.AddFunc("@every 2m", func() {
		fmt.Println("Running every 2 minutes")
	})
	if err != nil {
		log.Fatal(err)
	}

	c.Start()
	defer c.Stop()
	// Output: Error: @every duration must be at least 1m0s: "@every 30s"
}

// This example demonstrates RetryWithBackoff for jobs that may fail transiently.
// The wrapper catches panics and retries with exponential backoff.
func ExampleRetryWithBackoff() {
	logger := cron.DefaultLogger

	c := cron.New(cron.WithChain(
		// Outermost: catches final re-panic after retries exhausted
		cron.Recover(logger),
		// Retry up to 3 times with exponential backoff
		// Initial delay: 1s, max delay: 30s, multiplier: 2.0
		cron.RetryWithBackoff(logger, 3, time.Second, 30*time.Second, 2.0),
	))

	attempts := 0
	c.AddFunc("@hourly", func() {
		attempts++
		// Simulate transient failure that succeeds on 3rd attempt
		if attempts < 3 {
			panic(fmt.Sprintf("attempt %d failed", attempts))
		}
		fmt.Printf("Succeeded on attempt %d\n", attempts)
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates RetryWithBackoff with maxRetries=0 (no retries).
// This is the safe default - jobs execute once and fail immediately on panic.
func ExampleRetryWithBackoff_noRetries() {
	logger := cron.DefaultLogger

	c := cron.New(cron.WithChain(
		cron.Recover(logger),
		// maxRetries=0 means no retries - execute once, fail immediately
		cron.RetryWithBackoff(logger, 0, time.Second, 30*time.Second, 2.0),
	))

	c.AddFunc("@hourly", func() {
		// This will execute once, panic, and not retry
		panic("immediate failure")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates CircuitBreaker to prevent cascading failures.
// After consecutive failures, the circuit opens and skips execution until cooldown.
func ExampleCircuitBreaker() {
	logger := cron.DefaultLogger

	c := cron.New(cron.WithChain(
		// Outermost: catches re-panic from circuit breaker
		cron.Recover(logger),
		// Open circuit after 3 consecutive failures, cooldown for 5 minutes
		cron.CircuitBreaker(logger, 3, 5*time.Minute),
	))

	c.AddFunc("@every 1m", func() {
		// Simulate a job calling an external service
		if err := callExternalAPI(); err != nil {
			panic(err) // After 3 failures, circuit opens for 5 minutes
		}
		fmt.Println("API call succeeded")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// callExternalAPI is a mock function for the CircuitBreaker example
func callExternalAPI() error {
	// In real code, this would call an external service
	return nil
}

// This example demonstrates TimeoutWithContext for true context-based cancellation.
// Jobs implementing JobWithContext receive a context that is canceled on timeout.
func ExampleTimeoutWithContext() {
	logger := cron.DefaultLogger

	c := cron.New(cron.WithChain(
		// Outermost: catches any panics
		cron.Recover(logger),
		// Jobs have 5 minutes to complete; context is canceled on timeout
		cron.TimeoutWithContext(logger, 5*time.Minute),
	))

	// Use FuncJobWithContext for jobs that need context support
	c.AddJob("@hourly", cron.FuncJobWithContext(func(ctx context.Context) {
		// Create a timer for simulated work
		workTimer := time.NewTimer(10 * time.Minute)
		defer workTimer.Stop()

		select {
		case <-ctx.Done():
			// Context canceled - clean up and exit gracefully
			fmt.Println("Job canceled:", ctx.Err())
			return
		case <-workTimer.C:
			// Work completed normally
			fmt.Println("Job completed")
		}
	}))

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates using ScheduleWithPrev.Prev() to find the previous execution time.
// This is useful for detecting missed executions or determining when a job last ran.
func ExampleScheduleWithPrev_Prev() {
	// Parse a schedule that runs at 9 AM on weekdays
	schedule, err := cron.ParseStandard("0 9 * * MON-FRI")
	if err != nil {
		log.Fatal(err)
	}

	// Type assert to ScheduleWithPrev to access Prev()
	sp := schedule.(cron.ScheduleWithPrev)

	// Find the previous execution time from a given point
	// Starting from Wednesday at noon
	now := time.Date(2025, 1, 8, 12, 0, 0, 0, time.UTC) // Wednesday

	prev := sp.Prev(now)
	fmt.Printf("Previous run: %s at %s\n", prev.Format("Mon"), prev.Format("15:04"))

	// Can chain to find earlier executions
	prev2 := sp.Prev(prev)
	fmt.Printf("Before that: %s at %s\n", prev2.Format("Mon"), prev2.Format("15:04"))
	// Output:
	// Previous run: Wed at 09:00
	// Before that: Tue at 09:00
}

// This example demonstrates using Prev() to detect missed job executions.
// By comparing Prev() to the last known run time, you can determine if
// any scheduled executions were missed.
func ExampleScheduleWithPrev_Prev_detectMissed() {
	schedule, _ := cron.ParseStandard("0 * * * *") // Every hour

	// Type assert to ScheduleWithPrev to access Prev()
	sp := schedule.(cron.ScheduleWithPrev)

	// Simulate: job was last run at 10:00, it's now 14:30
	lastRun := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	now := time.Date(2025, 1, 1, 14, 30, 0, 0, time.UTC)

	// Find when the job should have last run
	shouldHaveRun := sp.Prev(now)

	if shouldHaveRun.After(lastRun) {
		// Count missed executions
		missed := 0
		checkTime := now
		for {
			prev := sp.Prev(checkTime)
			if !prev.After(lastRun) {
				break
			}
			missed++
			checkTime = prev
		}
		fmt.Printf("Missed %d execution(s)\n", missed)
		fmt.Printf("Most recent missed: %s\n", shouldHaveRun.Format("15:04"))
	}
	// Output:
	// Missed 4 execution(s)
	// Most recent missed: 14:00
}

// This example demonstrates the symmetry between Next() and Prev().
// For any time t where schedule.Next(t) returns n, schedule.Prev(n + 1 second) returns n.
func ExampleScheduleWithPrev_Prev_symmetry() {
	schedule, _ := cron.ParseStandard("30 9 * * *") // Daily at 9:30

	// Type assert to ScheduleWithPrev to access Prev()
	sp := schedule.(cron.ScheduleWithPrev)

	// Start from Monday midnight
	start := time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC) // Monday

	// Get next scheduled time
	next := schedule.Next(start)
	fmt.Printf("Next: %s\n", next.Format("Mon 15:04"))

	// Get prev from just after that time - should return the same time
	prev := sp.Prev(next.Add(time.Second))
	fmt.Printf("Prev: %s\n", prev.Format("Mon 15:04"))

	fmt.Printf("Symmetric: %v\n", next.Equal(prev))
	// Output:
	// Next: Mon 09:30
	// Prev: Mon 09:30
	// Symmetric: true
}

// This example demonstrates using ConstantDelaySchedule.Prev().
// For constant delays, Prev() simply subtracts the delay interval.
func ExampleConstantDelaySchedule_Prev() {
	// Create a schedule that runs every 5 minutes
	schedule := cron.Every(5 * time.Minute)

	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)

	// Get the previous execution time
	prev := schedule.Prev(now)
	fmt.Printf("Previous: %s\n", prev.Format("15:04:05"))

	// Chain to get earlier times
	prev2 := schedule.Prev(prev)
	fmt.Printf("Before that: %s\n", prev2.Format("15:04:05"))
	// Output:
	// Previous: 11:55:00
	// Before that: 11:50:00
}

// This example demonstrates using WithMaxEntries to limit the number of jobs.
// This provides protection against memory exhaustion from excessive entry additions.
func ExampleWithMaxEntries() {
	c := cron.New(cron.WithMaxEntries(2))

	// Add first job - succeeds
	_, err := c.AddFunc("@hourly", func() { fmt.Println("Job 1") })
	if err != nil {
		fmt.Println("Job 1 failed:", err)
	}

	// Add second job - succeeds
	_, err = c.AddFunc("@hourly", func() { fmt.Println("Job 2") })
	if err != nil {
		fmt.Println("Job 2 failed:", err)
	}

	// Add third job - fails (limit reached)
	_, err = c.AddFunc("@hourly", func() { fmt.Println("Job 3") })
	if err != nil {
		fmt.Println("Job 3 failed:", err)
	}

	fmt.Printf("Total jobs: %d\n", len(c.Entries()))
	// Output:
	// Job 3 failed: cron: max entries limit reached
	// Total jobs: 2
}

// This example demonstrates parsing cron expressions with a year field.
// The Year option enables 6-field expressions (minute hour dom month dow year)
// or 7-field expressions when combined with Second.
func ExampleNewParser_yearField() {
	// Create parser with Year field support (6 fields total)
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Year)

	// Schedule for January 1, 2025 at midnight
	schedule, err := parser.Parse("0 0 1 1 * 2025")
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	// Find next execution from December 2024
	from := time.Date(2024, 12, 15, 0, 0, 0, 0, time.UTC)
	next := schedule.Next(from)
	fmt.Printf("Next execution: %s\n", next.Format("2006-01-02 15:04:05"))
	// Output:
	// Next execution: 2025-01-01 00:00:00
}

// This example demonstrates using year ranges to limit schedule execution
// to specific years. This is useful for temporary schedules or migrations.
func ExampleNewParser_yearRange() {
	// Create parser with Year field support
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Year)

	// Schedule for January 1 at midnight, only in 2024-2026
	schedule, err := parser.Parse("0 0 1 1 * 2024-2026")
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	// Check from 2023 - should skip to 2024
	from := time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)
	next := schedule.Next(from)
	fmt.Printf("First in range: %d\n", next.Year())

	// Check after 2026 - should return zero time
	from2 := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	next2 := schedule.Next(from2)
	fmt.Printf("After range is zero: %v\n", next2.IsZero())
	// Output:
	// First in range: 2024
	// After range is zero: true
}

// This example demonstrates using Hash expressions to distribute jobs.
// Different hash keys produce different execution times for the same spec.
func ExampleNewParser_hash() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)

	// Same spec with different keys produces different schedules
	sched1, _ := parser.ParseWithHashKey("H * * * *", "job-a")
	sched2, _ := parser.ParseWithHashKey("H * * * *", "job-b")

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	next1 := sched1.Next(from)
	next2 := sched2.Next(from)

	// The two jobs run at different minutes
	fmt.Printf("job-a runs at minute: %d\n", next1.Minute())
	fmt.Printf("job-b runs at minute: %d\n", next2.Minute())
	fmt.Printf("Different times: %v\n", next1.Minute() != next2.Minute())
	// Output:
	// job-a runs at minute: 54
	// job-b runs at minute: 23
	// Different times: true
}

// This example demonstrates using H/step for distributed interval scheduling.
func ExampleNewParser_hashStep() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)

	// H/15 runs every 15 minutes, but starts at a hash-determined offset
	schedule, _ := parser.ParseWithHashKey("H/15 * * * *", "my-job")

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	// Get the first 4 execution times
	for range 4 {
		next := schedule.Next(from)
		fmt.Printf("%s\n", next.Format("15:04"))
		from = next
	}
	// Output:
	// 00:07
	// 00:22
	// 00:37
	// 00:52
}

// This example demonstrates using H(range) to constrain the hash.
func ExampleNewParser_hashRange() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)

	// H(0-29) picks a hash-based minute in the first half hour
	schedule, _ := parser.ParseWithHashKey("H(0-29) * * * *", "early-job")

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	next := schedule.Next(from)

	fmt.Printf("Minute: %d\n", next.Minute())
	fmt.Printf("In range 0-29: %v\n", next.Minute() <= 29)
	// Output:
	// Minute: 18
	// In range 0-29: true
}

// This example demonstrates using WithHashKey for default hash configuration.
func ExampleParser_WithHashKey() {
	// Configure parser with a default hash key
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash).
		WithHashKey("default-service")

	// Parse can now handle H expressions without explicit hash key
	schedule, err := parser.Parse("H * * * *")
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	next := schedule.Next(from)
	fmt.Printf("Next at minute: %d\n", next.Minute())
	// Output:
	// Next at minute: 16
}

// This example demonstrates H(range)/step: a hash-based offset inside the
// range, then every step up to the end of the range.
func ExampleNewParser_hashRangeStep() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)

	// Every 10 minutes within minutes 0-29, starting at a hash-based offset
	schedule, _ := parser.ParseWithHashKey("H(0-29)/10 * * * *", "job-a")

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for range 4 {
		next := schedule.Next(from)
		fmt.Println(next.Format("15:04"))
		from = next
	}
	// Output:
	// 00:04
	// 00:14
	// 00:24
	// 01:04
}

// This example demonstrates H in the day-of-week field. H chooses one of the
// seven days; H(1-5) chooses one of Monday to Friday.
func ExampleNewParser_hashDayOfWeek() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)

	weekly, _ := parser.ParseWithHashKey("0 0 * * H", "job-a")
	weekday, _ := parser.ParseWithHashKey("0 0 * * H(1-5)", "job-a")

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	fmt.Println("H:     ", weekly.Next(from).Weekday())
	fmt.Println("H(1-5):", weekday.Next(from).Weekday())
	// Output:
	// H:      Saturday
	// H(1-5): Friday
}

// This example demonstrates two step edge cases: /1 selects every value of
// the range, like */1, and a step at or above the range size selects one value.
func ExampleNewParser_hashStepEdgeCases() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)

	minutes := func(spec string) []int {
		schedule, _ := parser.ParseWithHashKey(spec, "job-a")
		var result []int
		from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Second)
		for next := schedule.Next(from); next.Hour() == 0; next = schedule.Next(next) {
			result = append(result, next.Minute())
		}
		return result
	}

	fmt.Println("H(0-5)/1: ", minutes("H(0-5)/1 * * * *"))
	fmt.Println("H(0-5)/10:", minutes("H(0-5)/10 * * * *"))
	// Output:
	// H(0-5)/1:  [0 1 2 3 4 5]
	// H(0-5)/10: [4]
}

// This example demonstrates setting the hash key per job with ParseWithHashKey
// and ScheduleJob, which also works for a key that differs from the entry name.
func ExampleCron_ScheduleJob_hashKeyPerJob() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)
	c := cron.New(cron.WithParser(parser))

	for _, name := range []string{"job-a", "job-b"} {
		schedule, err := parser.ParseWithHashKey("H * * * *", name)
		if err != nil {
			fmt.Println("Error:", err)
			return
		}
		if _, err := c.ScheduleJob(schedule, cron.FuncJob(func() {}), cron.WithName(name)); err != nil {
			fmt.Println("Error:", err)
			return
		}
	}

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range []string{"job-a", "job-b"} {
		fmt.Printf("%s at minute %d\n", name, c.EntryByName(name).Schedule.Next(from).Minute())
	}
	// Output:
	// job-a at minute 54
	// job-b at minute 23
}

// This example shows that a named job uses its name as the hash key, so jobs
// with the same H spec are spread without further setup.
func ExampleCron_AddFunc_hashKeyFromName() {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash)
	c := cron.New(cron.WithParser(parser))

	for _, name := range []string{"job-a", "job-b"} {
		if _, err := c.AddFunc("H * * * *", func() {}, cron.WithName(name)); err != nil {
			fmt.Println("Error:", err)
			return
		}
	}

	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range []string{"job-a", "job-b"} {
		fmt.Printf("%s at minute %d\n", name, c.EntryByName(name).Schedule.Next(from).Minute())
	}
	// Output:
	// job-a at minute 54
	// job-b at minute 23
}

// This example demonstrates WithRunOnce for single-execution jobs.
// Run-once jobs execute at their scheduled time and are automatically
// removed from the scheduler after execution.
func ExampleWithRunOnce() {
	c := cron.New()

	executed := make(chan struct{})

	// Add a job that will only run once, then auto-remove
	id, _ := c.AddFunc("@every 1s", func() {
		fmt.Println("Job executed")
		close(executed)
	}, cron.WithRunOnce())

	c.Start()
	<-executed // Wait for job to run

	// Give scheduler time to remove the entry
	time.Sleep(10 * time.Millisecond)

	// The entry no longer exists
	entry := c.Entry(id)
	fmt.Printf("Entry exists after execution: %v\n", entry.ID != 0)

	c.Stop()
	// Output:
	// Job executed
	// Entry exists after execution: false
}

// This example demonstrates AddOnceFunc as a convenience method.
// It's equivalent to AddFunc with WithRunOnce().
func ExampleCron_AddOnceFunc() {
	c := cron.New()

	done := make(chan struct{})

	// AddOnceFunc is shorthand for AddFunc(..., WithRunOnce())
	c.AddOnceFunc("@every 1s", func() {
		fmt.Println("One-time job executed")
		close(done)
	})

	c.Start()
	<-done
	c.Stop()

	fmt.Println("Job completed and removed")
	// Output:
	// One-time job executed
	// Job completed and removed
}

// This example demonstrates combining WithRunOnce with WithRunImmediately.
// The job runs immediately when added and is then removed from the scheduler.
func ExampleWithRunOnce_withRunImmediately() {
	c := cron.New()

	done := make(chan struct{})

	// Run immediately AND only once - useful for deferred tasks
	c.AddFunc("@hourly", func() {
		fmt.Println("Immediate one-time execution")
		close(done)
	}, cron.WithRunOnce(), cron.WithRunImmediately())

	c.Start()
	<-done
	c.Stop()

	fmt.Println("Job ran immediately and was removed")
	// Output:
	// Immediate one-time execution
	// Job ran immediately and was removed
}

// This example demonstrates run-once jobs work correctly with Recover wrapper.
// The entry is removed after dispatch, even if the job panics.
func ExampleWithRunOnce_withRecover() {
	c := cron.New(cron.WithChain(
		cron.Recover(cron.DiscardLogger),
	))

	done := make(chan struct{})

	id, _ := c.AddFunc("@every 1s", func() {
		close(done)
		panic("intentional panic")
	}, cron.WithRunOnce())

	c.Start()
	<-done
	time.Sleep(50 * time.Millisecond) // Wait for scheduler to process removal

	// Entry is still removed even though job panicked
	entry := c.Entry(id)
	fmt.Printf("Entry removed after panic: %v\n", entry.ID == 0)

	c.Stop()
	// Output:
	// Entry removed after panic: true
}

// This example demonstrates using Jitter to prevent thundering herd.
// When many jobs are scheduled at the same time (e.g., @hourly), they would
// all execute simultaneously. Jitter adds a random delay to spread them out.
func ExampleJitter() {
	c := cron.New(cron.WithChain(
		cron.Recover(cron.DefaultLogger),
		// Add 0-30s random delay before each job execution
		cron.Jitter(30*time.Second),
	))

	c.AddFunc("@hourly", func() {
		// This job will start between 0-30 seconds after the hour
		// Each execution gets a new random delay
		fmt.Println("Processing hourly task")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates applying Jitter to individual jobs.
// Different jobs can have different jitter ranges.
func ExampleJitter_perJob() {
	c := cron.New(cron.WithChain(
		cron.Recover(cron.DefaultLogger),
	))

	// High-priority job: minimal jitter (0-5s)
	highPriorityJob := cron.NewChain(cron.Jitter(5 * time.Second)).Then(cron.FuncJob(func() {
		fmt.Println("High priority task")
	}))
	c.Schedule(cron.Every(time.Hour), highPriorityJob)

	// Low-priority job: larger jitter (0-60s)
	lowPriorityJob := cron.NewChain(cron.Jitter(60 * time.Second)).Then(cron.FuncJob(func() {
		fmt.Println("Low priority task")
	}))
	c.Schedule(cron.Every(time.Hour), lowPriorityJob)

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates JitterWithLogger for observability.
// The logger records the actual delay applied to each execution.
func ExampleJitterWithLogger() {
	logger := cron.DefaultLogger

	c := cron.New(cron.WithChain(
		cron.Recover(logger),
		// Log the jitter delay for each execution
		cron.JitterWithLogger(logger, 30*time.Second),
	))

	c.AddFunc("@hourly", func() {
		fmt.Println("Task with logged jitter")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates using Extended parser option for Quartz/Jenkins-style syntax.
// The Extended flag enables all extended cron syntax: #n, #L, L, L-n, nW, LW.
func ExampleExtended() {
	// Create parser with extended syntax support
	parser := cron.NewParser(
		cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor | cron.Extended,
	)

	c := cron.New(cron.WithParser(parser))

	// Run on the 3rd Friday of every month at noon
	c.AddFunc("0 12 * * FRI#3", func() {
		fmt.Println("Third Friday of the month")
	})

	// Run on the last Friday of every month at noon
	c.AddFunc("0 12 * * FRI#L", func() {
		fmt.Println("Last Friday of the month")
	})

	// Run on the last day of every month at midnight
	c.AddFunc("0 0 L * *", func() {
		fmt.Println("Last day of the month")
	})

	// Run on the nearest weekday to the 15th at noon
	c.AddFunc("0 12 15W * *", func() {
		fmt.Println("Nearest weekday to the 15th")
	})

	// Run on the last weekday of every month at 5pm
	c.AddFunc("0 17 LW * *", func() {
		fmt.Println("Last weekday of the month")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates using individual extended syntax options
// when you only need specific features.
func ExampleDowNth() {
	// Enable only the #n syntax for nth weekday of month
	parser := cron.NewParser(
		cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.DowNth,
	)

	c := cron.New(cron.WithParser(parser))

	// First Monday of every month - often used for monthly meetings
	c.AddFunc("0 9 * * MON#1", func() {
		fmt.Println("Monthly meeting - first Monday")
	})

	// Second Tuesday - Patch Tuesday (Microsoft)
	c.AddFunc("0 3 * * TUE#2", func() {
		fmt.Println("Patch Tuesday maintenance")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates the DomL option for last-day-of-month scheduling.
func ExampleDomL() {
	// Enable L syntax for last day of month
	parser := cron.NewParser(
		cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.DomL,
	)

	c := cron.New(cron.WithParser(parser))

	// Monthly billing run on last day
	c.AddFunc("0 23 L * *", func() {
		fmt.Println("End of month billing")
	})

	// Reports due 3 days before month end
	c.AddFunc("0 17 L-3 * *", func() {
		fmt.Println("Reports due reminder")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates the DomW option for weekday-relative scheduling.
func ExampleDomW() {
	// Enable W syntax for nearest weekday scheduling
	parser := cron.NewParser(
		cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.DomW,
	)

	c := cron.New(cron.WithParser(parser))

	// Pay day on nearest weekday to the 15th
	// 15W works every month (all months have 15 days)
	// If 15th is Saturday → Friday 14th; if Sunday → Monday 16th
	c.AddFunc("0 12 15W * *", func() {
		fmt.Println("Mid-month pay day")
	})

	// Last business day of the month - use LW for every-month execution
	// LW = Last Weekday (always runs, regardless of month length)
	c.AddFunc("0 17 LW * *", func() {
		fmt.Println("Last business day")
	})

	// IMPORTANT: 31W only runs in months with 31 days!
	// It skips Feb, Apr, Jun, Sep, Nov (no 31st exists)
	// Use LW instead if you want every-month execution.
	c.AddFunc("0 9 31W * *", func() {
		fmt.Println("31st weekday (7 months/year only)")
	})

	c.Start()
	defer c.Stop()
	// Output:
}

// This example demonstrates the difference between 31W and LW.
// 31W skips months without a 31st day; LW runs every month.
func ExampleDomW_lastWeekday() {
	parser := cron.NewParser(
		cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.DomW,
	)

	// Schedule with 31W - only runs in 31-day months
	sched31W, _ := parser.Parse("0 12 31W * *")

	// Schedule with LW - runs every month
	schedLW, _ := parser.Parse("0 12 LW * *")

	// Starting from February 1, 2024
	start := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)

	// 31W skips February (no 31st) → runs March 29, 2024
	// (March 31 is Sunday, nearest weekday is Friday 29th)
	next31W := sched31W.Next(start)
	fmt.Printf("31W from Feb 1: %s %d\n", next31W.Month(), next31W.Day())

	// LW runs in February → Feb 29, 2024 (Thursday, last weekday)
	nextLW := schedLW.Next(start)
	fmt.Printf("LW from Feb 1: %s %d\n", nextLW.Month(), nextLW.Day())

	// Output:
	// 31W from Feb 1: March 29
	// LW from Feb 1: February 29
}

// This example demonstrates priority as a tiebreaker for entries due at the
// same time. Higher-priority job goroutines are started first; execution and
// completion order remains up to the Go scheduler.
func ExampleWithPriority() {
	c := cron.New()

	id1, _ := c.AddFunc("0 * * * *", func() {}, cron.WithPriority(100))
	id2, _ := c.AddFunc("0 * * * *", func() {}) // Default priority: 0.

	fmt.Println(c.Entry(id1).Priority)
	fmt.Println(c.Entry(id2).Priority)
	// Output:
	// 100
	// 0
}

// ExampleDescribeSpec shows clock times, the span form, which leads with the
// first and last run of the day, and a description with a day named.
func ExampleDescribeSpec() {
	desc, err := cron.DescribeSpec("0 22-2/2 * * *")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(desc)

	desc, _ = cron.DescribeSpec("*/7 9-17 * * *")
	fmt.Println(desc)

	desc, _ = cron.DescribeSpec("0 9 13 * 5")
	fmt.Println(desc)
	// Output:
	// at midnight, 2 am, and 10 pm every day
	// from 9 am thru 5:56 pm every day, at minutes 0, 7, 14, … 56 past each hour (every 7 minutes, starting over each hour)
	// at 9 am on the 13th of the month when it falls on Friday
}
