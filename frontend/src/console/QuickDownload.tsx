import { ClipboardPaste, ChevronDown, ListPlus, ScanSearch, Send, X } from 'lucide-react'
import { useAtom, useAtomValue } from 'jotai'
import { Suspense, useMemo, useState } from 'react'
import { customArgsState, downloaderState, filenameTemplateState, savedTemplatesState } from '../atoms/downloadTemplate'
import { settingsState } from '../atoms/settings'
import { connectedState } from '../atoms/status'
import { useToast } from '../hooks/toast'
import { useRPC } from '../hooks/useRPC'
import type { CustomTemplate, DLFormat, DLMetadata } from '../types'
import { toFormatArgs } from '../utils'
import { fmtBytes, instagramUrlKind, refreshTasks } from './data'
import { useConsoleLang } from './i18n'
import { Badge, Button, Panel, Select, Spinner, TextInput, cx } from './ui'

const strings = {
  zh: {
    applyTemplate: '套用已保存的参数模板',
    pickTemplate: '套用参数模板…',
    noTemplatesOption: '暂无模板 — 在「设置 → 参数模板」创建',
    templateApplied: (name: string) => `已套用模板「${name}」`,
    unknownSize: '未知大小',
    best: '最佳（单文件）',
    unspecified: '不指定',
    videoTrack: '视频轨',
    audioTrack: '音频轨',
    auto: '自动',
    needUrl: '请先粘贴一个或多个下载链接',
    submitFailed: (e: string) => `提交失败：${e}`,
    submitted: (n: number) => `已提交 ${n} 个下载任务`,
    clipboardEmpty: '剪贴板里没有内容',
    clipboardDenied: '浏览器拒绝了剪贴板读取，请直接 Ctrl+V 粘贴',
    needUrlForFormats: '先输入一个链接再解析格式',
    playlistFormats: '播放列表不支持逐格式选择，将按默认策略下载',
    formatsFailed: '格式解析失败，请检查链接或 cookies',
    title: '新建下载',
    batchBadge: '支持批量 · 每行一个链接',
    placeholder: '粘贴视频 / 帖子 / 播放列表链接，支持多行批量…',
    clear: '清空',
    start: (n: number) => (n > 1 ? `开始下载（${n} 个）` : '开始下载'),
    paste: '从剪贴板粘贴',
    resolve: '解析格式',
    shortcut: '⌘/Ctrl + Enter 快速提交',
    advanced: '高级参数',
    argsLabel: 'yt-dlp 参数（已做安全校验与引号解析）',
    filenameLabel: '文件名模板',
    downloaderLabel: '下载器',
    downloaderAuto: '自动（推荐）',
    downloaderAutoHint: 'Instagram 主页等 yt-dlp 处理不了的链接自动交给 gallery-dl；yt-dlp 失败时也会自动回退',
    downloaderYtDlp: 'yt-dlp',
    downloaderGalleryDl: 'gallery-dl',
    igProfileWarning: '检测到 Instagram 主页链接：yt-dlp 的主页提取器上游已不可用，建议改用单条帖子 /p/… 或 /reel/… 链接（并配置 cookies）。',
    igUnsupportedWarning: '检测到 yt-dlp 不支持的 Instagram 链接形式（如 /<用户>/reels/）：请改成具体的 /p/<id> 或 /reel/<id> 链接。',
  },
  en: {
    applyTemplate: 'Apply a saved argument template',
    pickTemplate: 'Apply argument template…',
    noTemplatesOption: 'No template yet — create one under Settings → Argument templates',
    templateApplied: (name: string) => `Template "${name}" applied`,
    unknownSize: 'unknown size',
    best: 'Best (single file)',
    unspecified: 'Not set',
    videoTrack: 'Video track',
    audioTrack: 'Audio track',
    auto: 'Auto',
    needUrl: 'Paste one or more links first',
    submitFailed: (e: string) => `Submit failed: ${e}`,
    submitted: (n: number) => `${n} download task(s) submitted`,
    clipboardEmpty: 'The clipboard is empty',
    clipboardDenied: 'The browser denied clipboard access, paste with Ctrl+V instead',
    needUrlForFormats: 'Enter a link before resolving formats',
    playlistFormats: 'Per format selection is not supported for playlists, using the default strategy',
    formatsFailed: 'Could not resolve formats, check the link or your cookies',
    title: 'New download',
    batchBadge: 'batch · one link per line',
    placeholder: 'Paste video / post / playlist links, multiple lines supported…',
    clear: 'Clear',
    start: (n: number) => (n > 1 ? `Start (${n})` : 'Start download'),
    paste: 'Paste from clipboard',
    resolve: 'Resolve formats',
    shortcut: '⌘/Ctrl + Enter to submit',
    advanced: 'Advanced',
    argsLabel: 'yt-dlp arguments (validated, quotes are parsed)',
    filenameLabel: 'Filename template',
    downloaderLabel: 'Downloader',
    downloaderAuto: 'Auto (recommended)',
    downloaderAutoHint: 'Links yt-dlp cannot handle (Instagram profiles) go to gallery-dl automatically, with a fallback when yt-dlp gives up',
    downloaderYtDlp: 'yt-dlp',
    downloaderGalleryDl: 'gallery-dl',
    igProfileWarning: 'Instagram profile link detected: yt-dlp\'s profile extractor is broken upstream, use a single post (/p/…) or reel (/reel/…) link instead (with cookies configured).',
    igUnsupportedWarning: 'Instagram url shape not supported by yt-dlp (e.g. /<user>/reels/): use a concrete /p/<id> or /reel/<id> link.',
  },
} as const

