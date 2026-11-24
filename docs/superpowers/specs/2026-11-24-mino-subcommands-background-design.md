# 子命令化：后台启动与单工作区单进程

**Date:** 2026-11-24
**Status:** Approved
**Scope:** `mino` 的命令行从 `mino [dir] [--port N]` 改为统一子命令。新增后台启动、停止、状态；同一个工作区同时只允许一个 mino 进程。服务本身（扫描、watch、SSE、设置、HTTP 代发、大模型）不变。

## Problem

现在 `mino <dir>` 打印 URL 后一直前台阻塞，想让它常驻就得占一个终端窗口。而 `port` 默认是 `0`，第二次启动不会报端口冲突，而是**自选另一个端口再起一份**：同一个工作区会有两个进程同时读写 `.mino/`（缓存、`config.toml`），外面看还都"正常"。命令行也没有任何"这个工作区已经在跑"的判断。

## Goals

1. 命令行统一子命令：`serve` / `start` / `stop` / `status` / `help`，前台也走子命令。
2. `start` 后台启动，打印 URL 后立刻返回；日志落在工作区里。
3. 同一个工作区任意时刻最多一个 mino 进程。锁对前台和后台一视同仁。
4. `stop` 优雅停止后台进程；`status` 报告是否在跑、pid、URL。
5. macOS / Linux 完整支持；Windows 尽力支持，停止只能是强杀。
6. `start` 撞上已在运行的实例时，打印现有 URL 并成功返回，不报错。

## Non-Goals

- 多工作区的注册表、列表、端口分配策略
- 开机自启、systemd / launchd 集成
- HTTP 停止接口、远程控制
- `config.toml` 新增键。前台还是后台只由子命令决定，不写进配置
- 日志轮转、日志级别
- `restart`。需要时 `stop` 再 `start`
- `mino <dir>` 旧写法。按"统一子命令"不再接受
- Windows 上的优雅停止

## CLI

```
mino <command> [dir] [--port N]

  serve    前台运行到中断（原来 mino <dir> 的行为）
  start    后台运行，打印 URL 后返回
  stop     停止这个工作区的后台进程
  status   报告这个工作区是否在运行
  help     显示这段用法
```

- `dir` 默认当前目录，按绝对路径解析。
- `--port` 只对 `serve` / `start` 有效，语义不变：覆盖配置里的端口，不回写。
- 不带子命令：打印用法，退出 0。未知子命令、多余的位置参数、`stop`/`status` 带 `--port`：stderr 报错加用法提示，退出 2。`--help` / `-h` 等同 `help`。

实际敲起来是这样：

```sh
$ mino start ./example
http://127.0.0.1:52341/

$ mino start ./example --port 9000
mino: already running at http://127.0.0.1:52341/ (requested --port 9000 ignored)

$ mino status ./example
running (pid 12345) http://127.0.0.1:52341/ since 2026-11-24T21:30:12+08:00

$ mino stop ./example
stopped ./example (pid 12345)
```

| 情况 | 行为 | 退出码 |
|---|---|---|
| `start`，该工作区已在跑 | 打印现有 URL；`--port` 与现有端口不同时补一句"被忽略" | 0 |
| `serve`，该工作区已在跑 | stderr 报现有 URL，提示 `mino stop` | 1 |
| `start`，后台进程启动失败（端口被占、配置读不了） | `mino: start failed; see <log>` | 1 |
| `status`，在跑 / 不在跑 | 打印 pid 与 URL / 打印 not running | 0 / 1 |
| `stop`，在跑 / 不在跑 | 停止 / 打印 not running（顺手清残留 state） | 0 / 0 |
| `stop`，10 秒内没停下来 | 报 `did not stop (pid N)` | 1 |

`stop` 对"本来就没跑"返回 0：目标状态已经达成，不需要退出码来区分。

## 单实例

工作区身份是解析后的绝对路径（`filepath.Abs` 加 `EvalSymlinks`）。同一路径通过符号链接进来算同一个工作区；不同工作区各跑各的。

