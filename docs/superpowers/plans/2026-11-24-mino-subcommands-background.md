# 子命令与后台启动实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 `mino` 改成统一子命令，并支持后台启动、停止、状态；同一工作区同时只跑一个进程。

**Architecture:** `cmd/mino/main.go` 只剩入口，逻辑移到新的 `internal/cli`（解析、serve、start、stop、status）。新包 `internal/runstate` 管 `.mino/run/`：state 文件、工作区文件锁、以及按平台分开的 detach 与停止信号。后台进程就是同一个二进制带 `serve` 子命令再跑一次，父进程靠 `state.json` 判断是否就绪。

**Tech Stack:** Go 1.24.4，标准库 `flag` / `os/exec` / `net/http` / `os/signal`，`golang.org/x/sys` 的 `unix` 与 `windows` 包（锁与进程控制）。测试用标准库 `testing`。

**Spec:** `docs/superpowers/specs/2026-11-24-mino-subcommands-background-design.md`

## Global Constraints

- CLI 文本沿用现有英文风格，前缀 `mino:`；错误写 stderr，正常结果写 stdout。
- 退出码：`0` 成功或目标状态已达成；`1` 运行期失败；`2` 用法错误（未知子命令、多余参数、`stop`/`status` 带 flag）。
- 运行目录固定为 `<root>/.mino/run/`：`lock`、`state.json`、`mino.log`。
- `state.json` 是 JSON 对象，字段 `pid`、`url`、`host`、`port`、`started_at`（RFC3339，本地时间）。
- 只在持锁时写 `state.json`；先加锁再读配置；删 state 排在释放锁之前。
- 时间常量：就绪轮询 50ms、就绪超时 10s；停止轮询 100ms、停止超时 10s；并发启动的输家再等赢家 2s。
- 平台文件用 `//go:build !windows` 与 `//go:build windows`；unix 用 `golang.org/x/sys/unix`，windows 用 `golang.org/x/sys/windows`。
- 不新增配置键，不改 `/api/`。`.mino/**` 已被忽略，`run/` 不需要新规则。
- 前台 `serve` 保持现有服务行为，只把入口从 `mino <dir>` 换成 `mino serve <dir>`；`SIGINT` 与 `SIGTERM` 都走现有 5 秒优雅关闭。
- 工作区身份 = `filepath.Abs` 后再 `filepath.EvalSymlinks`。

## Review Focus

1. 工作区经符号链接访问时，`start` / `stop` / `status` 必须认成同一个工作区（同一个锁），否则能起两个进程。测试：Task 4 `TestResolveRootResolvesSymlink`、Task 6 `TestStatusThroughSymlink`。
2. 上次崩溃留下的 `state.json`（锁已释放）：`start` 必须成功并覆盖它，不能读到旧 pid 就以为在跑。测试：Task 5 `TestStartOverwritesStaleState`。
3. 启动过程中锁已持有但 state 还没有 `url`，甚至 state 文件缺失：`status` 不能打印空 URL 或崩，`stop` 不能对着空 pid 发信号。测试：Task 6 `TestStatusLine`、`TestStatusAndStopWhenStateMissing`。
4. `--port` 指向已被别的程序占用的端口：`start` 必须失败、退出 1，且不留 state（否则下一次 `status` 会谎报在跑）。测试：Task 5 `TestStartFailsOnPortInUse`。
5. 配置 `port = 0` 时：`state.json` 里必须是监听后的真实端口，不是 0。测试：Task 4 `TestServeLifecycle`（断言 URL 可达并含真实端口）。

---

### Task 1: runstate 的路径与 state 文件

**Files:**
- Create: `internal/runstate/runstate.go`
- Test: `internal/runstate/runstate_test.go`

**Interfaces:**
- Consumes: 无。
- Produces:
  - `type State struct { Pid int; URL, Host string; Port int; StartedAt string }`（JSON 标签 `pid`、`url`、`host`、`port`、`started_at`）
  - `func Dir(root string) string` → `<root>/.mino/run`
  - `func LockPath(root string) string`、`func StatePath(root string) string`、`func LogPath(root string) string`
  - `func ReadState(root string) (State, error)`（文件不存在时满足 `errors.Is(err, fs.ErrNotExist)`）
  - `func WriteState(root string, s State) error`（建目录、写临时文件、rename）
  - `func RemoveState(root string) error`（不存在时返回 nil）

- [ ] **Step 1: 写失败测试**

