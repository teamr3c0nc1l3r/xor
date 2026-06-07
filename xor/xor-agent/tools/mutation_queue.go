package tools

import (
	"sync"
)

// MutationQueue provides per-file serialization for file mutations.
// Operations on the same file path are serialized (queued), while
// different files can proceed concurrently.
type MutationQueue struct {
	queues map[string]chan struct{}
	mu     sync.Mutex
}

// NewMutationQueue creates a new MutationQueue.
func NewMutationQueue() *MutationQueue {
	return &MutationQueue{
		queues: make(map[string]chan struct{}),
	}
}

// Acquire blocks until the caller can proceed with a mutation on path.
// Only one goroutine can hold the lock for a given path at a time.
// Different paths do not block each other.
func (mq *MutationQueue) Acquire(path string) {
	mq.mu.Lock()
	ch, ok := mq.queues[path]
	if !ok {
		ch = make(chan struct{}, 1)
		ch <- struct{}{} // initially available
		mq.queues[path] = ch
	}
	mq.mu.Unlock()
	<-ch // blocks until token is available
}

// Release releases the lock for path, allowing the next waiter to proceed.
func (mq *MutationQueue) Release(path string) {
	mq.mu.Lock()
	ch, ok := mq.queues[path]
	mq.mu.Unlock()
	if ok {
		ch <- struct{}{}
	}
}

// WithFileLock acquires the mutation lock for path, calls fn, and releases.
// It is a convenience wrapper around Acquire/Release that handles errors
// correctly: if fn returns an error, the lock is still released.
func (mq *MutationQueue) WithFileLock(path string, fn func() error) error {
	mq.Acquire(path)
	defer mq.Release(path)
	return fn()
}

// DefaultMutationQueue is the shared mutation queue used by file-writing tools
// such as write and edit. Using a single queue ensures that operations on the
// same file are serialized regardless of which tool initiated them.
var DefaultMutationQueue = NewMutationQueue()
