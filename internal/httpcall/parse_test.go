package httpcall

import (
	"bytes"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	ok, apiErr := Parse([]byte(`{"method":" POST ","url":" https://example.com/a ","headers":{"content-type":"application/json","Authorization":"Bearer t"},"body":"{}"}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if ok.Method != "POST" || ok.URL != "https://example.com/a" || ok.Body != "{}" {
		t.Fatalf("request %+v", ok)
	}
	if ok.Headers["Content-Type"] != "application/json" || ok.Headers["Authorization"] != "Bearer t" {
		t.Fatalf("headers %#v", ok.Headers)
	}

	got, apiErr := Parse([]byte(`{"method":"POST","url":"http://[::1]:8080/x"}`))
	if apiErr != nil || got.Headers != nil || got.Body != "" {
		t.Fatalf("ipv6 %+v err %v", got, apiErr)
	}

	cases := []struct {
		body    string
		message string
	}{
		{`{"method":"GET","url":"https://example.com","extra":1}`, "请求无效"},
		{`null`, "请求无效"},
		{`[]`, "请求无效"},
		{`{"method":"GET","url":"https://example.com"}{}`, "请求无效"},
		{`{"url":"https://example.com"}`, "请求无效"},
		{`{"method":1,"url":"https://example.com"}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":[]}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"":"a"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"Bad Name":"a"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"X-A":"a\nb"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"Host":"evil"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"te":"trailers"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"Content-Type":"a","content-type":"b"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","body":"x"}`, "请求无效"},
		{`{"method":"HEAD","url":"https://example.com","body":"x"}`, "请求无效"},
		{`{"method":"get","url":"not a url"}`, "方法无效"},
		{`{"method":" ","url":"https://example.com"}`, "方法无效"},
		{`{"method":"POST","url":"https://user:pass@example.com/a?token=secret"}`, "地址无效"},
		{`{"method":"POST","url":"https://example.com/a#frag"}`, "地址无效"},
		{`{"method":"POST","url":"https://@example.com/"}`, "地址无效"},
		{`{"method":"POST","url":"ftp://example.com/"}`, "地址无效"},
		{`{"method":"POST","url":"example.com"}`, "地址无效"},
		{`{"method":"GET","url":"http://:8080/x"}`, "地址无效"},
		{`{"method":"GET","url":"http://:/x"}`, "地址无效"},
		{`{"method":"GET","url":"http://[]/x"}`, "地址无效"},
	}
	for _, tc := range cases {
		req, apiErr := Parse([]byte(tc.body))
		if apiErr == nil || apiErr.Status != 400 || apiErr.Message != tc.message {
			t.Fatalf("body %s got status %v message %v", tc.body, statusOf(apiErr), messageOf(apiErr))
		}
		if tc.message == "方法无效" && (req.Method != "get" && req.Method != "") {
			t.Fatalf("method retained %q for %s", req.Method, tc.body)
		}
		if strings.Contains(tc.body, "token=secret") && !strings.Contains(req.URL, "token=secret") {
			t.Fatal("semantic error dropped the url")
		}
	}

	for _, body := range []string{
		`{"method":"get","url":"https://example.com","body":1}`,
		`{"method":"get","url":"not a url","headers":[]}`,
		`{"method":"get","url":"https://example.com","headers":{"X-A":1}}`,
		`{"method":"GET","url":"https://example.com","headers":{"X-A":"1","X-A":"2"}}`,
	} {
		req, apiErr := Parse([]byte(body))
		if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "请求无效" {
			t.Fatalf("shape %s got status %v message %v", body, statusOf(apiErr), messageOf(apiErr))
		}
		if req.Method != "" || req.URL != "" {
			t.Fatalf("shape %s want zero request, got %+v", body, req)
		}
	}

	empty, apiErr := Parse([]byte(`{"method":"GET","url":"https://example.com","body":""}`))
	if apiErr != nil || empty.Body != "" {
		t.Fatalf("empty body %+v %v", empty, apiErr)
	}

	oversized := bytes.Repeat([]byte("a"), 1<<20+1)
	if _, apiErr = Parse(oversized); apiErr == nil || apiErr.Message != "请求无效" {
		t.Fatalf("oversize %v", apiErr)
	}
}

func statusOf(err *Error) int {
	if err == nil {
		return 0
	}
	return err.Status
}

func messageOf(err *Error) string {
	if err == nil {
		return ""
	}
	return err.Message
}
