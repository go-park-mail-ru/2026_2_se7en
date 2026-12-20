package mail

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const (
	loginMailWorkers  = 2
	loginMailCapacity = 4
)

type loginNotification struct {
	recipient string
	at        time.Time
}

type loginSender interface {
	SendLoginNotification(context.Context, string, time.Time) error
}

type LoginQueue struct {
	jobs    chan loginNotification
	ctx     context.Context
	cancel  context.CancelFunc
	timeout time.Duration
	mu      sync.Mutex
	closed  bool
	sending sync.WaitGroup
	done    chan struct{}
}

func NewLoginQueue(sender loginSender, timeout time.Duration) *LoginQueue {
	ctx, cancel := context.WithCancel(context.Background())
	q := &LoginQueue{jobs: make(chan loginNotification, loginMailCapacity), ctx: ctx, cancel: cancel, timeout: timeout, done: make(chan struct{})}
	var workers sync.WaitGroup
	for range loginMailWorkers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for job := range q.jobs {
				delivery, cancel := context.WithTimeout(q.ctx, q.timeout)
				err := sender.SendLoginNotification(delivery, job.recipient, job.at)
				cancel()
				if err != nil {
					slog.Warn("Login notification not delivered")
				}
			}
		}()
	}
	go func() { workers.Wait(); close(q.done) }()
	return q
}

func (q *LoginQueue) SendLoginNotification(ctx context.Context, to string, at time.Time) error {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return errors.New("login mail queue is closed")
	}
	q.sending.Add(1)
	q.mu.Unlock()
	defer q.sending.Done()
	select {
	case q.jobs <- loginNotification{to, at}:
		return nil
	case <-q.ctx.Done():
		return q.ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (q *LoginQueue) Shutdown(ctx context.Context) error {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		go func() { q.sending.Wait(); close(q.jobs) }()
	}
	q.mu.Unlock()
	select {
	case <-q.done:
		q.cancel()
		return nil
	case <-ctx.Done():
		q.cancel()
		return ctx.Err()
	}
}
