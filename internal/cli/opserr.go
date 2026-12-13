package cli

import (
	"errors"

	"github.com/weldnor/backlog/internal/ops"
)

// opsError presents an error from internal/ops the way every command reports
// failures: a change the task-format rules refuse, and marking a blocked task
// done, are usage errors; a hook refusal or a store failure is not.
func opsError(err error) error {
	var inv *ops.InvalidError
	var blocked *ops.BlockedError
	if errors.As(err, &inv) || errors.As(err, &blocked) {
		return &UsageError{err}
	}
	return err
}
