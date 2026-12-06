package core

import "fmt"

const (
	maxBytes     = 16 << 20
	maxLineBytes = 1 << 20
	maxRecords   = 100000
)

// DecodeOptions bounds eager decoding. Limits must be positive and no greater
// than the defaults; blank lines are rejected unless SkipEmpty is true.
type DecodeOptions struct {
	MaxBytes     int  `json:"maxBytes"`
	MaxLineBytes int  `json:"maxLineBytes"`
	MaxRecords   int  `json:"maxRecords"`
	SkipEmpty    bool `json:"skipEmpty"`
}

// EncodeOptions bounds encoded bytes (including separators) and record count.
// FinalNewline adds an LF after the last record of a nonempty array.
type EncodeOptions struct {
	MaxBytes     int  `json:"maxBytes"`
	MaxLineBytes int  `json:"maxLineBytes"`
	MaxRecords   int  `json:"maxRecords"`
	FinalNewline bool `json:"finalNewline"`
}

// DefaultDecodeOptions returns strict blank-line handling and finite limits.
func DefaultDecodeOptions() DecodeOptions {
	return DecodeOptions{MaxBytes: maxBytes, MaxLineBytes: maxLineBytes, MaxRecords: maxRecords}
}

// DefaultEncodeOptions returns finite limits and a final LF for nonempty input.
func DefaultEncodeOptions() EncodeOptions {
	return EncodeOptions{MaxBytes: maxBytes, MaxLineBytes: maxLineBytes, MaxRecords: maxRecords, FinalNewline: true}
}

func validateLimits(bytes, lineBytes, records int) error {
	for _, limit := range []struct {
		name           string
		value, maximum int
	}{
		{"maxBytes", bytes, maxBytes}, {"maxLineBytes", lineBytes, maxLineBytes}, {"maxRecords", records, maxRecords},
	} {
		if limit.value <= 0 || limit.value > limit.maximum {
			return fmt.Errorf("%s must be between 1 and %d", limit.name, limit.maximum)
		}
	}

	return nil
}
