// Package actor asks a goroutine that owns some state to run a command, and waits for its answer.
package actor

import (
	"context"
	"errors"
)

type Request[C, R any] struct {
	Command C
	Reply   chan R
}

func Ask[C, R any](ctx context.Context, actor chan<- Request[C, R], command C) (R, error) {
	var verdict R
	shuttingDown := errors.New("Disco is shutting down")
	reply := make(chan R, 1)
	select {
	case actor <- Request[C, R]{Command: command, Reply: reply}:
	case <-ctx.Done():
		return verdict, shuttingDown
	}
	select {
	case verdict = <-reply:
		return verdict, nil
	case <-ctx.Done():
		return verdict, shuttingDown
	}
}
