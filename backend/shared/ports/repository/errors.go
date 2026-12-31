package repository

import "errors"

// ErrNotFound is returned (wrapped) by repositories when the requested row
// does not exist. Check it with errors.Is.
var ErrNotFound = errors.New("not found")

// ErrStale is returned by a conditional write when the row changed after the
// caller read it.
var ErrStale = errors.New("changed since it was read")

// ErrInUse is returned when a row can't be removed because something still
// depends on it.
var ErrInUse = errors.New("still in use")

// ErrDuplicate is returned when another live row already holds a value that
// must be unique.
var ErrDuplicate = errors.New("already in use")
