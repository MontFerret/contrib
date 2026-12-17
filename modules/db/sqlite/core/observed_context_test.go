package core

import (
	"context"
	"sync"
)

type admissionObservedContext struct {
	context.Context
	observed chan struct{}
	once     sync.Once
}

func (c *admissionObservedContext) Done() <-chan struct{} {
	c.once.Do(func() {
		close(c.observed)
	})

	return c.Context.Done()
}
