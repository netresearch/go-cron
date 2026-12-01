// Copyright (c) 2026 Netresearch DTT GmbH
// SPDX-License-Identifier: MIT

package cron

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSchedulerContextAcrossRuns(t *testing.T) {
	type key struct{}
	parent, cancel := context.WithCancel(context.WithValue(context.Background(), key{}, "parent"))
	defer cancel()
	c := New(WithContext(parent))
	received := make(chan context.Context, 1)
	add := func() EntryID {
		id, err := c.AddJob("@triggered", FuncJobWithContext(func(ctx context.Context) { received <- ctx }))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	check := func(id EntryID, want error) context.Context {
		if err := c.TriggerEntry(id); err != nil {
			t.Fatal(err)
		}
		select {
		case ctx := <-received:
			if !errors.Is(ctx.Err(), want) || ctx.Value(key{}) != "parent" {
				t.Fatalf("job context err=%v, value=%v", ctx.Err(), ctx.Value(key{}))
			}
			return ctx
		case <-time.After(time.Second):
			t.Fatal("job did not start")
			return nil
		}
	}
	first := add()
	c.Start()
	old := check(first, nil)
	<-c.Stop().Done()
	if old.Err() != context.Canceled {
		t.Fatal("old context still live")
	}
	second := add()
	go c.Run()
	for deadline := time.Now().Add(time.Second); !c.IsRunning(); {
		if time.Now().After(deadline) {
			t.Fatal("Run did not start")
		}
		time.Sleep(time.Millisecond)
	}
	defer c.Stop()
	check(first, nil)
	check(second, nil)
	check(add(), nil)
	<-c.Stop().Done()
	cancel()
	c.Start()
	check(first, context.Canceled)
}

func TestStopWaitsOnlyForItsRun(t *testing.T) {
	c := New()
	first, second := make(chan struct{}), make(chan struct{})
	defer close(second)
	id, err := c.AddFunc("@triggered", func() { <-first })
	if err != nil {
		t.Fatal(err)
	}
	c.Start()
	if err = c.TriggerEntry(id); err != nil {
		t.Fatal(err)
	}
	stopped := c.Stop()
	c.Start()
	defer c.Stop()
	next, err := c.AddFunc("@triggered", func() { <-second })
	if err != nil {
		t.Fatal(err)
	}
	if err = c.TriggerEntry(next); err != nil {
		t.Fatal(err)
	}
	close(first)
	select {
	case <-stopped.Done():
	case <-time.After(time.Second):
		t.Fatal("old stop waited for new job")
	}
}

// Hold two workflow completions at the boundary between job return and dispatch.
// One is queued before the restart and the other returns after it.
func TestWorkflowCompletionQueueIsPerRun(t *testing.T) {
	c := New()
	// An explicit buffer makes the two orderings deterministic, including when
	// the scheduler's default completion channel is unbuffered.
	c.jobDone = make(chan jobDoneEvent, 2)
	oldQueue := c.jobDone
	blocked := make(chan struct{})
	worker := FuncJob(func() { <-blocked })
	c.startJobWithExecution(context.Background(), &jobTracker{}, 1, worker, worker, RunInfo{}, "late")
	stopped := c.Stop()
	oldQueue <- jobDoneEvent{ExecutionID: "queued"}
	c.Start()
	defer c.Stop()
	close(blocked)
	select {
	case <-stopped.Done():
	case <-time.After(time.Second):
		t.Fatal("previous run did not finish")
	}
	if c.jobDone == oldQueue {
		t.Fatal("restart reused the old workflow completion queue")
	}
	if n := len(oldQueue); n != 2 {
		t.Fatalf("old queue has %d events, want both old completions", n)
	}
}
