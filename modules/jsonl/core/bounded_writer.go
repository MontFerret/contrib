package core

import (
	"bytes"
	"context"
)

// boundedWriter stops the Core encoder before retaining excess output.
type boundedWriter struct {
	ctx    context.Context
	buffer bytes.Buffer
	limit  int
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}

	if len(p) > w.limit-w.buffer.Len() {
		return 0, ErrLimit
	}

	return w.buffer.Write(p)
}
