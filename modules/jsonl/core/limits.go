package core

import "errors"

// ErrLimit identifies a byte, line-size, or record-count limit violation.
var ErrLimit = errors.New("limit exceeded")
