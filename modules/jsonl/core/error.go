package core

import "fmt"

// Error identifies the operation and physical input line or output record.
// Line is 1-based, or zero for an operation-wide failure. Unwrap preserves causes.
type Error struct {
	Err  error
	Op   string
	Line int
}

// Error includes the operation and, when available, the 1-based line.
func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("jsonl %s: line %d: %v", e.Op, e.Line, e.Err)
	}

	return fmt.Sprintf("jsonl %s: %v", e.Op, e.Err)
}

// Unwrap preserves cancellation, limit errors, and underlying JSON errors.
func (e *Error) Unwrap() error {
	return e.Err
}