- `.mino/run/lock` 上放 OS 文件锁：unix 用 `flock(LOCK_EX|LOCK_NB)`，Windows 用 `LockFileEx`。进程活多久就持有多久，进程退出或崩溃由内核释放。因此不需要"pid 还活着吗"的判断，也不会有上次崩溃留下的死锁。
- `.mino/run/state.json` 内容是 `{pid, url, host, port, started_at}`。只在持锁时写，临时文件加 rename。锁拿不到时，读者的信任建立在这两点上：写它的人还持有锁，且 state 里的 pid 仍然存活；`status` / `stop` / `start` 都会核对 pid，pid 已死或 state 缺失时按"还在启动"处理，不打印旧 URL，也不向旧 pid 发信号。`status` / `stop` 的探测本身会短暂持有这把锁，所以 `start` / `serve` 拿锁失败时会重试几次再判断"已在运行"，避免把微秒级的探测当成常驻进程。锁拿得到时它要么不存在、要么是上次崩溃的残留，直接覆盖或删掉。
- 加锁顺序在加载配置之前：先锁，再读 `config.toml`，避免两个进程同时写默认配置。
- 启动步骤：加锁 → 立即写 `state.json`（pid、started_at）→ 读配置 → 扫描 → 监听 → 补写 `url` → 服务。先写 state 是因为在锁已持有、本进程还没写出 state 的那一小段里，磁盘上可能仍是上次崩溃留下的文件；`WriteState` 原子替换它，读者再核对 pid 是否存活（`runstate.ProcessAlive`）。这把"把旧 pid 当成当前进程"的窗口缩小到一次 state 替换；如果内核已经把那个 pid 复用给别的进程，存活检查仍会放行，残留风险到那时为止。
- `start` 会按需创建 `.mino/run/`；`status` / `stop` 不创建，目录不存在就直接当作没在跑。

`.mino/` 本来就在忽略规则里，`run/` 不会进目录树，也不会被 `/apps/`、`/api/raw/` 提供出去。

## 后台启动

1. 父进程先试锁。拿不到 → 读 `state.json` 打印现有 URL，退出 0，省掉一次注定失败的 spawn。
2. 拿得到就立刻释放，然后 spawn 自身：`serve <绝对 dir> [--port N]`，环境变量 `MINO_DAEMON=1`。子进程 `Setsid`（unix）或 `DETACHED_PROCESS|CREATE_NEW_PROCESS_GROUP`（Windows）；stdin 接 `/dev/null`；stdout / stderr 追加到 `.mino/run/mino.log`。
3. 父进程等三个结果之一：
   - `state.json` 出现，且 `pid` 等于子进程 pid、`url` 非空 → 成功：打印 URL，退出 0。
   - 子进程先退出 → 若此时锁已被别的进程持有，说明并发启动输了：最多再等 2 秒让赢家写出 `url`，打印它，退出 0；否则报 `start failed` 并给出日志路径，退出 1。
   - 10 秒超时 → 提示"仍在启动，稍后用 `mino status` 看"，退出 1。**不杀子进程**：它可能只是扫描慢。
4. 子进程正常 `serve`。`MINO_DAEMON=1` 不改变任何服务行为，只表明它是被 `start` 拉起的。

就绪信号用 `state.json` 轮询而不是管道：Windows 上 `os/exec` 的 `ExtraFiles` 不可用，管道会把后台启动拆成两条平台路径；而 `state.json` 本来就是 `stop` / `status` 要读的东西，不再另造一套协议。父进程用 `cmd.Process.Wait` 的 goroutine 察觉子进程早退。

## 停止

1. `stop` 试锁。拿得到 → 没有活进程，报告 not running（`state.json` 有残留就删掉），退出 0。
2. 拿不到 → 最多等 2 秒，让持有者写出可用的 `state.json`（正在启动的进程先拿锁、后发布）。等到就发 `SIGINT`（unix）或结束进程（Windows）；等不到就报 `<dir> is still starting; try again`，退出 1，不向任何 pid 发信号。
3. 每 100 毫秒试一次锁，最多 10 秒。拿到 → 删 `state.json`、释放锁，报告 stopped，退出 0。超时 → 报 pid 并让用户手动 kill，退出 1。

