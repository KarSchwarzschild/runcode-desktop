package desktop

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestVaultPromptBrokerTimeoutCleansPending(t *testing.T) {
	timeoutErr := errors.New("timeout")
	broker := newVaultPromptBroker[int](
		func(string, any) {},
		"request",
		"done",
		20*time.Millisecond,
		timeoutErr,
		errors.New("canceled"),
		func(value int) bool { return value > 0 },
	)

	_, err := broker.ask(context.Background(), "req-timeout", map[string]string{"id": "req-timeout"})
	if !errors.Is(err, timeoutErr) {
		t.Fatalf("want timeout, got %v", err)
	}
	if len(broker.pending) != 0 {
		t.Fatalf("timed-out request retained in pending: %#v", broker.pending)
	}

	// A late answer must not panic or revive the timed-out request.
	broker.answer("req-timeout", 1)
	if len(broker.pending) != 0 {
		t.Fatalf("late answer revived pending state: %#v", broker.pending)
	}
}

func TestVaultPromptBrokerRejectsCanceledAnswer(t *testing.T) {
	cancelErr := errors.New("canceled")
	emitted := make(chan struct{}, 1)
	broker := newVaultPromptBroker[int](
		func(string, any) { emitted <- struct{}{} },
		"request",
		"done",
		time.Second,
		errors.New("timeout"),
		cancelErr,
		func(value int) bool { return value > 0 },
	)

	done := make(chan error, 1)
	go func() {
		_, err := broker.ask(context.Background(), "req-cancel", map[string]string{"id": "req-cancel"})
		done <- err
	}()
	<-emitted
	broker.answer("req-cancel", 0)
	if err := <-done; !errors.Is(err, cancelErr) {
		t.Fatalf("want cancel, got %v", err)
	}
}
