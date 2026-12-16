# yt-dlp Web UI (fixed fork)

A maintained fork of [marcopiovanello/yt-dlp-web-ui](https://github.com/marcopiovanello/yt-dlp-web-ui)
(based on `v4.0.0`) with a set of bug fixes for issues that show up in real
usage: arguments silently mangled, downloads reported as failed although the
file was saved, the yt-dlp updater that never worked in Docker, and a Twitch
monitor spamming the logs every five minutes.

Upstream credits go to Marco Piovanello. Licensed GPL-3.0-only, see `LICENSE`.

---

## Quick start (Docker)

```sh
docker pull ghcr.io/chaunceyxcx/yt-dlp-web-ui-fixed:latest
docker run -p 3033:3033 \
  -v "$PWD/downloads:/downloads" \
  -v "$PWD/config:/config" \
  ghcr.io/chaunceyxcx/yt-dlp-web-ui-fixed:latest
```

or simply `docker compose up -d` (see `docker-compose.yml`), then open
<http://localhost:3033>.

## Releases

| Asset | Where |
|---|---|
| Linux binaries (amd64, arm64, armv6, armv7) | [GitHub releases](../../releases) |
| Multi-arch container image | `ghcr.io/chaunceyxcx/yt-dlp-web-ui-fixed` |

Both are produced automatically:

- `.github/workflows/ci.yml` — Go build/test/vet/gofmt, frontend
  `tsc --noEmit`, unit tests and vite build on every push and PR;
- `.github/workflows/release.yml` — cross compiled binaries + checksums,
  attached to the release created by pushing a `v*` tag;
- `.github/workflows/docker.yml` — multi-arch image pushed to GHCR on every
  push to `main` (tag `latest`) and on every `v*` tag (semver tags).

```sh
git tag v4.0.0-fixed.1
git push origin v4.0.0-fixed.1
```

The container image lives under
<https://github.com/users/chaunceyxcx/packages/container/package/yt-dlp-web-ui-fixed>.
Make the package public there if you want anonymous pulls.

---

## What is fixed

### 1. `-o "template"` no longer breaks the download (`"" is not a valid URL`)

The frontend split the argument string with a regex that returned the **whole
match, quotes included**, and extracted the output template with
`includes('-o')` + `replaceAll('"', '')` + `replace(template, '')`. The template
body was removed from the string but its quotes stayed behind, producing a
literal `""` token that yt-dlp interpreted as an extra URL:

```
ERROR: [generic] '""' is not a valid URL
```

The download itself often succeeded, but yt-dlp exited non zero, so the task was
marked as failed.

Now the arguments are tokenized by a real, quote aware tokenizer
(`frontend/src/lib/args.ts`), the `-o`/`--output` value is pulled out on **whole
tokens** (no more matching `--output` when looking for `-o`, no more templates
truncated at the first space) and stray empty/quote-only tokens are dropped.
Regression tests live in `frontend/src/lib/args.test.ts`.

### 2. `yt-dlp -U` failure in Docker

`yt-dlp -U` only works for standalone binaries. In the official image yt-dlp is
installed with pip, so every update attempt failed and the extractor set went
stale — which is exactly what makes Instagram/Facebook/etc. break after a few
months. `server/updater` now detects the "installed with pip / PyPi wheel"
message and falls back to `python3 -m pip install --upgrade --no-cache-dir
yt-dlp` (interpreter overridable via `YTDLP_WEBUI_PYTHON`), and the RPC handler
logs the actual error instead of a bare "Failed updating yt-dlp".

### 3. Twitch monitor: `polling failed ... 400 Bad Request` every 5 minutes

`server/twitch`:

- an empty client id/secret can never authenticate: the monitor now disables
  itself and warns once instead of retrying forever;
- failing channels get an **exponential backoff** (interval ×2 up to one hour),
  failures are only logged on powers of two and a recovery is logged once;
- HTTP error responses from the token endpoint and the Helix API now include
  the response body (Twitch's `{"message":"invalid client"}` is what tells you
  what to fix), instead of the cryptic "status non OK" or a JSON unmarshal error
  on an HTML error page;
- the access token is shared through a **pointer** to the authentication manager
  (copying a struct with a mutex by value is a vet error and broke token
  caching), and tokens are refreshed slightly before expiry.

### 4. Cookies: 直接粘贴 Chrome DevTools 字符串，自动转 Netscape

从 DevTools 复制到的是 `k=v; k2=v2` 这样一整行，而 yt-dlp（python `http.cookiejar`）只认 Netscape
`cookies.txt`，且**文件必须以 `# Netscape HTTP Cookie File` 开头**（否则报
`does not look like a Netscape format cookies file`）。现在后端 `POST /api/v1/cookies` 会自动识别：

- 已经带表头的 Netscape 文件 → 原样保存（缺表头会自动补上）
- `Cookie:` 头 / DevTools 的 `name=value; ...` 字符串 → 解析成 Netscape 格式
- 域名来源优先级：`domain=` 属性 → 文本里的 URL 或单独一行域名 → 按常见 cookie 名推断
  （`ig_did`/`ds_user_id`/`sessionid` → `.instagram.com`，`SID`/`HSID`/`SSID` → `.youtube.com`，
  `auth_token`/`ct0` → `.x.com`，`SESSDATA`/`bili_jct` → `.bilibili.com`，`c_user`/`xs` → `.facebook.com`，
  `tt_webid`/`msToken` → `.tiktok.com` …）
- `Path`/`Domain`/`Secure`/`HttpOnly` 等 Set-Cookie 属性会被识别（不写进 cookie 行），
  其余属性（`SameSite`、`Max-Age`…）忽略
- 解析失败返回 400 并说明原因（例如无法推断域名），不会写出坏文件

响应会返回 `{status, count, domain}`，界面提示"已解析 N 个 cookie（.instagram.com）并保存为 Netscape 格式"，
并把归一化后的内容回填到文本框。单元测试覆盖了 DevTools 字符串、Set-Cookie 属性、多站点域名推断、
缺表头补全、非法输入等 8 个用例（`cookie_parse_test.go`）。

### 4b. Stored cookies are actually used, and stored safely

- `cookies.txt` was written to the process working directory and passed to
  yt-dlp as a **relative** path — it was lost on restart and never found by
  downloads. The file now lives next to the local database (`/config` in the
  container), is written `0600`, and the API returns its absolute path.
- The downloader also injects `--cookies <path>` automatically whenever a stored
  cookies file exists and the user did not pass one explicitly. This is what
  makes private/age-restricted content (e.g. Instagram profiles) work.
- Allowed CLI arguments include `--cookies`, `--proxy`, `--impersonate`,
  `--extractor-args`, `--user-agent`, `--referer`, `--add-header`, `--no-mtime`,
  `--write-info-json`, `--sleep-interval`, … and dangerous flags
  (`--exec`, `--downloader`, `--print-to-file`, `--config-locations`, …) stay
  rejected.

### 5. Output path and status handling

- `buildFilename` used to append a duplicate `.%(ext)s` to templates that were
  already complete; it now only appends the extension when missing.
- Output paths (`-o`, `-P`, `--paths`, path override) are validated with
  `filepath.Rel` and rejected if they escape the configured download directory.
- The argument whitelist is applied consistently; a rejected argument set or a
  missing yt-dlp binary returns an error and marks the task as
  `StatusErrored` instead of leaving it pending forever or `panic`-ing.
- The final `Snapshot()` on graceful shutdown is called before closing bbolt,
  so pending tasks are restored on restart.
- `yt-dlp` stdout lines are copied before being handed to the log consumer
  (`bufio.Scanner` reuses its buffer, which garbled the log lines), the scanner
  buffer is raised to 1 MiB for long lines, and repeated identical stderr lines
  are collapsed into one entry plus a count.

### 6. UI 重构：深色控制台（Tailwind v4）

控制台三页（首页 / 设置 / 外壳）整体重写，弃用 MUI 默认外观，改为自研深色控制台风：

- **AppShell** (`console/AppShell.tsx`)：侧边导航 + 顶栏（连接状态灯、yt-dlp 版本、一键更新），移动端抽屉；未迁移的旧页面（文件浏览、订阅、直播监控、Twitch、日志）自动套用 MUI 深色主题并保留原有功能；
- **统计仪表盘** (`console/StatsBar.tsx`)：任务总数 / 正在下载 / 已完成+成功率 / 失败 / 磁盘可用，聚合速度实时采样并绘制 90 点走势（localStorage 持久化）；
- **快捷下载** (`console/QuickDownload.tsx`)：多行批量、剪贴板粘贴、`⌘/Ctrl+Enter` 提交、解析格式后逐轨选择视频/音频/最佳、参数模板一键套用、高级参数与文件名模板折叠面板；
- **任务列表增强** (`console/TaskBoard.tsx`)：状态过滤 + 搜索 + 四种排序、多选与批量「重试失败 / 停止 / 移除」、失败原因提示与一键重试（复用原任务的 yt-dlp 参数）、清理已完成；
- **交互反馈**：自研 Toast（四种语义色 + 自动过期/手动关闭）、空状态、加载态、缩略图与进度条；
- **设置页** (`console/SettingsPage.tsx`)：分区卡片化 + 开关控件，新增服务器端 Cookies 编辑器（Netscape 格式，带路径提示）与参数模板管理；
- 设计系统：`console.css`（Tailwind v4 `@theme` token：ink 色阶、等宽数字、焦点环、动效）、`console/ui.tsx` 基础组件库；
- 修复 `GetVersion` 保留 `yt-dlp --version` 结尾换行（顶栏与 JSON 里多出一个 `\n`）；
- 修复：`GET /api/v1/cookies` 在尚无 cookies 文件时返回 500（现返回空串 200）、cookies 路径返回绝对路径、`下载归档` 导航因 v4 后端路由被注释（404）而移除、统计曲线定时器被每次轮询重置导致永不采样；
- 服务端不再把注入的 `-o` / `--cookies` 写回任务参数（否则任务从快照恢复时会报 `param -o not allowed`），并补充回归测试。

### 7. 认证：账号密码与 OpenID（新增 `--hash-password`、`/auth/config`）

**默认没有账号密码**：镜像默认 `authentication.require_auth: false`，打开页面即可使用，不需要登录。
只有在 `config.yml` 里显式启用认证时才会出现登录页，账号密码由你自己设定（上游没有内置默认账号）。

```yaml
# /config/config.yml
authentication:
  require_auth: true
  username: admin
  password_hash: "$2a$10$..."   # 推荐：bcrypt 哈希
  # password: my_plain_secret   # 可选：明文兜底（不推荐，仅自用内网）
```

生成 bcrypt 哈希（无需额外工具，二进制自带）：

```sh
docker run --rm ghcr.io/chaunceyxcx/yt-dlp-web-ui-fixed:latest --hash-password '你的密码'
# 本地：./yt-dlp-webui --hash-password '你的密码'
```

同时必须设置签名密钥，否则令牌可被伪造：

```sh
docker run -e JWT_SECRET="$(openssl rand -hex 32)" ...
```

**OpenID 是什么**：可选的第三方身份提供商登录（Authentik / Keycloak / Google / Authelia 等，基于 OpenID Connect）。
未配置 `openid.use_openid` 时登录页**不再显示**该按钮（旧版按钮永远显示，点击后跳转到空授权地址）。
新接口 `GET /auth/config`（公开）返回 `{require_auth, openid, has_password, has_plaintext_password}`，
登录页据此决定显示什么，并在"已启用认证但未配置账号密码"时给出明确提示。

### 8. 「创建任务没反应」的根因修复

- **失败任务被前端过滤掉**：元数据获取失败的任务 `info.url` 为空，`SocketSubscriber` 的
  `filter(f => !!f.info.url)` 让它**永远不显示**。现已取消该过滤；服务端在创建任务时即写入
  `url`/`original_url`，快照新增 `url` 与 `error`（最后一条 yt-dlp 错误），任务列表直接显示失败原因并可一键重试。
- **RPC 错误被静默吞掉**：`sendHTTP` 不检查 HTTP 状态与 JSON-RPC `error`，`download()` 也没有
  `return` Promise，导致鉴权失败/参数被拒时界面毫无反应。现在统一抛错并弹出提示，
  快捷下载逐条 `await` 并统计成功/失败条数。
- **未登录时不再建立 RPC 连接**：WebSocket 握手 400 与跳转到错误页的问题已消除，
  认证状态确认前不渲染需要鉴权的页面（避免 `/api/v1/version`、`/api/v1/template/all` 的 400 噪音）。

### 9. 语言统一

登录页过去是硬编码英文，其余页面跟随语言设置（默认英文），因此总是"半中半英"。
现在控制台全部页面（外壳/首页/任务/设置/登录）共用同一语言源 `console/i18n.ts`，
默认跟随浏览器语言（中文浏览器即全中文），顶栏与登录页都提供 中文/EN 切换；
未迁移的旧页面继续使用原有 i18n 词条，读取的是同一个 `language` 设置。

### 10. 性能与卡顿：为什么没有改用 gin

先量后改，结论是**瓶颈不在 Go 后端，也不在路由框架**：

| 实测项 | 结果 |
|---|---|
| `Store.All()` 1000 个任务 | 0.65 ms |
| 2000 个任务快照 JSON 序列化 | 11 ms / 1.4 MB |
| 首页 12s 连续观测（Playwright） | 60 fps、0 个 long task、320 DOM 节点 |

换成 gin 只会替换 chi 的约 20 条路由，RPC 层用的是标准库 `net/rpc` 的 jsonrpc 编解码，
拿不到任何收益，却要重写全部已验证的逻辑（参数白名单、快照、队列、认证、Twitch 监控…），
所以**不做**整体重写。真正产生卡顿感的是前端的无谓重绘与空转轮询，已按以下方式修掉：

- **快照指纹去重**：`SocketSubscriber` 每秒收到同一份任务列表时不再 `setDownloads`，
  空闲时整个页面零重绘（之前每秒全量重渲染任务列表）；
- **空闲降频**：所有任务都处于终态（完成/失败）时，轮询间隔自动放大到 5 倍（默认 1s → 5s）；
  实测空闲 12 秒内 WebSocket 帧数从 12 降到 3；
- **行级 memo**：`TaskRow` 用 `React.memo` + 稳定回调，只有真正变化的行才重渲染；
- **减少同步写盘**：速度曲线每 2s 采样，但 `localStorage` 每 10s 才写一次；
- **磁盘探测**：`freeSpace` 从 30s 改为 5 分钟一次，并区分"读取失败"（显示 `—`）与真实值。

如果后续还需要更顺滑的体验，下一步是**服务端事件推送**（状态变化时主动推帧，彻底去掉轮询）
加上任务列表虚拟滚动（几百条任务时）；这属于增量改造，不是换框架。

### 11. 磁盘可用显示 1024.0 TiB

`server/sys/fs.go` 的 `FreeSpace()` 丢掉了 `unix.Statfs` 的错误返回值：`download_path`
写错或还没创建时，`stat` 结构体是零值/垃圾值，UI 便显示出一个离谱的数字。现在：
statfs 失败会向上返回错误（前端显示 `—` 与"读取失败（检查 download_path）"），
块大小为 0 时回退到 `Frsize`，并补充单元测试；`fmtBytes` 也扩展到 PiB/EiB，
数值悬停可看到精确字节数（便于用 `df -h /downloads` 核对）。

### 12. Instagram：哪些链接 yt-dlp 支持，哪些必然失败

对照 yt-dlp 2026.12.12 的 `_VALID_URL` 实测分类：

| 链接形式 | 提取器 | 结果 |
|---|---|---|
| `/p/<id>`、`/reel/<id>`、`/tv/<id>`（可带用户名） | `InstagramIE` | ✅ 支持，但**必须带有效 cookies**，否则 `Instagram sent an empty media response` |
| `/stories/<用户>[/<id>]` | `InstagramStoryIE` | ✅ 支持（需 cookies） |
| `/explore/tags/<标签>` | `InstagramTagIE` | ✅ 支持 |
| `/<用户>`（主页） | `InstagramUserIE` | ❌ 上游 `_WORKING = False`，仍抓已移除的 `sharedData`；**带 cookies 也失败** |
| `/<用户>/reels/`、`/<用户>/tagged/`、`/<用户>/p/`、`/accounts/...`、`/share/...` | 无 | ❌ `Unsupported URL`（或落到 generic 提取器后被 429） |

另外，`HTTP Error 429` 是 Instagram 对**服务器 IP** 的限流，与 cookies 无关：本机实测
`curl`（浏览器 UA）访问主页返回 302 跳登录、yt-dlp 返回 429，而 `/p/<id>` 返回 200。

控制台据此给出精确提示（而不是只显示红字）：主页 → 建议 gallery-dl；不支持的形式 → 指出应改成
`/p/<id>` 或 `/reel/<id>`；429 → 提示限流并建议降频或 `--proxy`。提交前也会先行预警。

### 12b. Instagram 主页链接为什么必然失败

即使用最新版 yt-dlp（2026.12.12）也一样：`InstagramUserIE` 仍标着 `_WORKING = False`，
`_parse_graphql()` 还在抓 `window._sharedData`，而 Instagram 早已从主页 HTML 移除该字段。
这是上游问题，任何 Web UI 都修不了。现在控制台会：

- 提交主页链接（`instagram.com/<user>/`）时先给出黄色警告；
- 任务失败行额外显示可操作提示：改用单条帖子/短视频链接（`/p/…`、`/reel/…`，由另一个仍可用的提取器处理），并在「设置 → 站点 Cookies」填入已登录 cookies。

### 13. gallery-dl 协同工作（v4.2.0）

yt-dlp 处理不了的链接现在自动交给 [gallery-dl](https://github.com/mikf/gallery-dl)：它和 yt-dlp 并列成为第二个
下载器，**共用同一任务队列、同一任务列表、同一份 cookies**（`/config/cookies.txt`）。

**自动路由**（`server/internal/downloaders/routing.go`，默认模式 `auto`）：

| 链接 | 交给谁 |
|---|---|
| Instagram `/<用户>/`（主页）、`/<用户>/reels/`、`/accounts/…`、`/share/…` 等 yt-dlp 无提取器的形式 | **gallery-dl** |
| `/p/<id>`、`/reel/<id>`、`/stories/<用户>`、`/explore/tags/<标签>` 及其它站点 | yt-dlp |
| 手动选择 `yt-dlp` / `gallery-dl`（界面下拉框或 API `downloader` 字段） | 按选择 |

**参数隔离**：UI 里的 yt-dlp 参数（`--no-mtime`、`--write-thumbnail`、`-o` 模板…）语义与 gallery-dl 完全不同，
自动路由到 gallery-dl 时会**丢弃**这些参数、从干净默认值开始（否则会被 gallery-dl 白名单拒绝，
任务只显示"查看运行日志"这种无用提示）。手动选择 gallery-dl 时仍按白名单校验你填的参数。

**失败原因一定可见**：gallery-dl / yt-dlp 的每条早期失败路径（参数被拒、路径越界、管道错误、
二进制缺失、进程无输出退出）都会写入任务快照的 `error` 字段，界面直接显示具体原因而不是通用文案。

**自动回退**：yt-dlp 以「这个工具处理不了」的失败退出时（`Unsupported URL`、`No video formats found`、
`Unable to extract data`、`Instagram sent an empty media response`），且**尚未落盘任何文件**，
队列会自动用 gallery-dl 重新排队同一链接，原任务保留并标注「已自动改用 gallery-dl 重新排队」。
429 限流不会触发回退（换工具也没用）。

**实现要点**：

- 新增 `GalleryDlDownloader`，实现与 yt-dlp 相同的 `Downloader` 接口（Start/Stop/Status/快照恢复），
  任务列表里带 `gallery-dl` 徽标；gallery-dl 没有百分比进度，显示为不确定进度条 + 已落盘文件数；
- 目标目录固定 `--dest <下载目录>` 并做 `filepath.Rel` 越界校验；默认注入 `--sleep-request 6-12`
  （可在 `gallery_dl.sleep_request` 配置），cookies 复用同一份文件；
- 参数白名单：允许 `--range/--filter/--include/--exclude/--sleep-request/--proxy/--user-agent/--referer/--retries/--timeout/--filename/--write-metadata/--videos/--images/--captions/--skip` 等，
  明确拒绝 `--exec`、`--postprocessor`、`-o/--option`、`--config`、`--archive`、`-d/--dest` 等能执行命令或越界写文件的值；
- 二进制路径 `paths.gallery_dl_path`（默认 `gallery-dl`，容器里已随镜像安装），缺失时任务直接报错并说明原因；
- 快照恢复支持 `gallery-dl` 类型任务；重试按钮会沿用原任务的下载器。

**界面**：新建下载右侧「下载器」下拉（自动（推荐）/ yt-dlp / gallery-dl）；任务行显示 `gallery-dl` 徽标、
`已落盘 N 个文件`；gallery-dl 任务失败时不再显示「yt-dlp 提取器不可用」这类只针对 yt-dlp 的提示。

**容器**：`Dockerfile` 增加 `pip install gallery-dl`；`gallery-dl` 可直接用同一份 cookies 抓主页/图片帖：

```sh
# 界面上直接贴主页链接即可（自动走 gallery-dl）
# 或命令行（容器内）
docker exec -it <容器> gallery-dl --cookies /config/cookies.txt --sleep-request 8 \
  -d /downloads "https://www.instagram.com/<user>/"
```

**测试**：`gallerydl_test.go` 用可执行的 stub 二进制覆盖参数白名单、越界路径、错误捕获、
文件计数、自动路由与回退判定；前端新增下载器相关单测（共 25 个）。

### 14. 文件浏览：路径翻倍修复 + 越权漏洞（v4.2.3）

**Bug**：文件浏览点进子目录报 `no such file or directory`，错误里路径被拼了两遍
（`…/downloads/` + `…/downloads/instagram`）。原因：后端 `walkDir` 返回**绝对路径**，
前端 `fetcherSubfolder` 用字符串切割把它转成"相对路径"——该逻辑假设下载根目录只有一层
（上游 Docker 的 `/downloads`），换成任意其它形状的根（如 `/tmp/docs-home/ytdlp-webui/downloads`）
就会剥错层级，再把剥剩下的部分拼回根上。

**修复**：前端删掉全部字符串算术，直接把条目的绝对路径作为 `subdir` 回传；
后端 `resolveInRoot` 统一归一化（相对路径拼根、绝对路径直接用），并校验解析结果必须在下载目录内。

**顺带修掉的越权漏洞**（同一套路径处理）：

- `POST /filebrowser/delete` 接受**任意绝对路径**并直接 `os.Remove` —— 之前可以删下载目录外的任意文件；
- `GET /filebrowser/v/<b64>`、`/filebrowser/d/<b64>` 的校验用的是 `strings.Contains(dir, root)`
  子串匹配，兄弟目录（如 `/data/downloads-evil`）可绕过 —— 现改为基于 `filepath.Rel` 的严格包含校验。

`..` 上一级条目改为前端直接取 `dirname`。新增 `handlers_test.go`（根内/相对/绝对/兄弟目录/穿越拒绝）。

### 15. 任务即时回显 + 提速（v4.3.0）

**真正的卡顿根因是 WebSocket 响应延迟一个请求**：`server/rpc/handlers.go` 里 `c.NextWriter()`
写完响应后**从不调用 `writer.Close()`**，gorilla/websocket 会把帧缓冲到下一条消息才冲刷出去 ——
于是每次 RPC 响应都要等下一次轮询 tick，空闲时正好 5 秒。表现就是"新建任务要好几秒才出现、
删除要好几秒才消失"。修复：`writer.Close()` 之后响应立刻发出，实测：

| 操作 | 修复前 | 修复后 |
|---|---|---|
| 提交任务 → 列表出现 | 1.6–2.0 s | **32–96 ms** |
| 删除任务 → 从列表消失 | 4.5 s | **54–136 ms** |

同时 `server/rpc/wrapper.go` 的 `Call()` 改为等待缓冲区出现**完整 JSON 响应**再返回
（原先等 codec Close，net/rpc 的 goroutine 可能在响应写完前就 Close → 响应随机丢失），
新增 200 次迭代的回归测试。

另外：前端模板下拉**始终显示**（空模板时给出创建指引），套用后 toast 提示；
提交/重试/停止/删除/批量操作后都会立刻触发一次 `Service.Running`，不等轮询。

### 16. 订阅任务：每天增量拉取主页（v4.3.0）

订阅（`/subscriptions`）现在支持主页类链接：

- **路由**：`instagram.com/<用户>/` 等 yt-dlp 无法枚举的 URL 由 **gallery-dl** 执行，
  其余仍走 yt-dlp 的"取最新一条"逻辑；
- **增量**：每个订阅在 `local_database_path/subscriptions/<订阅 id>.archive` 维护自己的
  gallery-dl 下载归档（`--download-archive`）—— gallery-dl 记录已下载的帖子 id，下次运行自动跳过，
  于是每天只拉取新增媒体；
- **默认每天**：新建订阅默认 cron `0 3 * * *`（每天凌晨 3 点），界面里带说明文字；
- 修复：订阅提交时把**未带 id 的入参**传给调度器，导致所有订阅共用 `.archive`（归档路径丢了 id）；
- 修复：订阅参数只取了第一个空格分隔项（`FindAllString(..., 1)`）。

### 17. Cookies 增量解析合并（v4.3.0）

`POST /api/v1/cookies` 现在与已存储的 cookies **合并**：同名更新、新名追加、未提到的保留
（按 域名+名字 匹配）。于是重登后只需粘贴轮换的 `sessionid`，不会丢掉其它 cookie。
响应带 `{count, added, updated, total, domain}`，设置页提示"增量合并完成：新增 X、更新 Y，共 Z 个"。
空内容仍表示清空。仍然兼容 Netscape 文件、DevTools 字符串与 Set-Cookie 属性。

### 18. gallery-dl 与 yt-dlp 下载路径一致（v4.3.0）

之前 gallery-dl 会自己加一层提取器目录（`instagram/<user>/`），与 yt-dlp 的 `-o root/<模板>` 不一致。
现在 gallery-dl 通过临时配置文件固定布局：

```json
{ "base-directory": "<下载根目录>",
  "extractor": { "directory": ["<模板目录部分>"], "filename": "<模板文件名部分>" } }
```

- 模板仍按 yt-dlp 语义翻译：`%(uploader|PostUrl)s/%(id)s-%(fulltitle,title)s.%(ext)s`
  → 目录 `["{username}"]`、文件名 `{post_shortcode}-{title|description}.{extension}`；
  备选字段（`,`/`|` 分隔）转成 gallery-dl 的 `{a|b}` 备选；
- 模板缺 `.%(ext)s` 时与 yt-dlp 一样自动补扩展名（`buildFilename`）；
- 实测同一模板下两个下载器都落在 `<root>/<目录>/<文件名>.<ext>`。

### 19. Frontend hygiene

- `tsc --noEmit` now passes: the missing `src/services/subscriptions.ts`
  module was added and stylesheet/font side-effect imports are declared in
  `src/vite-env.d.ts`.
- `pnpm test` runs vitest (12 tests around argument parsing).

---

## Instagram / authenticated sites

A profile URL like `https://www.instagram.com/<user>/` uses the
`instagram:user` extractor, which upstream yt-dlp marks `_WORKING = False`: it
relies on `window._sharedData`, which Instagram removed from the profile page
in 2023. **No web UI can fix that** — updating yt-dlp through the UI helps when
the extractor gets repaired upstream, and uploading your Instagram cookies in
the UI (Settings → Cookies) helps for content that only needs authentication.
Single posts/reels (`/p/...`, `/reel/...`) use a different extractor and usually
work.

---

## 本地启动（不用 Docker）

### 0. 依赖

| 组件 | 版本 | 说明 |
|---|---|---|
| Go | ≥ 1.26 | 编译后端（前端产物会被 `go:embed` 进二进制） |
| Node + pnpm | ≥ 20 / pnpm 12 | 构建前端 |
| ffmpeg | 任意近期版本 | yt-dlp 音视频合并 |
| yt-dlp | 最新版 | 视频站点下载（`pip install -U yt-dlp`） |
| gallery-dl | 最新版（1.32+） | Instagram 主页 / 图片帖（`pip install -U gallery-dl` 或 `pipx install gallery-dl`） |

```sh
go version && node -v && pnpm -v
yt-dlp --version && gallery-dl --version && ffmpeg -version | head -1
```

### 1. 构建

```sh
git clone https://github.com/ChaunceyXCX/yt-dlp-web-ui-fixed.git
cd yt-dlp-web-ui-fixed

make all            # = cd frontend && pnpm install && pnpm build，然后 go build -o yt-dlp-webui main.go
```

> `go build` 依赖 `frontend/dist`（`//go:embed frontend/dist/...`），所以**必须先构建前端**；`make all` 已包含这一步。

### 2. 写配置文件

```sh
mkdir -p "$HOME/ytdlp-webui"/{downloads,config}

cat > "$HOME/ytdlp-webui/config/config.yml" <<EOF
server:
  host: 0.0.0.0
  port: 3033
  queue_size: 2            # 并发下载数

paths:
  download_path: $HOME/ytdlp-webui/downloads     # 下载目录（必须是绝对路径）
  local_database_path: $HOME/ytdlp-webui/config  # bbolt 数据库 + cookies.txt
  downloader_path: yt-dlp                        # yt-dlp 可执行文件
  gallery_dl_path: gallery-dl                    # gallery-dl 可执行文件（IG 主页/图片帖）
  js_runtime_path: ""                            # 装了 deno 可写 "deno:/usr/bin/deno"

gallery_dl:
  sleep_request: "6-12"    # gallery-dl 请求间隔（秒），防 429

# 认证默认关闭；需要时取消注释
# authentication:
#   require_auth: true
#   username: admin
#   password_hash: ""      # 用 ./yt-dlp-webui --hash-password '你的密码' 生成
EOF
```

也可以全部用环境变量覆盖（前缀 `APP_`，`.` 换成 `_`）：`APP_SERVER_PORT=3033`、
`APP_PATHS_DOWNLOAD_PATH=/data/downloads`、`APP_AUTHENTICATION_REQUIRE_AUTH=true`。
启用认证时务必同时设置 `JWT_SECRET`（`export JWT_SECRET=$(openssl rand -hex 32)`）。

### 3. 启动

```sh
./yt-dlp-webui --conf "$HOME/ytdlp-webui/config/config.yml"
# 浏览器打开 http://localhost:3033
```

后台跑：`nohup ./yt-dlp-webui --conf ... > ytdlp-webui.log 2>&1 &`

### 4. 自检（可选）

```sh
curl -s http://127.0.0.1:3033/api/v1/version          # {"rpcVersion":..,"ytdlpVersion":"2026.12.12"}
curl -s http://127.0.0.1:3033/auth/config             # {"require_auth":false,"openid":false,...}
curl -s http://127.0.0.1:3033/api/v1/cookies          # {"cookies":"","path":"/.../cookies.txt"}
```

### 5. 开发模式（前端热更新）

```sh
# 终端 A：后端（先 make fe 生成一次 dist，go:embed 才能编译）
go run main.go --conf "$HOME/ytdlp-webui/config/config.yml"

# 终端 B：Vite dev server
cd frontend && pnpm dev          # http://localhost:5173

# 打开 5173 后：设置 → 服务器地址填 localhost、端口填 3033，刷新页面即可连上 3033 的后端
```

### 6. 本地测试

```sh
go vet ./... && go test ./... -count=1
cd frontend && npx tsc --noEmit && pnpm test && pnpm build
```

### 7. 常见问题

- **`gallery-dl` 任务报 `failed to start gallery-dl`**：本机没装或不在 `PATH`；装好后在 `config.yml`
  里用 **绝对路径** 指定 `paths.gallery_dl_path`（如 `/usr/local/bin/gallery-dl`）。
- **`download_path` 报 `the provided output path is not valid`**：路径要落在下载目录内，且用绝对路径。
- **Instagram 主页失败 `HTTP redirect to login page`**：先在「设置 → 站点 Cookies」粘贴浏览器 Cookie
  （DevTools 的 `k=v; k2=v2` 字符串会自动转 Netscape），再重试。
- **HTTP 429**：Instagram 对服务器 IP 限流，调大 `gallery_dl.sleep_request` 或给 gallery-dl 参数加 `--proxy`。

---
# yt-dlp Web UI

A not so terrible web ui for yt-dlp. 

High performance extendeable web ui and RPC server for yt-dlp with low impact on resources.

Created for the only purpose of *fetching* videos from my server/nas and monitor upcoming livestreams. 

**Docker images are available on [Docker Hub](https://hub.docker.com/r/marcobaobao/yt-dlp-webui) or [ghcr.io](https://github.com/marcopiovanello/yt-dlp-web-ui/pkgs/container/yt-dlp-web-ui)**.

```sh
docker pull marcobaobao/yt-dlp-webui:v4
```
```sh
# latest stable (upstream)
docker pull ghcr.io/marcopiovanello/yt-dlp-web-ui:v4
```
```sh
# this fork
docker pull ghcr.io/chaunceyxcx/yt-dlp-web-ui-fixed:latest
```

## Donate to yt-dlp-webui development
[PayPal](https://paypal.me/marcofw)

*Keeps the project alive!* 😃

## Community stuff
Feel free to join :)

[Discord](https://discord.gg/GZAX5FfGzE)

## Some screeshots
![image](https://github.com/user-attachments/assets/fc43a3fb-ecf9-449d-b5cb-5d5635020c00)
![image](https://github.com/user-attachments/assets/3210f6ac-0dd8-403c-b839-3c24ff7d7d00)
![image](https://github.com/user-attachments/assets/16450a40-cda6-4c8b-9d20-8ec36282f6ed)

## Video showcase
[app.webm](https://github.com/marcopiovanello/yt-dlp-web-ui/assets/35533749/91545bc4-233d-4dde-8504-27422cb26964)

## Settings

The currently avaible settings are:
-   Server address
-   Switch theme
-   Extract audio
-   Switch language
-   Optional format selection
-   Override the output filename
-   Override the output path
-   Pass custom yt-dlp arguments safely
-   Download queue (limit concurrent downloads)

## Format selection

This feature is disabled by default as this intended to be used to retrieve the best quality automatically.

To enable it just go to the settings page and enable the **Enable video/audio formats selection** flag!

## [Docker](https://github.com/marcopiovanello/yt-dlp-web-ui/pkgs/container/yt-dlp-web-ui) run
```sh
docker pull marcobaobao/yt-dlp-webui
docker run -d -p 3033:3033 -v <your dir>:/downloads marcobaobao/yt-dlp-webui
```

Or with docker but building the container manually.

```sh
docker build -t yt-dlp-webui .
docker run -d -p 3033:3033 -v <your dir>:/downloads yt-dlp-webui

docker run -d -p 3033:3033 \
  -v <your dir>:/downloads \  
  -v <your dir>:/config \ # optional
  yt-dlp-webui

```

If you opt to add authentication, write a `config.yml` in the `/config` volume
(the v2 `--auth --user --pass` flags no longer exist):

```sh
HASH=$(docker run --rm ghcr.io/chaunceyxcx/yt-dlp-web-ui-fixed:latest --hash-password 'your_password')

cat > ./config/config.yml <<EOF
server:
  port: 3033
paths:
  download_path: /downloads
  local_database_path: /config
authentication:
  require_auth: true
  username: admin
  password_hash: "$HASH"
EOF

docker run -d \
    -p 3033:3033 \
    -e JWT_SECRET="$(openssl rand -hex 32)" \
    -v /path/to/downloads:/downloads \
    -v /path/to/config:/config \
    ghcr.io/chaunceyxcx/yt-dlp-web-ui-fixed:latest
```

The queue size is configured with `server.queue_size` (or `APP_SERVER_QUEUE_SIZE=2`).

### Docker Compose
```yaml
services:
  yt-dlp-webui:
    image: marcobaobao/yt-dlp-webui
    ports:
      - 3033:3033
    volumes:
      - <your dir>:/downloads # replace <your dir> with a directory on your host system
    healthcheck:
      test: curl -f http://localhost:3033 || exit 1
    restart: unless-stopped
```

### ⚡ One-Click Deploy

| Cloud Provider | Deploy Button |
|----------------|---------------|
| AWS | <a href="https://deploystack.io/deploy/marcopiovanello-yt-dlp-web-ui?provider=aws&language=cfn"><img src="https://raw.githubusercontent.com/deploystackio/deploy-templates/refs/heads/main/.assets/img/aws.svg" height="38"></a> |
| DigitalOcean | <a href="https://deploystack.io/deploy/marcopiovanello-yt-dlp-web-ui?provider=do&language=dop"><img src="https://raw.githubusercontent.com/deploystackio/deploy-templates/refs/heads/main/.assets/img/do.svg" height="38"></a> |
| Render | <a href="https://deploystack.io/deploy/marcopiovanello-yt-dlp-web-ui?provider=rnd&language=rnd"><img src="https://raw.githubusercontent.com/deploystackio/deploy-templates/refs/heads/main/.assets/img/rnd.svg" height="38"></a> |

<sub>Generated by <a href="https://deploystack.io/c/marcopiovanello-yt-dlp-web-ui" target="_blank">DeployStack.io</a></sub>

## [Prebuilt binaries](https://github.com/marcopiovanello/yt-dlp-web-ui/releases) installation

```sh
# download the latest release from the releases page
mv yt-dlp-webui_linux-[your_system_arch] /usr/local/bin/yt-dlp-webui

# /home/user/downloads as an example and yt-dlp in $PATH
yt-dlp-webui --out /home/user/downloads

# specifying yt-dlp path
yt-dlp-webui --out /home/user/downloads --driver /opt/soemdir/yt-dlp

# specifying using a config file
yt-dlp-webui --conf /home/user/.config/yt-dlp-webui.conf
```

### Arguments

v4 only takes two flags (the v2 flags `-auth -user -pass -out -qs ...` were removed
upstream and are **not** recognised by this build — everything goes through the
config file or the `APP_*` environment variables):

```sh
Usage yt-dlp-webui:
  -conf string
        Config file path (default "./config.yml")
  -hash-password string
        Print a bcrypt hash for authentication.password_hash and exit
```

### Config file

The config file **overwrites** the defaults. With Docker it lives in the mounted
`/config` volume as `config.yml`.

```yaml
server:
  host: 0.0.0.0            # default 0.0.0.0
  port: 3033               # default 3033
  queue_size: 4            # concurrent downloads, default = CPU count (min 2)

paths:
  download_path: /downloads          # where files are saved (default ".")
  downloader_path: yt-dlp            # yt-dlp executable
  local_database_path: /config       # bbolt db + cookies.txt live here
  js_runtime_path: "deno:/usr/bin/deno"

logging:
  enable_file_logging: false
  log_path: yt-dlp-webui.log

# Authentication is OFF by default: no username, no password, no login page.
authentication:
  require_auth: false
  username: ""
  password_hash: ""        # bcrypt, generate with --hash-password
  password: ""             # optional plaintext fallback (not recommended)

# Optional third party login (Authentik, Keycloak, Google, Authelia, ...)
openid:
  use_openid: false
  provider_url: ""
  client_id: ""
  client_secret: ""
  redirect_url: ""
  email_whitelist: []

frontend:
  frontend_path: ""        # serve the UI from disk instead of the embedded build

auto_archive: false

twitch:
  client_id: ""
  client_secret: ""
  check_interval: 5m
```

Every key can also be set through an environment variable with the `APP_`
prefix and `_` instead of `.`, e.g. `APP_SERVER_PORT=3033`,
`APP_PATHS_DOWNLOAD_PATH=/downloads`,
`APP_AUTHENTICATION_REQUIRE_AUTH=true`. `JWT_SECRET` (no prefix) signs the
login tokens and must be set when authentication is enabled.


## Manual installation
```sh
# the dependencies are: yt-dlp, ffmpeg, nodejs, go, make.

make all
```
## Open-API
Navigate to `/openapi` to see the related swagger.


## Extendable
You dont'like the Material feel?
Want to build your own frontend? We got you covered 🤠

`yt-dlp-webui` now exposes a nice **JSON-RPC 1.0** interface through Websockets and HTTP-POST
It is **planned** to also expose a **gRPC** server.

For more information open an issue on GitHub and I will provide more info ASAP.

## Custom frontend
To load a custom frontend you need to specify its path either in the config file ([see config file](#config-file)) or via flags.

The frontend needs to follow this structure:
```
path/to/my/frontend
├── assets
│   ├── js-chunk-1.js (example)
│   ├── js-chunk-2.js (example)
│   ├── style.css (example)
└── index.html
```

`assets` is where the resources will be loaded.  
`index.html` is the entrypoint.

## Nix
This repo adds support for Nix(OS) in various ways through a `flake-parts` flake. 
For more info, please refer to the [official documentation](https://nixos.org/learn/).

## What yt-dlp-webui is not
`yt-dlp-webui` isn't your ordinary website where to download stuff from the internet, so don't try asking for links of where this is hosted. It's a self hosted platform for a Linux NAS.

## Troubleshooting
-   **It says that it isn't connected.**
    - In some circumstances, you must set the server ip address or hostname in the settings section (gear icon).
-   **The download  doesn't start.**
    - Simply, yt-dlp process takes a lot of time to fire up. (yt-dlp isn't fast especially if you have a lower-end/low-power NAS/server/desktop. Furthermore some yt-dlp builds are slower than others)