type S = typeof strings.zh

function TemplatePicker({ onPick, s, notify }: { onPick: (tpl: CustomTemplate) => void; s: S; notify: (name: string) => void }) {
  const templates = useAtomValue(savedTemplatesState)

  return (
    <Select
      value=""
      onChange={(e) => {
        const tpl = templates.find((t) => t.id === e.target.value)
        if (tpl) {
          onPick(tpl)
          notify(tpl.name)
        }
        e.currentTarget.value = ''
      }}
      title={s.applyTemplate}
    >
      <option value="">{s.pickTemplate}</option>
      {templates.length === 0 && (
        <option value="" disabled>{s.noTemplatesOption}</option>
      )}
      {templates.map((t) => (
        <option key={t.id} value={t.id}>{t.name}</option>
      ))}
    </Select>
  )
}

function FormatPicker({ formats, video, audio, best, onVideo, onAudio, onBest, s }: {
  formats: DLMetadata
  s: S
  video: string
  audio: string
  best: string
  onVideo: (v: string) => void
  onAudio: (v: string) => void
  onBest: (v: string) => void
}) {
  const videos = useMemo(
    () => formats.formats.filter((f) => f.vcodec && f.vcodec !== 'none'),
    [formats],
  )
  const audios = useMemo(
    () => formats.formats.filter((f) => f.acodec && f.acodec !== 'none' && (!f.vcodec || f.vcodec === 'none')),
    [formats],
  )

  const label = (f: DLFormat) =>
    `${f.format_id} · ${f.resolution || f.format_note || 'audio'} · ${f.filesize_approx ? fmtBytes(f.filesize_approx) : s.unknownSize}`

  return (
    <div className="grid gap-2 rounded-lg border border-ink-700 bg-ink-900/50 p-3 sm:grid-cols-3">
      <label className="space-y-1">
        <span className="text-[11px] text-ink-400">{s.best}</span>
        <Select className="w-full" value={best} onChange={(e) => onBest(e.target.value)}>
          <option value="">{s.unspecified}</option>
          <option value={formats.best.format_id}>best · {formats.best.resolution}</option>
        </Select>
      </label>
      <label className="space-y-1">
        <span className="text-[11px] text-ink-400">{s.videoTrack}</span>
        <Select className="w-full" value={video} onChange={(e) => onVideo(e.target.value)}>
          <option value="">{s.auto}</option>
          {videos.map((f) => <option key={f.format_id} value={f.format_id}>{label(f)}</option>)}
        </Select>
      </label>
      <label className="space-y-1">
        <span className="text-[11px] text-ink-400">{s.audioTrack}</span>
        <Select className="w-full" value={audio} onChange={(e) => onAudio(e.target.value)}>
          <option value="">{s.auto}</option>
          {audios.map((f) => <option key={f.format_id} value={f.format_id}>{label(f)}</option>)}
        </Select>
      </label>
    </div>
  )
}

