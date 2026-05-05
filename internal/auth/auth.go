package auth

import (
	"context"
	"fmt"
	"net"
	"net/http"
)

const ContextDownstreamAddressKey = "downstream-address"

type Authenticator struct {
	Plain PlainAuthenticator
}

type PlainAuthenticator interface {
	AuthPlain(ctx context.Context, ergoBearer string, username, password string) error
}

func New(source string) (*Authenticator, error) {
	return newHTTP(source)
}

// Error is an authentication error.
type Error struct {
	// Internal error cause. This will not be revealed to the user.
	InternalErr error
	// Message which can safely be sent to the user without compromising
	// security.
	ExternalMsg string
}

func (err *Error) Error() string {
	return err.InternalErr.Error()
}

func (err *Error) Unwrap() error {
	return err.InternalErr
}

// newInvalidCredentialsError wraps the provided error into an Error and
// indicates to the user that the provided credentials were invalid.
func newInvalidCredentialsError(err error) *Error {
	return &Error{
		InternalErr: err,
		ExternalMsg: "Invalid credentials",
	}
}

func setHTTPForwardedHeader(ctx context.Context, req *http.Request) {
	addr, ok := ctx.Value(ContextDownstreamAddressKey).(string)
	if !ok || addr == "" {
		return
	}

	forwarded := fmt.Sprintf("for=%q", addr)
	forwardedForHost, _, _ := net.SplitHostPort(addr)
	req.Header.Set("Forwarded", forwarded)
	req.Header.Set("X-Forwarded-For", forwardedForHost)
}
