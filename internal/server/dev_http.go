package server

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/zhangyw-cn/mino/internal/httpcall"
	"github.com/zhangyw-cn/mino/internal/ui"
)

func (s *Server) postHTTPFetch(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		apiErr := &httpcall.Error{Status: http.StatusBadRequest, Message: "请求无效"}
		logHTTPFetch(httpcall.Request{}, apiErr, 0, time.Since(started))
		writeHTTPCallError(w, apiErr)
		return
	}
	req, apiErr := httpcall.Parse(raw)
	if apiErr != nil {
		logHTTPFetch(req, apiErr, 0, time.Since(started))
		writeHTTPCallError(w, apiErr)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, apiErr := httpcall.Do(ctx, s.httpClient, req)
	if apiErr == nil && result.Status == 0 {
		logHTTPFetch(req, nil, 0, time.Since(started))
		return
	}
	if apiErr != nil {
		logHTTPFetch(req, apiErr, 0, time.Since(started))
		writeHTTPCallError(w, apiErr)
		return
	}
	logHTTPFetch(req, nil, result.Status, time.Since(started))
	writeJSON(w, result)
}

func logHTTPFetch(req httpcall.Request, apiErr *httpcall.Error, upstream int, elapsed time.Duration) {
	host := httpCallHost(req.URL)
	if apiErr != nil {
		log.Printf("http fetch method=%s host=%s status=%d error=%s duration=%s", req.Method, host, apiErr.Status, apiErr.Message, elapsed)
		return
	}
	log.Printf("http fetch method=%s host=%s upstream=%d duration=%s", req.Method, host, upstream, elapsed)
}

func httpCallHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func writeHTTPCallError(w http.ResponseWriter, apiErr *httpcall.Error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
	}{Error: apiErr.Message})
}

func (s *Server) httpSDK(w http.ResponseWriter, _ *http.Request) {
	data, err := ui.FS.ReadFile("dist/sdk/http.js")
	if err != nil {
		http.Error(w, "embedded UI unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
