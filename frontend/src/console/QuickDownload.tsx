import { ClipboardPaste, ChevronDown, ListPlus, ScanSearch, Send, X } from 'lucide-react'
import { useAtom, useAtomValue } from 'jotai'
import { Suspense, useMemo, useState } from 'react'
import { customArgsState, filenameTemplateState, savedTemplatesState } from '../atoms/downloadTemplate'
import { settingsState } from '../atoms/settings'
import { connectedState } from '../atoms/status'
import { useToast } from '../hooks/toast'
import { useRPC } from '../hooks/useRPC'
import type { CustomTemplate, DLFormat, DLMetadata } from '../types'
import { toFormatArgs } from '../utils'
import { fmtBytes } from './data'
import { Badge, Button, Panel, Select, Spinner, TextInput, cx } from './ui'

function TemplatePicker({ onPick }: { onPick: (tpl: CustomTemplate) => void }) {
  const templates = useAtomValue(savedTemplatesState)
  if (templates.length === 0) return null

  return (
    <Select
      value=""
      onChange={(e) => {
        const tpl = templates.find((t) => t.id === e.target.value)
        if (tpl) onPick(tpl)
      }}
      title="套用已保存的参数模板"
    >
      <option value="">套用模板…</option>
      {templates.map((t) => (
        <option key={t.id} value={t.id}>{t.name}</option>
      ))}
    </Select>
  )
}

