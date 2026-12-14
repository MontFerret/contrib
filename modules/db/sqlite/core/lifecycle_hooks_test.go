package core

import "sync"

type privateMemoryLifecycleHooks struct {
	beginStarted     chan struct{}
	rollbackStarted  chan struct{}
	rollbackRelease  chan struct{}
	rollbackError    error
	waitAfterBegin   bool
	beginStartedOnce sync.Once
	rollbackOnce     sync.Once
	releaseOnce      sync.Once
}

func (h *privateMemoryLifecycleHooks) signalBeginStarted() {
	if h.beginStarted != nil {
		h.beginStartedOnce.Do(func() {
			close(h.beginStarted)
		})
	}
}

func (h *privateMemoryLifecycleHooks) signalRollbackStarted() {
	if h.rollbackStarted != nil {
		h.rollbackOnce.Do(func() {
			close(h.rollbackStarted)
		})
	}
}

func (h *privateMemoryLifecycleHooks) releaseRollback() {
	if h.rollbackRelease != nil {
		h.releaseOnce.Do(func() {
			close(h.rollbackRelease)
		})
	}
}
