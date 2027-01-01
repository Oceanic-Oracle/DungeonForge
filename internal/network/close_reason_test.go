package network

import (
	"errors"
	"fmt"
	"testing"

	"github.com/quic-go/quic-go"
)

func TestIsHostShutdown(t *testing.T) {
	var typedNil *quic.ApplicationError
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"remote host", &quic.ApplicationError{Remote: true, ErrorMessage: "server closed"}, true},
		{"wrapped remote host", fmt.Errorf("read: %w", &quic.ApplicationError{Remote: true, ErrorMessage: "server closed"}), true},
		{"local close", &quic.ApplicationError{ErrorMessage: "server closed"}, false},
		{"ordinary remote close", &quic.ApplicationError{Remote: true, ErrorMessage: "closed"}, false},
		{"remote wrong code", &quic.ApplicationError{Remote: true, ErrorCode: 8, ErrorMessage: "server closed"}, false},
		{"remote timeout", &quic.ApplicationError{Remote: true, ErrorCode: 8, ErrorMessage: "timeout"}, false},
		{"idle timeout", &quic.IdleTimeoutError{}, false},
		{"generic message", errors.New("server closed"), false},
		{"nil", nil, false},
		{"typed nil", typedNil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsHostShutdown(tc.err); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
