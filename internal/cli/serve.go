package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/config"
	"github.com/zhangyw-cn/mino/internal/fulltext"
	"github.com/zhangyw-cn/mino/internal/ignore"
	"github.com/zhangyw-cn/mino/internal/prerender"
	"github.com/zhangyw-cn/mino/internal/runstate"
	"github.com/zhangyw-cn/mino/internal/server"
	"github.com/zhangyw-cn/mino/internal/watcher"
)

// serve runs the workbench in the foreground until ctx is cancelled or the
// process receives SIGINT or SIGTERM.
func serve(ctx context.Context, t target, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	l, err := acquireSettled(t.root)
	if err != nil {
		if errors.Is(err, runstate.ErrHeld) {
			if st, ok := liveState(t.root); ok && st.URL != "" {
				return fmt.Errorf("%s is already running at %s; stop it with: mino stop %q", t.dir, st.URL, t.dir)
			} else if ok {
				return fmt.Errorf("%s is already running (pid %d); stop it with: mino stop %q", t.dir, st.Pid, t.dir)
			}
			return fmt.Errorf("%s is already running; stop it with: mino stop %q", t.dir, t.dir)
		}
		return err
	}
	defer l.Release()
	defer runstate.RemoveState(t.root)

	// Publish this process as the holder before anything slow runs, so no
	// reader mistakes a crashed run's file for ours. WriteState replaces it
	// atomically, which keeps the "lock held, no state" window to one syscall.
	st := runstate.State{Pid: os.Getpid(), StartedAt: time.Now().Format(time.RFC3339)}
	if err := runstate.WriteState(t.root, st); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return nil
	}

	cfg, err := config.Load(t.root)
	if err != nil {
		return err
	}
	if t.port >= 0 {
		cfg.Port = t.port
	}

	matcher, err := ignore.New(cfg.Ignore)
	if err != nil {
		return err
	}
	cat := catalog.New(t.root, matcher)
	if err := cat.ScanContext(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	if ctx.Err() != nil {
		return nil
	}

	pre := prerender.NewService(t.root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 2)
	defer pre.Close()

	// Deferred before the watcher's Close so the watcher stops feeding events
	// first: on shutdown the index must not be torn down while a callback that
	// already holds its handles is still running. LIFO puts w.Close first.
	ft := fulltext.NewService(t.root, cat, pre)
	defer ft.Close()
	ft.Configure(fulltext.Settings{
		Enabled:       cfg.FulltextIndex,
		MaxFileBytes:  cfg.FulltextMaxFileBytes,
		MaxTotalBytes: cfg.FulltextMaxTotalBytes,
	})

	hub := server.NewHub()
	srv := server.New(t.root, cfg.Name, cfg.Host, cat, hub, pre)
	srv.SetFulltext(ft)
	watchEnabled := true
	w, err := watcher.Start(t.root, cat, func(evs []catalog.Event) {
		// Publish SSE first so UI updates are not delayed by cache work.
		for _, event := range evs {
			hub.Publish(event)
		}
		pre.HandleEvents(evs)
		ft.HandleEvents(evs)
	})
	if err != nil {
		fmt.Fprintf(stderr, "mino: watcher disabled: %v\n", err)
		watchEnabled = false
	} else {
		defer w.Close()
	}
	srv.SetWatchEnabled(watchEnabled)

	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", cfg.Host, cfg.Port))
	if err != nil {
		return err
	}
	defer ln.Close()

	st.URL = fmt.Sprintf("http://%s/", ln.Addr().String())
	st.Host = cfg.Host
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok {
		st.Port = tcp.Port
	}
	if err := runstate.WriteState(t.root, st); err != nil {
		return err
	}
	fmt.Fprintln(stdout, st.URL)

	// Warming the HTML cache must not delay the URL; Close waits for it.
	go pre.Warm()

	httpSrv := &http.Server{Handler: srv.Handler()}
	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errCh:
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		_ = httpSrv.Close()
	}
	return serveErr
}
