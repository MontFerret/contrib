package core

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// marshaler exercises Core's custom-value boundary, including cancellation.
type marshaler struct {
	runtime.Value
	cancel context.CancelFunc
	data   []byte
}

func (m *marshaler) MarshalJSON() ([]byte, error) {
	if m.cancel != nil {
		m.cancel()
	}

	return m.data, nil
}
