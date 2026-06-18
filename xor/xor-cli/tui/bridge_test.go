package tui

import (
	"testing"
	"time"
)

// TestDrainTimer verifies that drainTimer consumes a pending value from
// a fired timer's channel, so the channel is empty after draining.
func TestDrainTimer(t *testing.T) {
	t.Parallel()
	timer := time.NewTimer(2 * time.Millisecond)
	defer timer.Stop()

	// Wait for the timer to fire.
	<-timer.C

	// Drain the timer — there should be exactly one stale token.
	drainTimer(timer)

	select {
	case <-timer.C:
		t.Error("timer channel still has a value after drain")
	default:
		// Expected: channel is empty.
	}
}

// TestDrainTimer_NotFired verifies that drainTimer is safe to call on
// a timer that has not yet fired (the Stop call returns true and the
// select is skipped).
func TestDrainTimer_NotFired(t *testing.T) {
	t.Parallel()
	timer := time.NewTimer(1 * time.Hour) // very long — will not fire
	defer timer.Stop()

	// Must not block.
	drainTimer(timer)

	select {
	case <-timer.C:
		t.Error("timer channel should be empty (timer not fired)")
	default:
		// Expected: channel is empty.
	}
}

// TestDrainTimer_StoppedTwice verifies that drainTimer is idempotent:
// calling it twice on the same timer is safe.
func TestDrainTimer_StoppedTwice(t *testing.T) {
	t.Parallel()
	timer := time.NewTimer(2 * time.Millisecond)
	defer timer.Stop()

	<-timer.C
	drainTimer(timer)
	drainTimer(timer) // second call must not panic or hang

	select {
	case <-timer.C:
		t.Error("timer channel should be empty after two drains")
	default:
	}
}

// TestResetAfterDrain verifies that after drainTimer, calling Reset
// causes the timer to fire exactly once after the new duration.
func TestResetAfterDrain(t *testing.T) {
	t.Parallel()
	timer := time.NewTimer(2 * time.Millisecond)
	defer timer.Stop()

	// Wait for the initial fire.
	<-timer.C

	// Drain any stale value.
	drainTimer(timer)

	// Reset with a fresh duration.
	if !timer.Reset(2 * time.Millisecond) {
		t.Log("Reset returned false — timer may have already fired")
	}

	// The timer should fire exactly once.
	select {
	case <-timer.C:
		// Expected: exactly one fire.
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timer did not fire after Reset")
	}

	// There should be no second value in the channel.
	select {
	case <-timer.C:
		t.Error("timer channel has an extra value (stale token)")
	case <-time.After(10 * time.Millisecond):
		// Expected: channel is empty.
	}
}

// TestResetWithoutDrain_StaleToken verifies that Reset without drain
// produces a stale token (regression test for the bug fixed by drainTimer).
// This test is intentionally race-tolerant: under Go's timer semantics,
// Reset without drain MAY or MAY NOT produce a stale token depending on
// timing. The test is informative rather than authoritative.
func TestResetWithoutDrain_StaleToken(t *testing.T) {
	t.Parallel()
	timer := time.NewTimer(1 * time.Millisecond)
	defer timer.Stop()

	// Wait for fire.
	<-timer.C

	// Reset WITHOUT draining first (simulating the buggy pattern).
	// This may or may not fire twice depending on Go runtime timing.
	// We just verify it doesn't panic — the purpose is demonstrating
	// that drainTimer is needed.
	_ = timer.Reset(1 * time.Millisecond)
	<-timer.C
}
