package network

import (
	"errors"

	"github.com/quic-go/quic-go"
)

// IsHostShutdown recognizes only the explicit application close received
// from the established remote game connection. An ordinary timeout, local
// close, generic remote close, or text error is not proof the host ended.
func IsHostShutdown(err error) bool {
	var remote *quic.ApplicationError
	return errors.As(err, &remote) && remote != nil && remote.Remote && remote.ErrorCode == 0 && remote.ErrorMessage == "server closed"
}
