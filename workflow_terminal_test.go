// Copyright (c) 2026 Netresearch DTT GmbH
// SPDX-License-Identifier: MIT

package cron

import (
	"fmt"
	"testing"
	"time"
)

// Enumerate all connected, forward-only four-node DAGs and remove each edge
// while the root is blocked. Derive expected results in topological order.
func TestWorkflowEdgeRemovalModel(t *testing.T) {
	edges := [][2]int{{0, 1}, {0, 2}, {0, 3}, {1, 2}, {1, 3}, {2, 3}}
	for mask := 1; mask < 1<<len(edges); mask++ {
		var parents [4]int
		for i, e := range edges {
			if mask&(1<<i) != 0 {
				parents[e[1]] |= 1 << e[0]
			}
		}
		if parents[1] == 0 || parents[2] == 0 || parents[3] == 0 {
			continue
		}
		for i, e := range edges {
			if mask&(1<<i) == 0 {
				continue
			}
			t.Run(fmt.Sprintf("graph%d_remove%d", mask, i), func(t *testing.T) {
				done := make(chan map[EntryID]JobResult, 1)
				c := New(WithObservability(ObservabilityHooks{OnWorkflowComplete: func(_ string, _ EntryID, r map[EntryID]JobResult) { done <- r }}))
				release := make(chan struct{})
				var ids [4]EntryID
				for n := range ids {
					id, err := c.AddFunc("@triggered", func() {
						if n == 0 {
							<-release
						}
					})
					if err != nil {
						t.Fatal(err)
					}
					ids[n] = id
				}
				for j, edge := range edges {
					if mask&(1<<j) != 0 {
						if err := c.AddDependency(ids[edge[1]], ids[edge[0]], OnSuccess); err != nil {
							t.Fatal(err)
						}
					}
				}
				c.Start()
				defer c.Stop()
				if err := c.TriggerEntry(ids[0]); err != nil {
					t.Fatal(err)
				}
				err := c.RemoveDependency(ids[e[1]], ids[e[0]])
				close(release)
				if err != nil {
					t.Fatal(err)
				}
				remaining := parents
				remaining[e[1]] &^= 1 << e[0]
				success := 1
				select {
				case results := <-done:
					for node, id := range ids {
						want := ResultSkipped
						if node == 0 || (remaining[node] != 0 && remaining[node]&success == remaining[node]) {
							success |= 1 << node
							want = ResultSuccess
						}
						if results[id] != want {
							t.Errorf("node %d got %v, want %v", node, results[id], want)
						}
					}
				case <-time.After(time.Second):
					t.Fatal("workflow never completed")
				}
			})
		}
	}
}

func TestWorkflowRunOnceTerminalResults(t *testing.T) {
	done := make(chan map[EntryID]JobResult, 1)
	c := New(WithObservability(ObservabilityHooks{OnWorkflowComplete: func(_ string, _ EntryID, r map[EntryID]JobResult) { done <- r }}))
	root, _ := c.AddFunc("@triggered", func() {}, WithRunOnce())
	child, _ := c.AddFunc("@triggered", func() {})
	cleanup, _ := c.AddFunc("@triggered", func() {})
	afterCleanup, _ := c.AddFunc("@triggered", func() {})
	if err := c.AddDependency(afterCleanup, cleanup, OnSuccess); err != nil {
		t.Fatal(err)
	}
	if err := c.AddDependency(cleanup, child, OnSkipped); err != nil {
		t.Fatal(err)
	}
	if err := c.AddDependency(child, root, OnSuccess); err != nil {
		t.Fatal(err)
	}
	c.Start()
	defer c.Stop()
	if err := c.TriggerEntry(root); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r[root] != ResultSuccess || r[child] != ResultSkipped || r[cleanup] != ResultSuccess || r[afterCleanup] != ResultSuccess {
			t.Errorf("unexpected results %v", r)
		}
	case <-time.After(time.Second):
		t.Fatal("run-once workflow never completed")
	}
}

func TestWorkflowNewEdgeWaitsForNextExecution(t *testing.T) {
	done := make(chan map[EntryID]JobResult, 1)
	c := New(WithObservability(ObservabilityHooks{OnWorkflowComplete: func(_ string, _ EntryID, r map[EntryID]JobResult) { done <- r }}))
	release := make(chan struct{})
	root, _ := c.AddFunc("@triggered", func() { <-release })
	child, _ := c.AddFunc("@triggered", func() {})
	later, _ := c.AddFunc("@triggered", func() {})
	if err := c.AddDependency(child, root, OnSuccess); err != nil {
		t.Fatal(err)
	}
	c.Start()
	defer c.Stop()
	if err := c.TriggerEntry(root); err != nil {
		t.Fatal(err)
	}
	err := c.AddDependency(later, root, OnSuccess)
	close(release)
	if err != nil {
		t.Fatal(err)
	}
	for _, wantLater := range []bool{false, true} {
		if wantLater {
			if err := c.TriggerEntry(root); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case r := <-done:
			result, ok := r[later]
			if r[root] != ResultSuccess || r[child] != ResultSuccess || ok != wantLater || (ok && result != ResultSuccess) {
				t.Fatalf("unexpected workflow results %v", r)
			}
		case <-time.After(time.Second):
			t.Fatal("workflow did not finish")
		}
	}
}