```go
func TestPaths(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "w")
	if got, want := Dir(root), filepath.Join(root, ".mino", "run"); got != want {
		t.Fatalf("Dir = %q, want %q", got, want)
	}
	if got, want := LockPath(root), filepath.Join(Dir(root), "lock"); got != want {
		t.Fatalf("LockPath = %q, want %q", got, want)
	}
	if got, want := StatePath(root), filepath.Join(Dir(root), "state.json"); got != want {
		t.Fatalf("StatePath = %q, want %q", got, want)
	}
	if got, want := LogPath(root), filepath.Join(Dir(root), "mino.log"); got != want {
		t.Fatalf("LogPath = %q, want %q", got, want)
	}
}

func TestStateRoundTrip(t *testing.T) {
	root := t.TempDir()
	want := State{Pid: 123, URL: "http://127.0.0.1:52341/", Host: "127.0.0.1", Port: 52341,
		StartedAt: "2026-11-24T21:30:12+08:00"}
	if err := WriteState(root, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadState(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadState = %+v, want %+v", got, want)
	}
}

func TestReadStateMissing(t *testing.T) {
	if _, err := ReadState(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadState error = %v, want fs.ErrNotExist", err)
	}
}

func TestRemoveStateIgnoresMissing(t *testing.T) {
	root := t.TempDir()
	if err := RemoveState(root); err != nil {
		t.Fatal(err)
	}
	if err := RemoveState(root); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/runstate/ -run 'TestPaths|TestState|TestReadState|TestRemoveState' -v`
Expected: 编译失败，`undefined: Dir` 等。

- [ ] **Step 3: 实现**

`runstate.go` 里：`Dir` 等用 `filepath.Join`；`WriteState` 用 `os.MkdirAll(Dir(root), 0o755)`、`os.CreateTemp(Dir(root), ".state-*.tmp")`、写入 `append(json.Marshal(s), '\n')`、`os.Rename` 到 `StatePath(root)`；`ReadState` 用 `os.ReadFile` 后 `json.Unmarshal`，错误用 `fmt.Errorf("read state: %w", err)` 包住；`RemoveState` 用 `os.Remove` 并放过 `errors.Is(err, fs.ErrNotExist)`。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/runstate/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/runstate
git commit -m "feat: store the workspace run state"
```

---

### Task 2: 工作区文件锁

**Files:**
- Create: `internal/runstate/lock.go`、`internal/runstate/lock_unix.go`、`internal/runstate/lock_windows.go`
- Test: `internal/runstate/lock_test.go`
- Modify: `go.mod`、`go.sum`（`golang.org/x/sys` 从间接依赖变直接依赖）

**Interfaces:**
- Consumes: `Dir`、`LockPath`（Task 1）。
- Produces:
  - `var ErrHeld = errors.New("workspace already running")`、`var ErrNoLock = errors.New("no lock file")`
  - `type Lock struct{ f *os.File }`
  - `func Acquire(root string) (*Lock, error)`：建 `.mino/run`、非阻塞抢锁，被占时返回 `ErrHeld`
  - `func Open(root string) (*Lock, error)`：不创建任何东西；锁文件不存在返回 `ErrNoLock`，被占返回 `ErrHeld`，抢到返回锁
  - `func (l *Lock) Release() error`：`nil` 接收者安全

- [ ] **Step 1: 写失败测试（unix）**

```go
//go:build !windows

func TestAcquireIsExclusive(t *testing.T) {
	root := t.TempDir()
	l1, err := Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(root); !errors.Is(err, ErrHeld) {
		t.Fatalf("second Acquire = %v, want ErrHeld", err)
	}
	if _, err := Open(root); !errors.Is(err, ErrHeld) {
		t.Fatalf("Open while held = %v, want ErrHeld", err)
	}
	if err := l1.Release(); err != nil {
		t.Fatal(err)
	}
	l2, err := Acquire(root)
	if err != nil {
		t.Fatalf("Acquire after release: %v", err)
	}
	l2.Release()
}

func TestOpenWithoutLockFile(t *testing.T) {
	if _, err := Open(t.TempDir()); !errors.Is(err, ErrNoLock) {
		t.Fatalf("Open = %v, want ErrNoLock", err)
	}
}

