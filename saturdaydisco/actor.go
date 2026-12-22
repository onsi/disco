package saturdaydisco

import (
	"context"
	"errors"
)

type actorRequest[C, R any] struct {
	command C
	reply   chan R
}

func askActor[C, R any](ctx context.Context, actor chan<- actorRequest[C, R], command C) (R, error) {
	var verdict R
	shuttingDown := errors.New("Disco is shutting down")
	reply := make(chan R, 1)
	select {
	case actor <- actorRequest[C, R]{command: command, reply: reply}:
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
