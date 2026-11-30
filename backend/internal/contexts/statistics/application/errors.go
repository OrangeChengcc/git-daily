package application

import "errors"

var ErrInvalidVisitID = errors.New("invalid visit ID")

// RetryableWriteError means the storage adapter knows the write did not commit,
// so a previously acquired visit claim can safely be released.
type RetryableWriteError struct{ Err error }

func (e *RetryableWriteError) Error() string { return e.Err.Error() }
func (e *RetryableWriteError) Unwrap() error { return e.Err }