func TestOpenWhenFree(t *testing.T) {
	root := t.TempDir()
	l1, err := Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	l1.Release()
	l2, err := Open(root)
	if err != nil {
		t.Fatalf("Open after release: %v", err)
	}
	l2.Release()
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/runstate/ -run 'TestAcquire|TestOpen' -v`
Expected: 编译失败，`undefined: Acquire`。

- [ ] **Step 3: 实现**

`lock.go`：`Acquire` 用 `os.OpenFile(LockPath(root), os.O_RDWR|os.O_CREATE, 0o644)`（先 `MkdirAll`），`Open` 用 `os.O_RDWR` 且不建目录；两者都调 `lockFile(f)`，把 `ErrHeld` 原样返回。`Release` 调 `unlockFile` 再 `Close`。
`lock_unix.go`：`unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)`，`errors.Is(err, unix.EWOULDBLOCK)` 时返回 `ErrHeld`。
`lock_windows.go`：`windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))`，`errors.Is(err, windows.ERROR_LOCK_VIOLATION)` 时返回 `ErrHeld`。

- [ ] **Step 4: 跑测试确认通过，并把依赖提为直接依赖**

Run: `go mod tidy && go test ./internal/runstate/ -v`
Expected: PASS；`go.mod` 的 require 块里出现 `golang.org/x/sys v0.21.0`。

- [ ] **Step 5: 交叉编译检查**

Run: `GOOS=windows go build ./internal/runstate/ && GOOS=darwin go build ./internal/runstate/`
Expected: 无输出。

- [ ] **Step 6: 提交**

```bash
git add internal/runstate go.mod go.sum
git commit -m "feat: lock a workspace's run directory"
```

---

### Task 3: 平台进程控制（脱离终端与停止信号）

**Files:**
- Create: `internal/runstate/detach_unix.go`、`internal/runstate/detach_windows.go`
- Test: `internal/runstate/detach_test.go`

**Interfaces:**
- Consumes: 无。
- Produces:
  - `func PlatformAttr() *syscall.SysProcAttr`：unix 为 `{Setsid: true}`；windows 为 `{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}`
  - `func SignalStop(pid int) error`：unix 发 `SIGINT`；windows 用 `os.FindProcess` 后 `Kill()`

- [ ] **Step 1: 写失败测试（unix）**

```go
//go:build !windows

func TestPlatformAttrDetaches(t *testing.T) {
	if !PlatformAttr().Setsid {
		t.Fatal("PlatformAttr().Setsid = false, want true")
	}
}

