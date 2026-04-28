package taskrunner

import "errors"

// ErrProfileNoTools is returned by ProfileRegistry.Resolve when a profile's
// filtered tool set is empty — the task cannot make progress.
var ErrProfileNoTools = errors.New("profile has no tools after filtering")

// ErrProfileNotFound is returned by admin RPC paths (not Resolve, which
// falls back to the default profile).
var ErrProfileNotFound = errors.New("profile not found")
