package llm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"time"
)

func UpstreamClient() *http.Client {
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.ResponseHeaderTimeout = 30 * time.Second
	return &http.Client{
		Timeout:   5 * time.Minute,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// upstreamErr maps a failure before response headers arrive.
// Canceling the context is not an error. A timeout is 502 上游超时.
// Any other failure is 502 上游请求失败.
func upstreamErr(err error) *Error {
	if err == nil || (errors.Is(err, context.Canceled) && !isTimeout(err)) {
		return nil
	}
	if isTimeout(err) {
		return &Error{Status: 502, Message: "上游超时"}
	}
	return &Error{Status: 502, Message: "上游请求失败"}
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
