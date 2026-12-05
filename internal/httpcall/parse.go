package httpcall

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

type Request struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    string
}

var deniedRequestHeaders = map[string]struct{}{
	"Host": {}, "Content-Length": {}, "Transfer-Encoding": {}, "Connection": {},
	"Keep-Alive": {}, "Upgrade": {}, "Te": {}, "Trailer": {}, "Proxy-Connection": {},
}

func Parse(raw []byte) (Request, *Error) {
	if len(raw) > 1<<20 {
		return Request{}, invalidBody()
	}
	obj, apiErr := oneJSONObject(raw)
	if apiErr != nil {
		return Request{}, apiErr
	}
	for key := range obj {
		switch key {
		case "method", "url", "headers", "body":
		default:
			return Request{}, invalidBody()
		}
	}
	methodRaw, ok := obj["method"]
	if !ok {
		return Request{}, invalidBody()
	}
	method, ok := jsonString(methodRaw)
	if !ok {
		return Request{}, invalidBody()
	}
	urlRaw, ok := obj["url"]
	if !ok {
		return Request{}, invalidBody()
	}
	rawURL, ok := jsonString(urlRaw)
	if !ok {
		return Request{}, invalidBody()
	}
	if rawHeaders, ok := obj["headers"]; ok {
		if !headersShapeOK(rawHeaders) {
			return Request{}, invalidBody()
		}
	}
	if rawBody, ok := obj["body"]; ok {
		if _, ok := jsonString(rawBody); !ok {
			return Request{}, invalidBody()
		}
	}
	req := Request{Method: strings.TrimSpace(method), URL: strings.TrimSpace(rawURL)}
	switch req.Method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE":
	default:
		return req, &Error{Status: http.StatusBadRequest, Message: "方法无效"}
	}
	if apiErr = validateURL(req.URL); apiErr != nil {
		return req, apiErr
	}
	if rawHeaders, ok := obj["headers"]; ok {
		headers, apiErr := parseHeaders(rawHeaders)
		if apiErr != nil {
			return req, apiErr
		}
		req.Headers = headers
	}
	if rawBody, ok := obj["body"]; ok {
		body, ok := jsonString(rawBody)
		if !ok {
			return req, invalidBody()
		}
		req.Body = body
	}
	if (req.Method == "GET" || req.Method == "HEAD") && req.Body != "" {
		return req, invalidBody()
	}
	return req, nil
}

func validateURL(raw string) *Error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.Fragment != "" {
		return &Error{Status: http.StatusBadRequest, Message: "地址无效"}
	}
	return nil
}

func headersShapeOK(raw json.RawMessage) bool {
	fields, ok := jsonObject(raw)
	if !ok {
		return false
	}
	for _, rawValue := range fields {
		if _, ok := jsonString(rawValue); !ok {
			return false
		}
	}
	return true
}

func parseHeaders(raw json.RawMessage) (map[string]string, *Error) {
	fields, ok := jsonObject(raw)
	if !ok {
		return nil, invalidBody()
	}
	out := make(map[string]string, len(fields))
	for name, rawValue := range fields {
		value, ok := jsonString(rawValue)
		if !ok || !validToken(name) || strings.ContainsAny(value, "\r\n") {
			return nil, invalidBody()
		}
		canon := http.CanonicalHeaderKey(name)
		if _, exists := out[canon]; exists {
			return nil, invalidBody()
		}
		if _, denied := deniedRequestHeaders[canon]; denied {
			return nil, invalidBody()
		}
		out[canon] = value
	}
	return out, nil
}

const headerToken = "!#$%&'*+-.^_`|~0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func validToken(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !strings.ContainsRune(headerToken, rune(name[i])) {
			return false
		}
	}
	return true
}

func oneJSONObject(raw []byte) (map[string]json.RawMessage, *Error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var obj map[string]json.RawMessage
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, invalidBody()
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, invalidBody()
	}
	return obj, nil
}

func jsonObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(raw)))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false
	}
	obj := map[string]json.RawMessage{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, false
		}
		if _, exists := obj[key]; exists {
			return nil, false
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false
		}
		obj[key] = value
	}
	tok, err = dec.Token()
	if err != nil || tok != json.Delim('}') {
		return nil, false
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, false
	}
	return obj, true
}

func jsonString(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	return value, true
}

func invalidBody() *Error {
	return &Error{Status: http.StatusBadRequest, Message: "请求无效"}
}
