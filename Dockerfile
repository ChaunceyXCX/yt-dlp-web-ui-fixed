# Build:  docker build -t yt-dlp-webui .
# Run:    docker run -p 3033:3033 -v ./downloads:/downloads -v ./config:/config yt-dlp-webui

FROM node:24-slim AS ui
ENV PNPM_HOME="/pnpm"
ENV PATH="$PNPM_HOME:$PATH"
# the exact pnpm version is pinned in frontend/package.json (packageManager)
RUN corepack enable
WORKDIR /usr/src/yt-dlp-webui/frontend

# dependency layer is cached until the manifest or the lockfile changes;
# pnpm-workspace.yaml carries the build-script allow list required by pnpm 12
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

COPY frontend/ ./
RUN pnpm build


FROM golang:1.26 AS build
WORKDIR /usr/src/yt-dlp-webui

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=ui /usr/src/yt-dlp-webui/frontend/dist /usr/src/yt-dlp-webui/frontend/dist

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags '-s -w' -o yt-dlp-webui main.go


FROM python:3-alpine

RUN apk update && \
    apk add ffmpeg ca-certificates curl wget gnutls deno --no-cache && \
    pip install --break-system-packages "yt-dlp[default,curl-cffi,mutagen,pycryptodomex,phantomjs,secretstorage]" gallery-dl

# yt-dlp is installed through pip, so "Update yt-dlp" in the UI updates it
# through pip as well (see server/updater). YTDLP_WEBUI_PYTHON can override the
# interpreter used for that update.
#
# gallery-dl handles what yt-dlp cannot: Instagram profiles, image only posts
# and other gallery sites. It shares the same cookies file and task list.
ENV YTDLP_WEBUI_PYTHON="python3"

VOLUME /downloads /config

WORKDIR /app

COPY --from=build /usr/src/yt-dlp-webui/yt-dlp-webui /app

ENV APP_PATHS_DOWNLOAD_PATH="/downloads"
ENV APP_PATHS_LOCAL_DATABASE_PATH="/config"
ENV APP_PATHS_JS_RUNTIME_PATH="deno:/usr/bin/deno"

EXPOSE 3033
ENTRYPOINT [ "./yt-dlp-webui", "--conf", "/config/config.yml"]