`serve` 和后台进程收到 `SIGINT` / `SIGTERM` 都走现有的 5 秒优雅关闭（`httpSrv.Shutdown`），然后删 `state.json`、释放锁。删 state 排在释放锁之前，避免"锁空着但 state 指向刚死的进程"这种状态被别人读到。

## 输出与日志

- 后台启动成功只往 stdout 打一行 `http://<addr>/`，和 `serve` 的形状一致，方便直接点开。
- 日志 `.mino/run/mino.log`，追加写。每次后台启动写一行分隔，带本地时间戳和完整路径：`=== 2026-11-24T21:30:12+08:00 serve /path/to/example ===`。里面是启动行、watcher 警告、HTTP 错误。日志体积本来就小，不做轮转。
- 前台 `serve` 不写日志文件，输出与现在一致。

## 平台

- `internal/runstate` 里锁与进程控制按平台分文件：`lock_unix.go` / `lock_windows.go`、`detach_unix.go` / `detach_windows.go`，用 `//go:build` 分开。
- 用 `golang.org/x/sys`（已在 `go.sum` 里，只是从间接依赖变成直接依赖）。unix 侧 `flock`，Windows 侧 `LockFileEx` 和进程结束。
- Windows 上没有优雅停止，`stop` 直接结束进程；它也不依赖 Ctrl+C。
- 没有 Windows CI。编译检查是 `GOOS=darwin go build ./...` 与 `GOOS=windows go build ./internal/runstate/`。Windows 全量构建受 `internal/llm` 既有的 `syscall.O_NOFOLLOW` 影响，本次不修；Windows 上后台相关测试跳过，README 如实说明。

## 代码落点

| 单元 | 做什么 | 位置 |
|---|---|---|
| 命令解析与分发 | 子命令、dir、`--port`、用法文本 | `internal/cli` |
| 服务装配 | 现在 `main.go` 里的 config / catalog / ignore / watcher / prerender / server | `internal/cli/serve.go` |
| 后台启动、停止、状态 | spawn、就绪等待、信号、输出 | `internal/cli/start.go`、`stop.go`、`status.go` |
| 锁、state、平台差异 | `.mino/run/` 路径、`state.json` 读写、锁、detach | `internal/runstate` |
| 入口 | `os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))` | `cmd/mino/main.go` |

`cli.Main` 接收输出流，便于测试；阻塞的 `serve` 单独成函数。`cmd/mino/main.go` 只留入口。

## 测试

- `internal/cli` 解析表驱动：各子命令、dir 在 flag 前后、`--port`、未知子命令、多余参数、`help`。
- `internal/runstate`：`state.json` 的原子写与读；锁互斥（同一进程两个 fd 也互斥）；路径拼接。
- e2e（`internal/cli`，Linux / macOS）：`TestMain` 认 `MINO_TEST_AS_CLI=1` 时把测试二进制当作 CLI，于是 `start` 复用的 `os.Executable()` 也走同一条路。临时工作区 → `start` 拿到 URL → `GET /api/meta` 通 → 再 `start` 退出 0 且 URL 相同 → `serve` 退出 1 → `stop` → `status` 退出 1 → `.mino/run/` 里没有 `state.json`（`lock` 文件保留：删掉一把 flock 文件会引入第二个进程）。用 `t.Cleanup` 兜底 stop。
- 手工：两个终端同时 `mino start ./example`；`kill -9` 后再 `start`（残留 state 被覆盖）；`--port` 指向已占用的端口看失败信息；`status` 在不存在的目录上。

## 文档

- README「Usage」改成子命令表，写明后台/前台、日志与状态的路径、单实例规则，以及 `mino <dir>` 不再生效。
- `docs/config.md` 的 `port` 条目补一句：`--port` 只作用于本次 `serve` / `start`。
- 不新增配置键，`docs/dev-api.md` 不变。
