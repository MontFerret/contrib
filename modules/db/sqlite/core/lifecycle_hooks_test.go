package core

import "sync"

type privateMemoryLifecycleHooks struct {
	beginStarted            chan struct{}
	commitStarted           chan struct{}
	rollbackStarted         chan struct{}
	rollbackRelease         chan struct{}
	probeBeginError         error
	probeBeginTypedNil      bool
	probeBeginAfterErr      error
	probeRollbackError      error
	rollbackError           error
	expectedCloseError      error
	unsupportedBeginTx      bool
	waitBeforeBegin         bool
	waitAfterBegin          bool
	returnContextAfterBegin bool
	waitCommit              bool
	beginStartedOnce        sync.Once
	commitStartedOnce       sync.Once
	rollbackOnce            sync.Once
	releaseOnce             sync.Once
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

func (h *privateMemoryLifecycleHooks) signalCommitStarted() {
	if h.commitStarted != nil {
		h.commitStartedOnce.Do(func() {
			close(h.commitStarted)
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
