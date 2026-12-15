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

### 4. Stored cookies are actually used, and stored safely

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
- 修复：`GET /api/v1/cookies` 在尚无 cookies 文件时返回 500（现返回空串 200）、cookies 路径返回绝对路径、`下载归档` 导航因 v4 后端路由被注释（404）而移除、统计曲线定时器被每次轮询重置导致永不采样；
- 服务端不再把注入的 `-o` / `--cookies` 写回任务参数（否则任务从快照恢复时会报 `param -o not allowed`），并补充回归测试。

### 7. Frontend hygiene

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

## Build from source

Requirements: Go ≥ 1.26, Node ≥ 20, pnpm.

```sh
make all          # builds the frontend then the Go binary (embedded assets)
make fe           # frontend only
go test ./...
cd frontend && npx tsc --noEmit && pnpm test && pnpm build
```

Run `./yt-dlp-webui --conf /path/to/config.yml`. See the sections below for the
full configuration reference (kept from upstream).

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

If you opt to add RPC authentication...
```sh
docker run -d \
    -p 3033:3033 \
    -e JWT_SECRET randomsecret
    -v /path/to/downloads:/downloads \
    -v /path/for/config:/config \ # optional
    marcobaobao/yt-dlp-webui \
    --auth \
    --user your_username \
    --pass your_pass
```

If you wish for limiting the download queue size...

e.g. limiting max 2 concurrent download.
```sh
docker run -d \
    -p 3033:3033 \
    -e JWT_SECRET randomsecret
    -v /path/to/downloads:/downloads \
    marcobaobao/yt-dlp-webui \
    --qs 2
```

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
```sh
Usage yt-dlp-webui:
  -auth
        Enable RPC authentication
  -conf string
        Config file path (default "./config.yml")
  -db string
        local database path (default "local.db")
  -driver string
        yt-dlp executable path (default "yt-dlp")
  -fl
        enable file based logging
  -host string
        Host where server will listen at (default "0.0.0.0")
  -lf string
        set log file location (default "yt-dlp-webui.log")
  -out string
        Where files will be saved (default ".")
  -pass string
        Password required for auth
  -port int
        Port where server will listen at (default 3033)
  -qs int
        Queue size (concurrent downloads) (default 2)
  -session string
        session file path (default ".")
  -user string
        Username required for auth
  -web string
        frontend web resources path
```

### Config file
By running `yt-dlp-webui` in standalone mode you have the ability to also specify a config file.
The config file **will overwrite what have been passed as cli argument**.
With Docker, inside the mounted `/conf` volume inside there must be a file named `config.yml`.

```yaml
# Simple configuration file for yt-dlp webui

---
# Host where server will listen at (default: "0.0.0.0")
#host: 0.0.0.0

# Port where server will listen at (default: 3033)
port: 8989

# Directory where downloaded files will be stored (default: ".")
downloadPath: /home/ren/archive

# [optional] Enable RPC authentication (requires username and password)
require_auth: true
username: my_username
password: my_random_secret

# [optional] The download queue size (default: logical cpu cores)
queue_size: 4 # min. 2

# [optional] Full path to the yt-dlp (default: "yt-dlp")
#downloaderPath: /usr/local/bin/yt-dlp

# [optional] Enable file based logging with rotation (default: false)
#enable_file_logging: false

# [optional] Directory where the log file will be stored (default: ".")
#log_path: .

# [optional] Directory where the session database file will be stored (default: ".")
#session_file_path: .

# [optional] Path where the sqlite database will be created/opened (default: "./local.db")
#local_database_path

# [optional] Path where a custom frontend will be loaded (instead of the embedded one)
#frontend_path: ./web/solid-frontend
```

### Systemd integration
By defining a service file in `/etc/systemd/system/yt-dlp-webui.service` yt-dlp webui can be launched as in background.

```
[Unit]
Description=yt-dlp-webui service file
After=network.target

[Service]
User=some_user
ExecStart=/usr/local/bin/yt-dlp-webui --out /mnt/share/downloads --port 8100

[Install]
WantedBy=multi-user.target
```

```shell
systemctl enable yt-dlp-webui
systemctl start yt-dlp-webui
```
It could be that yt-dlp-webui works correctly when started manually from the console, but with systemd, it does not see the yt-dlp executable, or has issues writing to the database file. One way to fix these issues could be as follows:
```shell
cd
mkdir yt-dlp-webui-workingdir
# optionally move the already existing database file there:
mv local.db yt-dlp-webui-workingdir
nano yt-dlp-webui-workingdir/my.conf
```
The config file format is described above; make sure to include the `downloaderPath` setting (the path can possibly be found by running `which yt-dlp`). For example, one could have:
```
downloadPath: /stuff/media
downloaderPath: /home/your_user/.local/bin/yt-dlp
log_path: /home/your_user/yt-dlp-webui-workingdir
session_file_path: /home/your_user/yt-dlp-webui-workingdir
```
Adjust the Service section in the `/etc/systemd/system/yt-dlp-webui.service` file as follows:
```
[Service]
User=your_user
Group=your_user
WorkingDirectory=/home/your_user/yt-dlp-webui-workingdir
ExecStart=/usr/local/bin/yt-dlp-webui --conf /home/your_user/yt-dlp-webui-workingdir/my.conf
```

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
