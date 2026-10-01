package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/config"
	"github.com/zhangyw-cn/mino/internal/ignore"
	"github.com/zhangyw-cn/mino/internal/prerender"
	"github.com/zhangyw-cn/mino/internal/server"
	"github.com/zhangyw-cn/mino/internal/watcher"
)

func main() {
	portFlag := flag.Int("port", -1, "override listen port")
	root := "."
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		root = args[0]
		args = args[1:]
	}
	if err := flag.CommandLine.Parse(args); err != nil {
		fail(err)
	}
	if root == "." && flag.NArg() > 0 {
		root = flag.Arg(0)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fail(err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		fail(fmt.Errorf("root must be an existing directory: %s", abs))
	}

	cfg, err := config.Load(abs)
	if err != nil {
		fail(err)
	}
	if *portFlag >= 0 {
		cfg.Port = *portFlag
	}

	matcher, err := ignore.New(cfg.Ignore)
	if err != nil {
		fail(err)
	}
	cat := catalog.New(abs, matcher)
	if err := cat.Scan(); err != nil {
		fail(err)
	}

	pre := prerender.NewService(abs, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 2)
	defer pre.Close()

	hub := server.NewHub()
	srv := server.New(abs, cfg.Name, cfg.Host, cat, hub, pre)
	watchEnabled := true
	w, err := watcher.Start(abs, cat, func(evs []catalog.Event) {
		// Publish SSE first so UI updates are not delayed by cache work.
		for _, event := range evs {
			hub.Publish(event)
		}
		pre.HandleEvents(evs)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "mino: watcher disabled: %v\n", err)
		watchEnabled = false
	} else {
		defer w.Close()
	}
	srv.SetWatchEnabled(watchEnabled)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fail(err)
	}
	fmt.Printf("http://%s/\n", ln.Addr().String())

	// Warming the HTML cache must not delay the URL; Close waits for it.
	go pre.Warm()

	httpSrv := &http.Server{Handler: srv.Handler()}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			fail(err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		_ = httpSrv.Close()
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "mino: %v\n", err)
	os.Exit(1)
}
