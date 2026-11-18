package httpcall

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"
)

type Result struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

var droppedResponseHeaders = map[string]struct{}{
	"Connection": {}, "Keep-Alive": {}, "Proxy-Connection": {}, "Transfer-Encoding": {},
	"Te": {}, "Trailer": {}, "Upgrade": {}, "Content-Length": {}, "Content-Encoding": {},
}

func Do(ctx context.Context, client *http.Client, req Request) (Result, *Error) {
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return Result{}, &Error{Status: http.StatusBadRequest, Message: "地址无效"}
	}
	for name, value := range req.Headers {
		httpReq.Header.Set(name, value)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		return Result{}, callFailure(ctx, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return Result{}, callFailure(ctx, err)
	}
	if len(raw) > 1<<20 {
		return Result{}, &Error{Status: http.StatusBadGateway, Message: "响应超过上限"}
	}
	if apiErr := checkText(resp.Header.Get("Content-Type"), raw); apiErr != nil {
		return Result{}, apiErr
	}
	return Result{Status: resp.StatusCode, Headers: responseHeaders(resp.Header), Body: string(raw)}, nil
}

func callFailure(ctx context.Context, err error) *Error {
	if isTimeout(err) || isTimeout(ctx.Err()) {
		return &Error{Status: http.StatusBadGateway, Message: "上游超时"}
	}
	if ctx.Err() != nil {
		return nil
	}
	return &Error{Status: http.StatusBadGateway, Message: "上游请求失败"}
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

func checkText(contentType string, raw []byte) *Error {
	if contentType != "" {
		_, params, err := mime.ParseMediaType(contentType)
		if err == nil {
			if charset, ok := params["charset"]; ok {
				charset = strings.Trim(strings.TrimSpace(charset), `"`)
				if !strings.EqualFold(charset, "utf-8") {
					return &Error{Status: http.StatusBadGateway, Message: "响应不是文本"}
				}
			}
		}
	}
	if !utf8.Valid(raw) {
		return &Error{Status: http.StatusBadGateway, Message: "响应不是文本"}
	}
	return nil
}

func responseHeaders(header http.Header) map[string]string {
	out := map[string]string{}
	for name, values := range header {
		if _, drop := droppedResponseHeaders[name]; drop {
			continue
		}
		out[name] = strings.Join(values, ", ")
	}
	return out
}