func TestSignalStopInterrupts(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	if err := SignalStop(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("process did not stop")
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/runstate/ -run 'TestPlatformAttr|TestSignalStop' -v`
Expected: 编译失败，`undefined: PlatformAttr`。

- [ ] **Step 3: 实现两个平台文件**

unix 文件 `//go:build !windows`，windows 文件 `//go:build windows`。windows 的 `SignalStop` 用 `p.Kill()`（即结束进程，没有优雅关闭），`PlatformAttr` 的常量取自 `golang.org/x/sys/windows`（`syscall` 包里没有 `DETACHED_PROCESS`）。

- [ ] **Step 4: 跑测试确认通过 + 交叉编译**

Run: `go test ./internal/runstate/ -v && GOOS=windows go build ./internal/runstate/`
Expected: PASS，无输出。

- [ ] **Step 5: 提交**

```bash
git add internal/runstate
git commit -m "feat: detach and signal background processes"
```

---

### Task 4: cli 入口与 serve 子命令

**Files:**
- Create: `internal/cli/cli.go`、`internal/cli/serve.go`
- Test: `internal/cli/cli_internal_test.go`（解析与用法）、`internal/cli/serve_test.go`（serve 生命周期）、`internal/cli/testhelper_test.go`（`waitState`）
- Modify: `cmd/mino/main.go`（整体替换为入口）

**Interfaces:**
- Consumes: `runstate.Acquire`、`ReadState`、`WriteState`、`RemoveState`、`State`；`config`、`catalog`、`ignore`、`watcher`、`prerender`、`server`（现有包）。
- Produces:
  - `func Main(args []string, stdout, stderr io.Writer) int`
  - `func usage(w io.Writer)`
  - `func parseRootPort(args []string) (dir string, port int, err error)`：`port` 为 `-1` 表示未指定
  - `func parseRoot(args []string) (dir string, err error)`
  - `type target struct { dir, root string; port int }`
  - `func targetFromRootPort(args []string) (target, error)`、`func targetFromRoot(args []string) (target, error)`
  - `func resolveRoot(dir string) (string, error)`、`func resolveAnyRoot(dir string) (string, error)`
  - `func serve(ctx context.Context, t target, stdout, stderr io.Writer) error`
  - `func waitState(t *testing.T, root string, ok func(runstate.State) bool) runstate.State`

- [ ] **Step 1: 写解析与用法的失败测试**

```go
func TestParseRootPort(t *testing.T) {
	cases := []struct{ args []string; dir string; port int; bad bool }{
		{[]string{}, ".", -1, false},
		{[]string{"./x"}, "./x", -1, false},
		{[]string{"./x", "--port", "9000"}, "./x", 9000, false},
		{[]string{"--port=9000", "./x"}, "./x", 9000, false},
		{[]string{"--port", "9000"}, ".", 9000, false},
		{[]string{"./x", "y"}, "", 0, true},
		{[]string{"--nope"}, "", 0, true},
	}
	for _, c := range cases {
		dir, port, err := parseRootPort(c.args)
		if c.bad {
			if err == nil { t.Errorf("parseRootPort(%q) = nil error, want error", c.args) }
			continue
		}
		if err != nil || dir != c.dir || port != c.port {
			t.Errorf("parseRootPort(%q) = %q, %d, %v; want %q, %d, nil", c.args, dir, port, err, c.dir, c.port)
		}
	}
}

func TestMainUsageAndUnknownCommand(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := Main(nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "mino start") {
		t.Fatalf("Main(nil) = %d, stdout %q; want 0 and usage", code, out.String())
	}
	out.Reset(); errBuf.Reset()
	if code := Main([]string{"bogus"}, &out, &errBuf); code != 2 || !strings.Contains(errBuf.String(), `unknown command "bogus"`) {
		t.Fatalf("Main(bogus) = %d, stderr %q; want 2", code, errBuf.String())
	}
}

func TestResolveRootResolvesSymlink(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	got, err := resolveRoot(link)
	if err != nil { t.Fatal(err) }
	if want, _ := filepath.EvalSymlinks(root); got != want {
		t.Fatalf("resolveRoot(link) = %q, want %q", got, want)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/cli/ -run 'TestParse|TestMainUsage|TestResolveRoot' -v`
Expected: 编译失败，`undefined: Main`。

- [ ] **Step 3: 实现 `cli.go`**

`Main` 按 `args[0]` 分发：`help` / `-h` / `--help` → `usage(stdout)` 返回 0；`serve` → `targetFromRootPort`，失败走 `usageError`（`mino: <err>` + 空行 + usage 到 stderr，返回 2），成功调 `serve(context.Background(), t, stdout, stderr)`，出错打印 `mino: %v` 返回 1；`start` / `stop` / `status` → 临时打印 `mino: %s is not implemented` 到 stderr 返回 1（Task 5、6 会替换）；默认 → `mino: unknown command %q` + usage 到 stderr 返回 2。

`parseRootPort` 用 `flag.NewFlagSet("serve", flag.ContinueOnError)`、`SetOutput(io.Discard)`、`fs.Int("port", -1, "")`。若 `args[0]` 不以 `-` 开头就先取作 dir，剩余交给 `fs.Parse`；否则先 `fs.Parse`，再用 `fs.Arg(0)` 补 dir。多出来的位置参数返回 `unexpected argument %q`。

`parseRoot` 用空 FlagSet，最多一个位置参数。

`resolveRoot`：`filepath.Abs` → `os.Stat` 要求是目录（否则 `root must be an existing directory: <abs>`）→ `filepath.EvalSymlinks`。
`resolveAnyRoot`：`filepath.Abs`，`EvalSymlinks` 成功就用结果，失败就用 abs。

`usage` 输出原文：

```text
usage: mino <command> [dir] [--port N]

commands:
  serve   run in the foreground until interrupted
  start   run in the background and print the URL
  stop    stop the background process for the workspace
  status  report whether the workspace is running
  help    show this message

The directory defaults to the current directory. --port overrides the
configured port for this run only.
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/cli/ -run 'TestParse|TestMainUsage|TestResolveRoot' -v`
Expected: PASS。

- [ ] **Step 5: 写 serve 生命周期的失败测试**

```go
func TestServeLifecycle(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var out, errBuf bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- serve(ctx, target{dir: root, root: root, port: 0}, &out, &errBuf) }()

	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })
	resp, err := http.Get(st.URL + "api/meta")
	if err != nil {
		t.Fatalf("GET %sapi/meta: %v", st.URL, err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET api/meta = %d, want 200", resp.StatusCode)
	}
	if st.Port == 0 || !strings.Contains(st.URL, ":"+strconv.Itoa(st.Port)) {
		t.Fatalf("state = %+v, want the real listening port", st)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
	if _, err := runstate.ReadState(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("state after shutdown = %v, want removed", err)
	}
	if !strings.Contains(out.String(), st.URL) {
		t.Fatalf("stdout = %q, want the URL %q", out.String(), st.URL)
	}
	l, err := runstate.Acquire(root)
	if err != nil {
		t.Fatalf("lock after shutdown: %v", err)
	}
	l.Release()
}
```

`waitState` 放在 `testhelper_test.go`：每 20ms 读一次 `runstate.ReadState(root)`，满足 `ok` 就返回，3 秒后 `t.Fatal`。

- [ ] **Step 6: 实现 `serve.go` 并把 `cmd/mino/main.go` 换成入口**

`serve` 的步骤：

1. `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`，`defer stop()`。
2. `l, err := runstate.Acquire(t.root)`。`errors.Is(err, runstate.ErrHeld)` 时读 state，返回错误 `%s is already running at %s; stop it with: mino stop %s`（URL 为空时用 `%s is already running (pid %d); stop it with: mino stop %s`），`%s` 用 `t.dir`。
3. 立刻 `defer l.Release()`，再 `defer runstate.RemoveState(t.root)`（defer 后进先出，删 state 先于放锁）。
4. 读配置，`t.port >= 0` 时覆盖端口。
5. `WriteState` 写初始 state：`Pid: os.Getpid()`、`StartedAt: time.Now().Format(time.RFC3339)`。
6. 照搬现有 `cmd/mino/main.go` 的装配：ignore → catalog.Scan → prerender → hub → server.New → watcher.Start（失败时 stderr `mino: watcher disabled: %v`）→ `srv.SetWatchEnabled`。
7. `net.Listen("tcp", host:port)`；监听后 `URL = "http://" + ln.Addr().String() + "/"`、`Host = cfg.Host`、`Port = ln.Addr().(*net.TCPAddr).Port`，再 `WriteState` 一次，`fmt.Fprintln(stdout, st.URL)`，然后 `go pre.Warm()`。
8. `httpSrv := &http.Server{Handler: srv.Handler()}`，`go` 里 `Serve(ln)`，错误送 `errCh`。
9. `select` `ctx.Done()` 与 `errCh`：退出前用 5 秒 context 调 `Shutdown`，失败再 `Close`；`errCh` 的错误返回。

`cmd/mino/main.go` 全文：

```go
package main

import (
	"os"

	"github.com/zhangyw-cn/mino/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
```

- [ ] **Step 7: 跑整包测试**

Run: `go test ./internal/cli/ -v && go test ./...`
Expected: PASS。

- [ ] **Step 8: 提交**

```bash
git add cmd/mino internal/cli
git commit -m "feat: add subcommands and serve"
```

---

### Task 5: start 子命令

**Files:**
- Create: `internal/cli/start.go`、`internal/cli/testmain_test.go`
- Test: `internal/cli/start_test.go`
- Modify: `internal/cli/cli.go`（把 `start` 的分支接到实现）

**Interfaces:**
- Consumes: `target`、`runstate.Acquire`、`ReadState`、`WriteState`、`LogPath`、`Dir`、`PlatformAttr`，Task 4 的 `Main` 与 `usage`。
- Produces: `func start(t target, stdout, stderr io.Writer) int`；测试包里的 `TestMain`、`cleanupStop(t *testing.T, root string)`。

- [ ] **Step 1: 写 TestMain 与失败测试**

`cleanupStop(t, root)` 放在 `testhelper_test.go`：读 `runstate.ReadState(root)`，失败就直接返回；成功就 `runstate.SignalStop(st.Pid)`，然后每 50ms `runstate.Acquire(root)` 直到成功（`Release` 后返回）或 3 秒超时。

`testmain_test.go`：

```go
func TestMain(m *testing.M) {
	if os.Getenv("MINO_TEST_AS_CLI") == "1" {
		os.Exit(Main(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}
```

`start_test.go` 三条测试，每条开头都 `if runtime.GOOS == "windows" { t.Skip("background tests use unix signals") }`，都 `t.Setenv("MINO_TEST_AS_CLI", "1")`，并用 `t.Cleanup` 调 `cleanupStop`：

```go
func TestStartServesInBackground(t *testing.T) {
	t.Setenv("MINO_TEST_AS_CLI", "1")
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644)

	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stderr %q", code, errBuf.String())
	}
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })
	t.Cleanup(func() { cleanupStop(t, root) })
	if !strings.Contains(out.String(), st.URL) {
		t.Fatalf("stdout = %q, want %q", out.String(), st.URL)
	}
	resp, err := http.Get(st.URL + "api/meta")
	if err != nil {
		t.Fatalf("GET api/meta: %v", err)
	}
	resp.Body.Close()

	out.Reset(); errBuf.Reset()
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("second start = %d, stderr %q", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "already running at "+st.URL) {
		t.Fatalf("stdout = %q, want already running at %s", out.String(), st.URL)
	}
}
```

`TestStartOverwritesStaleState`：先 `runstate.WriteState(root, runstate.State{Pid: 999999, URL: "http://127.0.0.1:1/", StartedAt: "…"})`（不留锁），`Main(["start", root])` 必须返回 0，新的 `waitState` 里 `Pid != 999999`、`URL != 旧值`，`t.Cleanup` 兜底。
`TestStartFailsOnPortInUse`：先 `net.Listen("tcp", "127.0.0.1:0")` 占一个端口，`Main(["start", root, "--port", <该端口>])` 返回 1，stderr 含 `start failed`，且之后 `runstate.ReadState(root)` 满足 `fs.ErrNotExist`。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/cli/ -run 'TestStart' -v`
Expected: FAIL，`start is not implemented`。

- [ ] **Step 3: 实现 `start.go`**

1. `l, err := runstate.Acquire(t.root)`：`nil` 就 `l.Release()` 继续；`ErrHeld` 就打印已有实例并返回 0；其他错误打印 `mino: %v` 返回 1。
2. 打印已有实例的函数之一：URL 非空时 `mino: already running at %s`，`t.port >= 0 && t.port != st.Port` 时接上 ` (requested --port %d ignored)`；URL 为空时只打 `mino: already running`。退出码 0。
3. `exe, err := os.Executable()`；`args := []string{"serve", t.root}`，`t.port >= 0` 时追加 `--port` 与十进制端口。
4. 日志：`os.MkdirAll(runstate.Dir(t.root), 0o755)`，`os.OpenFile(runstate.LogPath(t.root), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)`，先写 `=== <RFC3339> serve <t.root> ===\n`。
5. `cmd := exec.Command(exe, args...)`；`cmd.Env = append(os.Environ(), "MINO_DAEMON=1")`；`cmd.Stdin` 留 `nil`；`cmd.Stdout`、`cmd.Stderr` 都是日志文件；`cmd.SysProcAttr = runstate.PlatformAttr()`；`cmd.Start()` 后关掉父进程的日志文件句柄。
6. `waitErr := make(chan error, 1)`，goroutine 里 `waitErr <- cmd.Wait()`。每 50ms 读一次 state：`st.Pid == cmd.Process.Pid && st.URL != ""` 就打印 `st.URL` 返回 0。
7. 子进程先退出：再 `Acquire`——成功（说明没有活进程）就 `Release`，打印 `mino: start failed; see <绝对 LogPath>` 返回 1；`ErrHeld`（并发启动输了）就在 2 秒内每 50ms 读 state 等 `URL`，拿到就打印 URL 返回 0，等不到打印 `mino: already running` 返回 0。
8. 10 秒超时：`mino: still starting; check with: mino status <t.dir> (log: <绝对 LogPath>)`，返回 1，**不杀**子进程。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/cli/ -run 'TestStart' -v`
Expected: PASS（子进程是测试二进制自身，Windows 上这三条用例自行跳过）。

- [ ] **Step 5: 提交**

```bash
git add internal/cli
git commit -m "feat: start mino in the background"
```

---

### Task 6: stop 与 status 子命令

**Files:**
- Create: `internal/cli/stop.go`、`internal/cli/status.go`
- Test: `internal/cli/control_test.go`
- Modify: `internal/cli/cli.go`（接上 `stop`、`status`，删掉临时的 not implemented 分支）

**Interfaces:**
- Consumes: `target`、`runstate.Open`、`ReadState`、`RemoveState`、`SignalStop`。
- Produces: `func stop(t target, stdout, stderr io.Writer) int`、`func status(t target, stdout, stderr io.Writer) int`、`func statusLine(s runstate.State) string`。

- [ ] **Step 1: 写失败测试**

```go
func TestStatusLine(t *testing.T) {
	if got, want := statusLine(runstate.State{Pid: 7, StartedAt: "2026-11-24T21:30:12+08:00"}),
		"running (pid 7) starting since 2026-11-24T21:30:12+08:00"; got != want {
		t.Fatalf("statusLine = %q, want %q", got, want)
	}
	if got, want := statusLine(runstate.State{Pid: 7, URL: "http://127.0.0.1:9000/", StartedAt: "2026-11-24T21:30:12+08:00"}),
		"running (pid 7) http://127.0.0.1:9000/ since 2026-11-24T21:30:12+08:00"; got != want {
		t.Fatalf("statusLine = %q, want %q", got, want)
	}
}

func TestStopAndStatusLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" { t.Skip("uses unix signals") }
	t.Setenv("MINO_TEST_AS_CLI", "1")
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644)
	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stderr %q", code, errBuf.String())
	}
	t.Cleanup(func() { cleanupStop(t, root) })
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })

	out.Reset(); errBuf.Reset()
	if code := Main([]string{"status", root}, &out, &errBuf); code != 0 ||
		!strings.Contains(out.String(), fmt.Sprintf("running (pid %d)", st.Pid)) {
		t.Fatalf("status = %d, stdout %q", code, out.String())
	}
	out.Reset(); errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "stopped") {
		t.Fatalf("stop = %d, stdout %q, stderr %q", code, out.String(), errBuf.String())
	}
	out.Reset(); errBuf.Reset()
	if code := Main([]string{"status", root}, &out, &errBuf); code != 1 || !strings.Contains(out.String(), "not running") {
		t.Fatalf("status after stop = %d, stdout %q", code, out.String())
	}
	out.Reset(); errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "not running") {
		t.Fatalf("stop again = %d, stdout %q", code, out.String())
	}
}

func TestStatusAndStopWhenStateMissing(t *testing.T) {
	if runtime.GOOS == "windows" { t.Skip("uses unix signals") }
	root := t.TempDir()
	l, err := runstate.Acquire(root)
	if err != nil { t.Fatal(err) }
	defer l.Release()
	var out, errBuf bytes.Buffer
	if code := Main([]string{"status", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "running (pid unknown)") {
		t.Fatalf("status = %d, stdout %q", code, out.String())
	}
	out.Reset(); errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "cannot read state") {
		t.Fatalf("stop = %d, stderr %q", code, errBuf.String())
	}
}
```

`TestStatusThroughSymlink`：`start` 真路径之后，建 `link -> root`，`Main(["status", link])` 返回 0 且含 `running (pid <st.Pid>)`；这个用例也 `t.Skip` 掉 Windows。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/cli/ -run 'TestStatus|TestStop' -v`
Expected: 编译失败，`undefined: statusLine` / `stop`。

- [ ] **Step 3: 实现 `status.go` 与 `stop.go`**

`status`：`Open(t.root)`；`ErrNoLock` → `not running <t.dir>` 到 stdout、返回 1；拿到锁（说明没进程）→ `Release`、同样打 `not running`、返回 1；`ErrHeld` → 读 state，读失败打印 `running (pid unknown)` 返回 0，成功打印 `statusLine(st)` 返回 0。

`statusLine`：`URL == ""` 时 `running (pid %d) starting since %s`，否则 `running (pid %d) %s since %s`。

`stop`：`Open(t.root)`；`ErrNoLock` → `not running <t.dir>`、返回 0；拿到锁 → `RemoveState`、`Release`、`not running`、返回 0；`ErrHeld` → 读 state，失败打印 `mino: cannot read state for <t.dir>; stop it manually` 返回 1；成功就 `SignalStop(st.Pid)`，失败打印 `mino: %v` 返回 1；然后每 100ms `Open` 一次：`ErrHeld` 继续等，成功（拿到锁）就 `RemoveState`、`Release`、打印 `stopped <t.dir> (pid %d)` 返回 0；10 秒超时打印 `mino: did not stop <t.dir> (pid %d); kill it manually` 返回 1。

`cli.go`：`start` → `return start(t, stdout, stderr)`（解析用 `targetFromRootPort`），`stop` / `status` → 解析用 `targetFromRoot`，删掉 not implemented 分支。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/cli/ -v`
Expected: PASS。

- [ ] **Step 5: 手动核对竞态场景（不进自动测试）**

```sh
go build -o /tmp/mino ./cmd/mino
cd /tmp && rm -rf ws && mkdir ws && echo hi > ws/a.html
/tmp/mino start ./ws & /tmp/mino start ./ws; wait          # 两条都成功，URL 相同
/tmp/mino status ./ws                                       # running
kill -9 $(sed -n 's/.*"pid":\([0-9]*\).*/\1/p' ws/.mino/run/state.json)
/tmp/mino start ./ws                                        # 成功，覆盖残留 state
/tmp/mino stop ./ws && /tmp/mino status ./ws || true         # stopped / not running
```

- [ ] **Step 6: 提交**

```bash
git add internal/cli
git commit -m "feat: stop and inspect background mino"
```

---

### Task 7: 文档

**Files:**
- Modify: `README.md`（Usage 段、Try the bundled examples、Manual smoke）
- Modify: `docs/config.md`（`port` 条目）
- Test: `internal/cli/docs_test.go`

**Interfaces:**
- Consumes: 无（只读文件）。
- Produces: 无导出符号。

- [ ] **Step 1: 写失败测试**

```go
func TestReadmeDocumentsSubcommands(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil { t.Fatal(err) }
	text := string(b)
	for _, want := range []string{
		"mino serve", "mino start", "mino stop", "mino status",
		".mino/run/mino.log", "one process per workspace", "--port",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README missing %q", want)
		}
	}
	if strings.Contains(text, "mino [dir] [--port N]") {
		t.Error("README still documents the removed `mino [dir]` form")
	}
}

func TestConfigDocsExplainPortFlag(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "config.md"))
	if err != nil { t.Fatal(err) }
	text := string(b)
	for _, want := range []string{"--port", "`serve`", "`start`"} {
		if !strings.Contains(text, want) {
			t.Errorf("docs/config.md missing %q", want)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/cli/ -run 'TestReadme|TestConfigDocs' -v`
Expected: FAIL，README 缺 `mino serve`。

- [ ] **Step 3: 改文档**

README「Usage」：

- 命令表 `mino serve [dir] [--port N]`、`mino start [dir] [--port N]`、`mino stop [dir]`、`mino status [dir]`、`mino help`，每条一句。
- 写明：`serve` 打印 URL 并跑到 Ctrl+C；`start` 后台起、打印 URL 就返回，再起一次打印已有 URL 并成功退出；`stop` 优雅停止；`status` 报告 pid 与 URL。
- 写明单实例：同一个工作区同一时刻只有一个进程，`.mino/run/lock` 是 OS 文件锁；日志 `.mino/run/mino.log`；`state.json` 记录 pid 与 URL。
- 删掉 `mino [dir] [--port N]` 这种写法，并把「Mino prints the local URL and runs until interrupted with Ctrl+C」改成只描述 `serve`。
- 「Try the bundled examples」改成 `go run ./cmd/mino serve ./example` 与 `mino serve ./example`。
- 「Manual smoke」改成 `go run ./cmd/mino serve ./example --port 52341`。

`docs/config.md` 的 `port` 条目「说明」末尾补一句：`--port` 只作用于本次 `serve` / `start`，不写回配置文件。

- [ ] **Step 4: 跑测试确认通过，并做整体验证**

Run: `go test ./... && GOOS=windows go build ./... && GOOS=darwin go build ./...`
Expected: PASS，交叉编译无输出。

- [ ] **Step 5: 提交**

```bash
git add README.md docs/config.md internal/cli/docs_test.go
git commit -m "docs: document the mino subcommands"
```

---

## 自检记录

- **Spec coverage:** 子命令表与退出码（Task 4/5/6）、单实例锁与 state（Task 1/2）、后台脱离与就绪等待（Task 3/5）、停止与优雅关闭（Task 3/6）、日志（Task 5）、平台差异与交叉编译（Task 2/3/7）、文档（Task 7）。`docs/dev-api.md` 与配置键不动，与 spec 的 Non-Goals 一致。
- **Review Focus:** 五条都落到上面对应的测试里。
- **类型一致性:** `target{dir, root, port}`、`statusLine`、`ErrHeld` / `ErrNoLock`、`PlatformAttr` / `SignalStop` 在各 Task 的 Interfaces 中同名同签名。
- **比例:** 计划长度接近 spec 的两倍，代码块只放测试与签名，正文不给实现体。
