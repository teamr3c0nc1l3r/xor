package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// Retrier tests
// ---------------------------------------------------------------------------

func TestRetrySuccess(t *testing.T) {
	r := NewRetrier(RetryConfig{Enabled: true})
	ctx := context.Background()

	var count int
	err := r.Do(ctx, func(_ context.Context) error {
		count++
		if count < 2 {
			return xorllm.NewErrProvider("test", 500, "internal error", nil)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 attempts, got %d", count)
	}
}

func TestRetryFailure(t *testing.T) {
	r := NewRetrier(RetryConfig{Enabled: true})
	ctx := context.Background()

	someErr := errors.New("fatal error")
	err := r.Do(ctx, func(_ context.Context) error {
		return someErr
	})
	if !errors.Is(err, someErr) {
		t.Fatalf("expected %v, got %v", someErr, err)
	}
}

func TestRetryMaxAttempts(t *testing.T) {
	r := NewRetrier(RetryConfig{
		MaxAttempts:  5,
		BaseDelay:    1 * time.Millisecond,
		MaxDelay:     10 * time.Millisecond,
		RetryableCodes: []int{503},
		Enabled:      true,
	})
	ctx := context.Background()

	var count atomic.Int32
	err := r.Do(ctx, func(_ context.Context) error {
		count.Add(1)
		return xorllm.NewErrProvider("test", 503, "unavailable", nil)
	})
	if err == nil {
		t.Fatal("expected error after max attempts")
	}
	if n := count.Load(); n != 5 {
		t.Fatalf("expected 5 attempts, got %d", n)
	}
}

func TestRetryContextCancel(t *testing.T) {
	r := NewRetrier(RetryConfig{
		MaxAttempts:    10,
		BaseDelay:      100 * time.Millisecond,
		MaxDelay:       1 * time.Second,
		RetryableCodes: []int{500},
		Enabled:        true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	var count atomic.Int32
	err := r.Do(ctx, func(_ context.Context) error {
		count.Add(1)
		return xorllm.NewErrProvider("test", 500, "server error", nil)
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	// Should have only run 1-2 attempts before context cancelled.
	if n := count.Load(); n > 3 {
		t.Fatalf("expected at most 3 attempts before cancel, got %d", n)
	}
}

func TestRetryDelay(t *testing.T) {
	r := NewRetrier(RetryConfig{
		BaseDelay: 1 * time.Second,
		MaxDelay:  10 * time.Second,
		Enabled:   false, // not used for delay calc, just testing math
	})

	tests := []struct {
		attempt int
		min     time.Duration
		max     time.Duration
	}{
		{0, 1 * time.Second, 2 * time.Second},            // 1s*1 + jitter(0-1s) ≈ [1s, 2s)
		{1, 2 * time.Second, 3 * time.Second},            // 1s*2 + jitter ≈ [2s, 3s)
		{2, 4 * time.Second, 5 * time.Second},            // 1s*4 + jitter ≈ [4s, 5s)
		{3, 8 * time.Second, 9 * time.Second},            // 1s*8 + jitter ≈ [8s, 9s)
		{4, 10 * time.Second, 10 * time.Second},           // capped at MaxDelay=10s
	}
	for _, tt := range tests {
		delay := r.calculateDelay(tt.attempt)
		if delay < tt.min {
			t.Errorf("attempt %d: delay %v < min %v", tt.attempt, delay, tt.min)
		}
		if delay > tt.max {
			t.Errorf("attempt %d: delay %v > max %v", tt.attempt, delay, tt.max)
		}
	}
}

func TestIsRetryable(t *testing.T) {
	r := NewRetrier(RetryConfig{
		RetryableCodes: []int{429, 500, 502, 503},
		Enabled:        true,
	})

	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "retryable 500",
			err:      xorllm.NewErrProvider("test", 500, "error", nil),
			expected: true,
		},
		{
			name:     "retryable 429",
			err:      xorllm.NewErrProvider("test", 429, "rate limit", nil),
			expected: true,
		},
		{
			name:     "not retryable 400",
			err:      xorllm.NewErrProvider("test", 400, "bad request", nil),
			expected: false,
		},
		{
			name:     "not retryable 404",
			err:      xorllm.NewErrProvider("test", 404, "not found", nil),
			expected: false,
		},
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "generic error",
			err:      errors.New("something broke"),
			expected: false,
		},
		{
			name:     "non-retryable wrapped in another error",
			err:      fmt.Errorf("wrapped: %w", errors.New("generic failure")),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := r.IsRetryable(tt.err)
			if got != tt.expected {
				t.Errorf("IsRetryable(%q) = %v, want %v", tt.name, got, tt.expected)
			}
		})
	}
}

func TestRetryDisabled(t *testing.T) {
	r := NewRetrier(RetryConfig{Enabled: false})
	ctx := context.Background()

	var count int
	err := r.Do(ctx, func(_ context.Context) error {
		count++
		return xorllm.NewErrProvider("test", 500, "error", nil)
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 attempt when disabled, got %d", count)
	}
}

// ---------------------------------------------------------------------------
// MessageQueue tests
// ---------------------------------------------------------------------------

func TestMessageQueueEnqueueDequeue(t *testing.T) {
	mq := NewMessageQueue()

	mq.Enqueue("hello", ModeSteering)
	mq.Enqueue("world", ModeFollowUp)
	mq.Enqueue("!", ModeImmediate)

	// Dequeue first
	msg, ok := mq.Dequeue()
	if !ok {
		t.Fatal("expected to dequeue")
	}
	if msg.Text != "hello" {
		t.Errorf("expected 'hello', got %q", msg.Text)
	}
	if msg.Mode != ModeSteering {
		t.Errorf("expected ModeSteering, got %v", msg.Mode)
	}

	// Dequeue second
	msg, ok = mq.Dequeue()
	if !ok {
		t.Fatal("expected to dequeue")
	}
	if msg.Text != "world" {
		t.Errorf("expected 'world', got %q", msg.Text)
	}
	if msg.Mode != ModeFollowUp {
		t.Errorf("expected ModeFollowUp, got %v", msg.Mode)
	}

	// Dequeue third
	msg, ok = mq.Dequeue()
	if !ok {
		t.Fatal("expected to dequeue")
	}
	if msg.Text != "!" {
		t.Errorf("expected '!', got %q", msg.Text)
	}

	// Queue should be empty now
	_, ok = mq.Dequeue()
	if ok {
		t.Fatal("expected empty queue")
	}
}

func TestMessageQueuePending(t *testing.T) {
	mq := NewMessageQueue()

	if n := mq.Pending(); n != 0 {
		t.Fatalf("expected 0 pending, got %d", n)
	}

	mq.Enqueue("a", ModeSteering)
	mq.Enqueue("b", ModeFollowUp)
	if n := mq.Pending(); n != 2 {
		t.Fatalf("expected 2 pending, got %d", n)
	}

	mq.Dequeue()
	if n := mq.Pending(); n != 1 {
		t.Fatalf("expected 1 pending, got %d", n)
	}

	mq.Dequeue()
	if n := mq.Pending(); n != 0 {
		t.Fatalf("expected 0 pending, got %d", n)
	}
}

func TestMessageQueueClear(t *testing.T) {
	mq := NewMessageQueue()
	mq.Enqueue("a", ModeSteering)
	mq.Enqueue("b", ModeFollowUp)
	mq.Enqueue("c", ModeImmediate)

	mq.Clear()
	if n := mq.Pending(); n != 0 {
		t.Fatalf("expected 0 after clear, got %d", n)
	}

	_, ok := mq.Dequeue()
	if ok {
		t.Fatal("expected empty after clear")
	}
}

func TestMessageQueueDrain(t *testing.T) {
	mq := NewMessageQueue()
	mq.Enqueue("one", ModeSteering)
	mq.Enqueue("two", ModeFollowUp)
	mq.Enqueue("three", ModeImmediate)

	drained := mq.Drain()
	if len(drained) != 3 {
		t.Fatalf("expected 3 drained, got %d", len(drained))
	}
	if drained[0].Text != "one" || drained[1].Text != "two" || drained[2].Text != "three" {
		t.Errorf("drained messages out of order: %+v", drained)
	}

	// Queue must be empty after drain.
	if n := mq.Pending(); n != 0 {
		t.Fatalf("expected 0 pending after drain, got %d", n)
	}

	// Draining an empty queue returns nil.
	empty := mq.Drain()
	if empty != nil {
		t.Fatal("expected nil from draining empty queue")
	}
}

func TestMessageQueueTime(t *testing.T) {
	mq := NewMessageQueue()
	before := time.Now()
	mq.Enqueue("timed", ModeSteering)
	after := time.Now()

	msg, ok := mq.Dequeue()
	if !ok {
		t.Fatal("expected to dequeue")
	}
	if msg.Time.Before(before) || msg.Time.After(after) {
		t.Errorf("timestamp %v outside expected window [%v, %v]", msg.Time, before, after)
	}
}

func TestMessageQueueConcurrent(t *testing.T) {
	mq := NewMessageQueue()
	const goroutines = 20
	const msgsPerGoroutine = 100

	var wg sync.WaitGroup

	// Concurrently enqueue.
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < msgsPerGoroutine; i++ {
				mq.Enqueue(fmt.Sprintf("g%d-msg%d", id, i), ModeSteering)
			}
		}(g)
	}
	wg.Wait()

	// All messages should be pending.
	expectedTotal := goroutines * msgsPerGoroutine
	if n := mq.Pending(); n != expectedTotal {
		t.Fatalf("expected %d pending, got %d", expectedTotal, n)
	}

	// Concurrently dequeue.
	var dequeued atomic.Int32
	var wg2 sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			for {
				_, ok := mq.Dequeue()
				if !ok {
					return
				}
				dequeued.Add(1)
			}
		}()
	}
	wg2.Wait()

	if n := dequeued.Load(); n != int32(expectedTotal) {
		t.Fatalf("expected %d dequeued, got %d", expectedTotal, n)
	}
	if n := mq.Pending(); n != 0 {
		t.Fatalf("expected 0 after concurrent dequeue, got %d", n)
	}
}

func TestMessageQueueConcurrentDrain(t *testing.T) {
	mq := NewMessageQueue()
	const goroutines = 10
	const msgsPerGoroutine = 50

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < msgsPerGoroutine; i++ {
				mq.Enqueue(fmt.Sprintf("g%d-msg%d", id, i), ModeFollowUp)
			}
		}(g)
	}
	wg.Wait()

	// Drain all concurrently — Drain is also protected by the mutex.
	var drained atomic.Int32
	var wg2 sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			msgs := mq.Drain()
			if msgs != nil {
				drained.Add(int32(len(msgs)))
			}
		}()
	}
	wg2.Wait()

	// At least some goroutines should have gotten messages.
	if n := drained.Load(); n == 0 {
		t.Fatal("expected at least some messages drained")
	}
}

func TestMessageQueueNewIsEmpty(t *testing.T) {
	mq := NewMessageQueue()
	if n := mq.Pending(); n != 0 {
		t.Fatalf("expected 0 pending for new queue, got %d", n)
	}
	_, ok := mq.Dequeue()
	if ok {
		t.Fatal("expected dequeue to return false on empty queue")
	}
}
