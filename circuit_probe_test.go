// Copyright (c) 2026 Netresearch DTT GmbH
// SPDX-License-Identifier: MIT

package cron

import (
	"testing"
	"time"
)

// A closed-state job finishes after a different job has opened the breaker.
// Its result must not end the recovery probe or admit a competing caller.
func TestCircuitProbeExclusiveAcrossLateCompletion(t *testing.T) {
	for _, lateFailure := range []bool{false, true} {
		for _, probeFailure := range []bool{false, true} {
			wrapper, handle := CircuitBreakerWithHandle(DefaultLogger, 1, 0)
			start := func(fail bool) (release, done chan struct{}) {
				entered := make(chan struct{})
				release, done = make(chan struct{}), make(chan struct{})
				go func() {
					defer close(done)
					_ = safeExecute(wrapper(FuncJob(func() {
						close(entered)
						<-release
						if fail {
							panic("failure")
						}
					})).Run)
				}()
				select {
				case <-entered:
				case <-time.After(time.Second):
					t.Fatal("job was not admitted")
				}
				return release, done
			}
			late, lateDone := start(lateFailure)
			_ = safeExecute(wrapper(FuncJob(func() { panic("open") })).Run)
			probe, probeDone := start(probeFailure)
			close(late)
			<-lateDone
			ran := false
			wrapper(FuncJob(func() { ran = true })).Run()
			close(probe)
			<-probeDone
			if ran {
				t.Errorf("competing probe ran (lateFailure=%v, probeFailure=%v)", lateFailure, probeFailure)
			}
			want := CircuitClosed
			if probeFailure {
				want = CircuitHalfOpen
			}
			if got := handle.State(); got != want {
				t.Errorf("after probe got %v, want %v", got, want)
			}
			wrapper(FuncJob(func() {})).Run()
			if handle.State() != CircuitClosed {
				t.Fatal("subsequent successful call did not close breaker")
			}
		}
	}
}

func TestCircuitProbeCallbackPanicReleasesReservation(t *testing.T) {
	once := true
	wrapper, h := CircuitBreakerWithHandle(DefaultLogger, 1, 0, WithStateChangeCallback(func(e CircuitBreakerEvent) {
		if e.NewState == CircuitHalfOpen && once {
			once = false
			panic("callback")
		}
	}))
	_ = safeExecute(wrapper(FuncJob(func() { panic("open") })).Run)
	job := wrapper(FuncJob(func() {}))
	if safeExecute(job.Run) == nil {
		t.Fatal("expected callback panic")
	}
	job.Run()
	if h.State() != CircuitClosed {
		t.Fatal("abandoned probe prevented recovery")
	}
}
