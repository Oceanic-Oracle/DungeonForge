package network

import (
	"dungeonforge/internal/protocol"
	"errors"
)

// A full slot or duplicate name can be temporary when the old connection
// disappeared without a close packet. Mark only an explicitly verified
// re-entry to the same run; ordinary/manual errors keep their old shape.
func rejectOccupiedReenter(request protocol.Message, verifiedRun uint64, reason string) protocol.Message {
	reply := reject(reason)
	if request.RunID != 0 && request.RunID == verifiedRun {
		reply.RunID = verifiedRun
	}
	return reply
}

type rejoinPendingError struct{ reason string }

func (e *rejoinPendingError) Error() string { return e.reason }

// IsRejoinPending reports a temporary occupied slot in the exact requested
// run. No retry hint is inferred from generic errors or from older servers
// that do not confirm the expected identity.
func IsRejoinPending(err error) bool {
	var pending *rejoinPendingError
	return errors.As(err, &pending)
}

func classifyReenterError(reply protocol.Message, err error, expectedRun uint64) error {
	if err != nil && expectedRun != 0 && reply.Kind == protocol.MessageError && reply.RunID == expectedRun &&
		(reply.Error == "Lobby full" || reply.Error == "name is already in use") {
		return &rejoinPendingError{reason: reply.Error}
	}
	return err
}