function FormatPicker({ formats, video, audio, best, onVideo, onAudio, onBest }: {
  formats: DLMetadata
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
    `${f.format_id} · ${f.resolution || f.format_note || 'audio'} · ${f.filesize_approx ? fmtBytes(f.filesize_approx) : '未知大小'}`

  return (
    <div className="grid gap-2 rounded-lg border border-ink-700 bg-ink-900/50 p-3 sm:grid-cols-3">
      <label className="space-y-1">
        <span className="text-[11px] text-ink-400">最佳（单文件）</span>
        <Select className="w-full" value={best} onChange={(e) => onBest(e.target.value)}>
          <option value="">不指定</option>
          <option value={formats.best.format_id}>best · {formats.best.resolution}</option>
        </Select>
      </label>
      <label className="space-y-1">
        <span className="text-[11px] text-ink-400">视频轨</span>
        <Select className="w-full" value={video} onChange={(e) => onVideo(e.target.value)}>
          <option value="">自动</option>
          {videos.map((f) => <option key={f.format_id} value={f.format_id}>{label(f)}</option>)}
        </Select>
      </label>
      <label className="space-y-1">
        <span className="text-[11px] text-ink-400">音频轨</span>
        <Select className="w-full" value={audio} onChange={(e) => onAudio(e.target.value)}>
          <option value="">自动</option>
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

  const [url, setUrl] = useState('')
  const [showAdvanced, setShowAdvanced] = useState(false)
  const [formats, setFormats] = useState<DLMetadata>()
  const [loadingFormats, setLoadingFormats] = useState(false)
  const [video, setVideo] = useState('')
  const [audio, setAudio] = useState('')
  const [best, setBest] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const urlCount = url.split('\n').filter((l) => l.trim()).length

  const buildArgs = () => {
    const codes = [video, audio, best].filter(Boolean)
    return `${toFormatArgs(codes)} ${customArgs}`.replace(/  +/g, ' ').trim()
  }

  const submit = async (onlyUrl?: string) => {
    const lines = (onlyUrl ? [onlyUrl] : url.split('\n')).map((l) => l.trim()).filter(Boolean)
    if (lines.length === 0) {
      pushMessage('请先粘贴一个或多个下载链接', 'warning')
      return
    }

    setSubmitting(true)
    try {
      for (const line of lines) {
        client.download({
          url: line,
          args: buildArgs(),
          renameTo: settings.fileRenaming ? filenameTemplate : '',
        })
      }
      pushMessage(`已提交 ${lines.length} 个下载任务`, 'success')
      setUrl('')
      setFormats(undefined)
      setVideo('')
      setAudio('')
      setBest('')
    } catch (e) {
      pushMessage(`提交失败：${e instanceof Error ? e.message : String(e)}`, 'error')
    } finally {
      setSubmitting(false)
    }
  }

  const pasteFromClipboard = async () => {
    try {
      const text = await navigator.clipboard.readText()
      if (!text.trim()) {
        pushMessage('剪贴板里没有内容', 'info')
        return
      }
      setUrl((prev) => (prev.trim() ? `${prev.trim()}\n${text.trim()}` : text.trim()))
    } catch {
      pushMessage('浏览器拒绝了剪贴板读取，请直接 Ctrl+V 粘贴', 'warning')
    }
  }

  const resolveFormats = () => {
    const target = url.split('\n').map((l) => l.trim()).filter(Boolean)[0]
    if (!target) {
      pushMessage('先输入一个链接再解析格式', 'warning')
      return
    }

    setLoadingFormats(true)
    client.formats(target)
      ?.then((res) => {
        if (res.result._type === 'playlist') {
          pushMessage('播放列表不支持逐格式选择，将按默认策略下载', 'info')
          return
        }
        setFormats(res.result)
      })
      .catch(() => pushMessage('格式解析失败，请检查链接或 cookies', 'error'))
      .finally(() => setLoadingFormats(false))
  }

  return (
    <Panel className="overflow-hidden">
      <div className="flex items-center justify-between gap-3 border-b border-ink-700/70 px-5 py-3.5">
        <div className="flex items-center gap-2.5">
          <ListPlus size={17} className="text-pulse-400" />
          <h2 className="text-sm font-semibold">新建下载</h2>
          <Badge tone="accent">支持批量 · 每行一个链接</Badge>
        </div>
        <Suspense fallback={null}>
          <TemplatePicker onPick={(tpl) => { setCustomArgs(tpl.content); setShowAdvanced(true) }} />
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
            placeholder="粘贴视频 / 帖子 / 播放列表链接，支持多行批量…"
            className="focus-ring num w-full resize-y rounded-xl border border-ink-600 bg-ink-900/80 px-4 py-3 text-[13px] leading-6 text-ink-100 placeholder:font-sans placeholder:text-ink-500"
          />
          {url && (
            <button
              onClick={() => setUrl('')}
              title="清空"
              className="absolute top-2.5 right-2.5 cursor-pointer rounded-md p-1 text-ink-400 hover:bg-ink-700 hover:text-ink-100"
            >
              <X size={14} />
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button variant="primary" onClick={() => void submit()} disabled={!connected || submitting}>
            {submitting ? <Spinner /> : <Send size={14} />}
            开始下载{urlCount > 1 ? `（${urlCount} 个）` : ''}
          </Button>
          <Button variant="ghost" onClick={() => void pasteFromClipboard()}>
            <ClipboardPaste size={14} /> 从剪贴板粘贴
          </Button>
          <Button variant="ghost" onClick={resolveFormats} disabled={loadingFormats || !connected}>
            {loadingFormats ? <Spinner /> : <ScanSearch size={14} />} 解析格式
          </Button>
          <span className="ml-auto hidden text-[11px] text-ink-500 sm:inline">⌘/Ctrl + Enter 快速提交</span>
          <button
            onClick={() => setShowAdvanced((v) => !v)}
            className="flex cursor-pointer items-center gap-1 text-[12px] text-ink-400 hover:text-pulse-300"
          >
            高级参数 <ChevronDown size={13} className={cx('transition-transform', showAdvanced && 'rotate-180')} />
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
          />
        )}

        {showAdvanced && (
          <div className="animate-rise grid gap-3 border-t border-ink-700/60 pt-3">
            <label className="block space-y-1.5">
              <span className="text-[11px] tracking-wide text-ink-400">yt-dlp 参数（已做安全校验与引号解析）</span>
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
                <span className="text-[11px] tracking-wide text-ink-400">文件名模板</span>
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