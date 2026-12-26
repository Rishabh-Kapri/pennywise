package jobrunner

import "time"

type laterError struct {
	err   error
	after time.Duration
}

func (e *laterError) Error() string { return e.err.Error() }
func (e *laterError) Unwrap() error { return e.err }

// Later says a job can't run yet: it goes back to the queue for after, without
// using up an attempt. err says what it waits for. The handler decides when to
// stop waiting.
func Later(err error, after time.Duration) error {
	return &laterError{err: err, after: after}
}
