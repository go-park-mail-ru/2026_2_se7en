package mail

import (
	"context"
	"fmt"
	"testing"
	"time"
)

type fakeLoginMailer func(context.Context, string, time.Time) error

func (f fakeLoginMailer) SendLoginNotification(ctx context.Context, to string, at time.Time) error {
	return f(ctx, to, at)
}

func TestLoginQueueDeliversAfterRequestAndDrains(t *testing.T) {
	started := make(chan struct{}, loginMailWorkers)
	unblock := make(chan struct{})
	received := make(chan string, loginMailCapacity+loginMailWorkers+1)
	m := fakeLoginMailer(func(ctx context.Context, to string, _ time.Time) error {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-unblock:
			received <- to
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	q := NewLoginQueue(m, 3*time.Second)
	request, cancel := context.WithCancel(context.Background())
	for i := range loginMailCapacity + loginMailWorkers {
		if err := q.SendLoginNotification(request, fmt.Sprint(i), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	for range loginMailWorkers {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("workers did not start")
		}
	}
	blocked, cancelBlocked := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancelBlocked()
	if err := q.SendLoginNotification(blocked, "overflow", time.Now()); err == nil {
		t.Fatal("expected queue backpressure")
	}
	close(unblock)
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := q.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if len(received) != loginMailCapacity+loginMailWorkers {
		t.Fatalf("delivered %d", len(received))
	}
	if err := q.SendLoginNotification(ctx, "late", time.Now()); err == nil {
		t.Fatal("enqueue after shutdown")
	}
}
