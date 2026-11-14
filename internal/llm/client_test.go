package llm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpstreamClientDoesNotFollowRedirect(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(http.StatusTemporaryRedirect)
		_, _ = w.Write([]byte("secret-body"))
	}))
	t.Cleanup(srv.Close)

	// OpenChat passes this same client to StreamOpenAI and StreamAnthropic.
	up, apiErr := StreamOpenAI(context.Background(), UpstreamClient(), srv.URL+"/v1", "sk-test", "m", []Message{{Role: "user", Content: "hi"}})
	if apiErr == nil || apiErr.Status != 502 || apiErr.Message != "上游请求失败（307）" {
		t.Fatalf("%#v", apiErr)
	}
	if up.Events != nil || up.Status != 0 {
		t.Fatalf("%+v", up)
	}
	if hits != 1 {
		t.Fatalf("requests %d", hits)
	}
	if !errors.Is(UpstreamClient().CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Fatal("CheckRedirect does not stop redirects")
	}
}
