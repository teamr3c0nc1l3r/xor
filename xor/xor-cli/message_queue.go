package main

import (
	"sync"
	"time"
)

// QueueMode represents the context in which a message was queued.
type QueueMode int

const (
	// ModeSteering is used when the user presses Enter while the agent is
	// still streaming a response — the message will be sent once streaming
	// completes.
	ModeSteering QueueMode = iota
	// ModeFollowUp is used when the user presses Alt+Enter after the agent
	// has finished its turn — a normal follow-up message.
	ModeFollowUp
	// ModeImmediate is used for direct programmatic sends that bypass user
	// interaction (e.g., internal commands or auto-triggers).
	ModeImmediate
)

// QueuedMessage holds a single pending message together with its queuing
// metadata.
type QueuedMessage struct {
	Text string
	Mode QueueMode
	Time time.Time
}

// MessageQueue is a simple thread-safe FIFO queue for pending messages.
// All exported methods are safe for concurrent use.
type MessageQueue struct {
	mu       sync.Mutex
	messages []QueuedMessage
}

// NewMessageQueue returns an initialised, empty MessageQueue.
func NewMessageQueue() *MessageQueue {
	return &MessageQueue{
		messages: make([]QueuedMessage, 0),
	}
}

// Enqueue adds a message to the back of the queue.
func (mq *MessageQueue) Enqueue(text string, mode QueueMode) {
	mq.mu.Lock()
	defer mq.mu.Unlock()
	mq.messages = append(mq.messages, QueuedMessage{
		Text: text,
		Mode: mode,
		Time: time.Now(),
	})
}

// Dequeue removes and returns the message at the front of the queue.
// The bool is false when the queue is empty.
func (mq *MessageQueue) Dequeue() (QueuedMessage, bool) {
	mq.mu.Lock()
	defer mq.mu.Unlock()
	if len(mq.messages) == 0 {
		return QueuedMessage{}, false
	}
	msg := mq.messages[0]
	mq.messages = mq.messages[1:]
	return msg, true
}

// Pending returns the number of messages currently in the queue.
func (mq *MessageQueue) Pending() int {
	mq.mu.Lock()
	defer mq.mu.Unlock()
	return len(mq.messages)
}

// Clear removes all messages from the queue.
func (mq *MessageQueue) Clear() {
	mq.mu.Lock()
	defer mq.mu.Unlock()
	mq.messages = make([]QueuedMessage, 0)
}

// Drain removes and returns all messages currently in the queue as a slice.
// The returned slice is owned by the caller; the queue is left empty.
func (mq *MessageQueue) Drain() []QueuedMessage {
	mq.mu.Lock()
	defer mq.mu.Unlock()
	if len(mq.messages) == 0 {
		return nil
	}
	drained := make([]QueuedMessage, len(mq.messages))
	copy(drained, mq.messages)
	mq.messages = make([]QueuedMessage, 0)
	return drained
}