export default function QuickDownload() {
  const { client } = useRPC()
  const { pushMessage } = useToast()
  const connected = useAtomValue(connectedState)
  const settings = useAtomValue(settingsState)
  const [customArgs, setCustomArgs] = useAtom(customArgsState)
  const [filenameTemplate, setFilenameTemplate] = useAtom(filenameTemplateState)
  const [downloader, setDownloader] = useAtom(downloaderState)

  const [url, setUrl] = useState('')
  const [showAdvanced, setShowAdvanced] = useState(false)
  const [formats, setFormats] = useState<DLMetadata>()
  const [loadingFormats, setLoadingFormats] = useState(false)
  const [video, setVideo] = useState('')
  const [audio, setAudio] = useState('')
  const [best, setBest] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const lang = useConsoleLang()
  const s = strings[lang] as S

  const urlCount = url.split('\n').filter((l) => l.trim()).length

  const buildArgs = () => {
    const codes = [video, audio, best].filter(Boolean)
    return `${toFormatArgs(codes)} ${customArgs}`.replace(/  +/g, ' ').trim()
  }

  const submit = async (onlyUrl?: string) => {
    const lines = (onlyUrl ? [onlyUrl] : url.split('\n')).map((l) => l.trim()).filter(Boolean)
    if (lines.length === 0) {
      pushMessage(s.needUrl, 'warning')
      return
    }

    // the instagram profile extractor is broken upstream and some url shapes
    // have no extractor at all: tell the user before the task fails
    const kinds = lines.map(instagramUrlKind)
    if (kinds.includes('unsupported')) {
      pushMessage(s.igUnsupportedWarning, 'warning')
    } else if (kinds.includes('profile')) {
      pushMessage(s.igProfileWarning, 'warning')
    }

    setSubmitting(true)
    try {
      let rejected = 0

      for (const line of lines) {
        try {
          // awaited on purpose: a rejected request (bad token, invalid
          // argument) must be reported instead of silently doing nothing
          await client.download({
            url: line,
            args: buildArgs(),
            renameTo: settings.fileRenaming ? filenameTemplate : '',
            downloader,
          })
        } catch (e) {
          rejected++
          pushMessage(s.submitFailed(e instanceof Error ? e.message : String(e)), 'error')
        }
      }

      const submitted = lines.length - rejected
      if (submitted > 0) {
        pushMessage(s.submitted(submitted), 'success')
        // show the fresh tasks immediately instead of waiting for the poll
        refreshTasks()
      }
      setUrl('')
      setFormats(undefined)
      setVideo('')
      setAudio('')
      setBest('')
    } catch (e) {
      pushMessage(s.submitFailed(e instanceof Error ? e.message : String(e)), 'error')
    } finally {
      setSubmitting(false)
    }
  }

  const pasteFromClipboard = async () => {
    try {
      const text = await navigator.clipboard.readText()
      if (!text.trim()) {
        pushMessage(s.clipboardEmpty, 'info')
        return
      }
      setUrl((prev) => (prev.trim() ? `${prev.trim()}\n${text.trim()}` : text.trim()))
    } catch {
      pushMessage(s.clipboardDenied, 'warning')
    }
  }

  const resolveFormats = () => {
    const target = url.split('\n').map((l) => l.trim()).filter(Boolean)[0]
    if (!target) {
      pushMessage(s.needUrlForFormats, 'warning')
      return
    }

    setLoadingFormats(true)
    client.formats(target)
      ?.then((res) => {
        if (res.result._type === 'playlist') {
          pushMessage(s.playlistFormats, 'info')
          return
        }
        setFormats(res.result)
      })
      .catch(() => pushMessage(s.formatsFailed, 'error'))
      .finally(() => setLoadingFormats(false))
  }

  return (
    <Panel className="overflow-hidden">
      <div className="flex items-center justify-between gap-3 border-b border-ink-700/70 px-5 py-3.5">
        <div className="flex items-center gap-2.5">
          <ListPlus size={17} className="text-pulse-400" />
          <h2 className="text-sm font-semibold">{s.title}</h2>
          <Badge tone="accent">{s.batchBadge}</Badge>
        </div>
        <Suspense fallback={null}>
          <TemplatePicker
            s={s}
            notify={(name) => pushMessage(s.templateApplied(name), 'success')}
            onPick={(tpl) => { setCustomArgs(tpl.content); setShowAdvanced(true) }}
          />
        </Suspense>
      </div>

      <div className="space-y-3 px-5 py-4">
        <div className="relative">
          <textarea
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') void submit()
            }}
            rows={3}
            spellCheck={false}
            placeholder={s.placeholder}
            className="focus-ring num w-full resize-y rounded-xl border border-ink-600 bg-ink-900/80 px-4 py-3 text-[13px] leading-6 text-ink-100 placeholder:font-sans placeholder:text-ink-500"
          />
          {url && (
            <button
              onClick={() => setUrl('')}
              title={s.clear}
              className="absolute top-2.5 right-2.5 cursor-pointer rounded-md p-1 text-ink-400 hover:bg-ink-700 hover:text-ink-100"
            >
              <X size={14} />
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button variant="primary" onClick={() => void submit()} disabled={!connected || submitting}>
            {submitting ? <Spinner /> : <Send size={14} />}
            {s.start(urlCount)}
          </Button>
          <Button variant="ghost" onClick={() => void pasteFromClipboard()}>
            <ClipboardPaste size={14} /> {s.paste}
          </Button>
          <Button variant="ghost" onClick={resolveFormats} disabled={loadingFormats || !connected}>
            {loadingFormats ? <Spinner /> : <ScanSearch size={14} />} {s.resolve}
          </Button>
          <span className="ml-auto hidden text-[11px] text-ink-500 sm:inline">{s.shortcut}</span>
          <label className="flex items-center gap-1.5 text-[12px] text-ink-400" title={downloader === 'auto' ? s.downloaderAutoHint : undefined}>
            {s.downloaderLabel}
            <Select value={downloader} onChange={(e) => setDownloader(e.target.value as typeof downloader)}>
              <option value="auto">{s.downloaderAuto}</option>
              <option value="yt-dlp">{s.downloaderYtDlp}</option>
              <option value="gallery-dl">{s.downloaderGalleryDl}</option>
            </Select>
          </label>
          <button
            onClick={() => setShowAdvanced((v) => !v)}
            className="flex cursor-pointer items-center gap-1 text-[12px] text-ink-400 hover:text-pulse-300"
          >
            {s.advanced} <ChevronDown size={13} className={cx('transition-transform', showAdvanced && 'rotate-180')} />
          </button>
        </div>

        {formats && (
          <FormatPicker
            formats={formats}
            video={video}
            audio={audio}
            best={best}
            onVideo={setVideo}
            onAudio={setAudio}
            onBest={setBest}
            s={s}
          />
        )}

        {showAdvanced && (
          <div className="animate-rise grid gap-3 border-t border-ink-700/60 pt-3">
            <label className="block space-y-1.5">
              <span className="text-[11px] tracking-wide text-ink-400">{s.argsLabel}</span>
              <TextInput
                className="num"
                value={customArgs}
                onChange={(e) => setCustomArgs(e.target.value)}
                placeholder='--no-mtime --write-thumbnail -o "%(uploader)s/%(title)s.%(ext)s"'
                spellCheck={false}
              />
            </label>
            {settings.fileRenaming && (
              <label className="block space-y-1.5">
                <span className="text-[11px] tracking-wide text-ink-400">{s.filenameLabel}</span>
                <TextInput
                  className="num"
                  value={filenameTemplate}
                  onChange={(e) => setFilenameTemplate(e.target.value)}
                  placeholder="%(title)s.%(ext)s"
                  spellCheck={false}
                />
              </label>
            )}
          </div>
        )}
      </div>
    </Panel>
  )
}