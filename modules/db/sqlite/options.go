package sqlite

import "github.com/MontFerret/contrib/modules/db/sqlite/core"

type options struct {
	openPolicy core.OpenPolicy
}

// Option configures db::sqlite module registration.
type Option func(*options)

func newOptions(opts []Option) options {
	out := options{
		openPolicy: core.DefaultOpenPolicy(),
	}

	for _, opt := range opts {
		if opt != nil {
			opt(&out)
		}
	}

	return out
}

// WithMemoryOnly disables file-backed SQLite databases for registered
// db::sqlite::open calls.
func WithMemoryOnly() Option {
	return func(opts *options) {
		opts.openPolicy = core.MemoryOnlyOpenPolicy()
	}
}
