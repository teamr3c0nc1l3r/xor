package main

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// RetryConfig
// ---------------------------------------------------------------------------

// RetryConfig controls the behaviour of automatic retries for provider calls.
// A zero-value RetryConfig with Enabled=true uses sensible defaults.
type RetryConfig struct {
	// MaxAttempts is the maximum number of attempts (including the first).
	// Default: 3.
	MaxAttempts int `yaml:"max_attempts"`
	// BaseDelay is the initial backoff delay.
	// Default: 1s.
	BaseDelay time.Duration `yaml:"base_delay"`
	// MaxDelay caps the backoff delay.
	// Default: 30s.
	MaxDelay time.Duration `yaml:"max_delay"`
	// RetryableCodes lists HTTP status codes that are eligible for retry.
	// Default: [429, 500, 502, 503].
	RetryableCodes []int `yaml:"retryable_codes"`
	// Enabled toggles the retry mechanism. When false, Do passes through to
	// fn on the first attempt and never retries.
	Enabled bool `yaml:"enabled"`
}

// fillDefaults sets zero-valued fields to their defaults.
func (c *RetryConfig) fillDefaults() {
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 3
	}
	if c.BaseDelay <= 0 {
		c.BaseDelay = 1 * time.Second
	}
	if c.MaxDelay <= 0 {
		c.MaxDelay = 30 * time.Second
	}
	if len(c.RetryableCodes) == 0 {
		c.RetryableCodes = []int{429, 500, 502, 503}
	}
}

// ---------------------------------------------------------------------------
// Retrier
// ---------------------------------------------------------------------------

// Retrier wraps a function with exponential-backoff retry logic.
type Retrier struct {
	Config RetryConfig
}

// NewRetrier creates a Retrier from the given config. Missing defaults are
// filled in automatically.
func NewRetrier(cfg RetryConfig) *Retrier {
	cfg.fillDefaults()
	return &Retrier{Config: cfg}
}

// Do calls fn repeatedly until it succeeds, the context is cancelled, or the
// maximum number of attempts is reached. Between each failed attempt there is
// an exponential backoff delay with jitter.
func (r *Retrier) Do(ctx context.Context, fn func(context.Context) error) error {
	if !r.Config.Enabled {
		return fn(ctx)
	}

	var lastErr error
	for attempt := 0; attempt < r.Config.MaxAttempts; attempt++ {
		// Check context before each attempt.
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		err := fn(ctx)
		if err == nil {
			return nil
		}

		lastErr = err
		attemptNumber := attempt + 1 // 1-based for human reading

		// Don't sleep after the last failed attempt.
		if attemptNumber >= r.Config.MaxAttempts {
			break
		}

		if !r.IsRetryable(err) {
			break
		}

		delay := r.calculateDelay(attempt)

		// Wait for the delay, respecting context cancellation.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}

	return lastErr
}

// IsRetryable returns true if the error should trigger a retry. It recognises
// *xorllm.ErrProvider errors with IsRetryable set, and delegates to the
// RetryableCodes list when the error carries a StatusCode.
func (r *Retrier) IsRetryable(err error) bool {
	if err == nil {
		return false
	}

	// Check for wrapped *ErrProvider.
	var providerErr *xorllm.ErrProvider
	if errors.As(err, &providerErr) {
		if providerErr.IsRetryable {
			return true
		}
		// If the ErrProvider says not retryable but we want to be strict,
		// also check the status code against our list.
		for _, code := range r.Config.RetryableCodes {
			if providerErr.StatusCode == code {
				return true
			}
		}
		return false
	}

	return false
}

// calculateDelay computes the delay before the given attempt (0-based).
// Formula: delay = BaseDelay * 2^attempt + random(0, BaseDelay)
// Result is capped at MaxDelay.
func (r *Retrier) calculateDelay(attempt int) time.Duration {
	exp := math.Pow(2, float64(attempt))
	base := float64(r.Config.BaseDelay)
	delayNs := base * exp

	// Add jitter: random amount in [0, BaseDelay).
	jitter := rand.Float64() * base

	total := time.Duration(delayNs + jitter)
	if total > r.Config.MaxDelay {
		total = r.Config.MaxDelay
	}
	return total
}
