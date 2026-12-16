import { ArrowDownWideNarrow, Ban, CheckSquare, RotateCcw, Search, Square, Trash2, XOctagon } from 'lucide-react'
import { useAtomValue } from 'jotai'
import { memo, useCallback, useMemo, useState } from 'react'
import { activeDownloadsState } from '../atoms/downloads'
import { useToast } from '../hooks/toast'
import { useRPC } from '../hooks/useRPC'
import type { RPCResult } from '../types'
import { downloaderOf, fmtEta, fmtSpeed, hostOf, instagramUrlKind, isGalleryDl, isRateLimited, percentNumber, refreshTasks, statusText, statusTone, taskStatus, type TaskStatus } from './data'
import { useConsoleLang } from './i18n'
import { Badge, Button, EmptyState, Panel, ProgressBar, Select, TextInput, cx } from './ui'

type Filter = 'all' | 'active' | 'completed' | 'errored'
type Sort = 'recent' | 'progress' | 'speed' | 'status'

const strings = {
  zh: {
    filterAll: '全部',
    filterActive: '进行中',
    filterCompleted: '已完成',
    filterErrored: '失败',
    search: '搜索标题或链接…',
    sortRecent: '最新优先',
    sortProgress: '按进度',
    sortSpeed: '按速度',
    sortStatus: '按状态',
    selected: (n: number) => `已选 ${n} 项`,
    retryFailed: '重试失败',
    stop: '停止',
    remove: '移除',
    deselect: '取消选择',
    selectAll: '全选当前列表',
    records: (n: number) => `${n} 条记录`,
    clearCompleted: '清理已完成',
    noPreview: '无预览',
    fetchingMetadata: '获取元数据中…',
    waiting: '等待中',
    retryTitle: '重试',
    stopTitle: '停止',
    removeTitle: '从列表移除',
    selectTask: '选择任务',
    deselectTask: '取消选择',
    noRetryUrl: '该任务没有可重试的链接',
    requeued: '已重新加入下载队列',
    retryFailedMsg: (e: string) => `重试失败：${e}`,
    removeFailedMsg: (e: string) => `移除失败：${e}`,
    stopFailedMsg: (e: string) => `停止失败：${e}`,
    missingUrl: '缺少链接',
    nothingToDo: '当前选择没有可执行该操作的任务',
    batchDone: (label: string, n: number) => `已对 ${n} 个任务执行${label}`,
    batchPartial: (label: string, n: number) => `${label}完成，${n} 个任务操作失败`,
    labelRetry: '重试',
    labelStop: '停止',
    labelRemove: '移除',
    cleared: '已清理所有已完成任务',
    clearFailedMsg: (e: string) => `清理失败：${e}`,
    emptyTitle: '队列空空如也',
    emptyHint: '在上方粘贴链接即可开始。任务进度、速度与失败原因都会实时显示在这里。',
    noMatchTitle: '没有匹配的任务',
    noMatchHint: '试试切换状态过滤，或清空搜索关键字。',
    genericError: '下载失败：请查看「运行日志」定位原因（常见为链接失效、需要登录 cookies 或提取器暂不支持）。',
    igProfileHint: '这是 Instagram 主页链接：yt-dlp 的 instagram:user 提取器已被上游标记为不可用（仍依赖 Instagram 已移除的 sharedData），带 cookies 也一样。主页请用 gallery-dl；单条帖子/短视频（/p/… 或 /reel/…）才归 yt-dlp 管。',
    igUnsupportedHint: 'yt-dlp 没有这种 Instagram 链接形式的提取器（只支持 /p/<id>、/reel/<id>、/stories/<用户>、/explore/tags/<标签> 和主页）。例如 /<用户>/reels/ 会被判为 Unsupported URL，请改成具体的 /reel/<id> 链接。',
    rateLimitHint: 'Instagram 对当前服务器 IP 限流（HTTP 429），与 cookies 无关：降低提交频率、等待几分钟，或在参数里加 --proxy 走住宅代理。',
    filesCount: (n: number) => `已落盘 ${n} 个文件`,
    galleryDlBadge: 'gallery-dl',
  },
  en: {
    filterAll: 'All',
    filterActive: 'Active',
    filterCompleted: 'Completed',
    filterErrored: 'Failed',
    search: 'Search title or url…',
    sortRecent: 'Newest first',
    sortProgress: 'By progress',
    sortSpeed: 'By speed',
    sortStatus: 'By status',
    selected: (n: number) => `${n} selected`,
    retryFailed: 'Retry failed',
    stop: 'Stop',
    remove: 'Remove',
    deselect: 'Clear selection',
    selectAll: 'Select all in view',
    records: (n: number) => `${n} tasks`,
    clearCompleted: 'Clear completed',
    noPreview: 'no preview',
    fetchingMetadata: 'fetching metadata…',
    waiting: 'waiting',
    retryTitle: 'Retry',
    stopTitle: 'Stop',
    removeTitle: 'Remove from the list',
    selectTask: 'Select task',
    deselectTask: 'Deselect',
    noRetryUrl: 'This task has no url to retry',
    requeued: 'Re-added to the download queue',
    retryFailedMsg: (e: string) => `Retry failed: ${e}`,
    removeFailedMsg: (e: string) => `Remove failed: ${e}`,
    stopFailedMsg: (e: string) => `Stop failed: ${e}`,
    missingUrl: 'missing url',
    nothingToDo: 'No selected task can run this action',
    batchDone: (label: string, n: number) => `${label} applied to ${n} tasks`,
    batchPartial: (label: string, n: number) => `${label} done, ${n} tasks failed`,
    labelRetry: 'Retry',
    labelStop: 'Stop',
    labelRemove: 'Remove',
    cleared: 'All completed tasks cleared',
    clearFailedMsg: (e: string) => `Clear failed: ${e}`,
    emptyTitle: 'The queue is empty',
    emptyHint: 'Paste a link above to start. Progress, speed and failure reasons show up here in real time.',
    noMatchTitle: 'No matching task',
    noMatchHint: 'Try another status filter or clear the search box.',
    genericError: 'Download failed: check the Logs page (expired link, missing cookies or an unsupported extractor are the usual causes).',
    igProfileHint: 'This is an Instagram profile url: yt-dlp\'s instagram:user extractor is marked broken upstream (it still relies on the sharedData blob Instagram removed), cookies do not help. Use gallery-dl for profiles; only single posts/reels (/p/…, /reel/…) belong to yt-dlp.',
    igUnsupportedHint: 'yt-dlp has no extractor for this Instagram url shape (only /p/<id>, /reel/<id>, /stories/<user>, /explore/tags/<tag> and bare profiles). /<user>/reels/ for instance is rejected as Unsupported URL: use a concrete /reel/<id> link.',
    rateLimitHint: 'Instagram is rate limiting this server IP (HTTP 429), cookies are irrelevant: slow down, wait a few minutes, or add --proxy to route through a residential proxy.',
    filesCount: (n: number) => `${n} file(s) written`,
    galleryDlBadge: 'gallery-dl',
  },
} as const

type S = typeof strings.zh

const isActive = (t: RPCResult) => {
  const s = taskStatus(t)
  return s === 'downloading' || s === 'pending'
}

/** the task url, present even when the metadata fetch failed */
const taskUrl = (task: RPCResult): string => task.url || task.info.url || ''

/** rebuild a CLI string from the stored argv of a previous task */
const retryArgs = (task: RPCResult): string => {
  const params = task.params ?? []
  const args: string[] = []

  for (let i = 0; i < params.length; i++) {
    const p = params[i]
    // the backend generated output path is dropped, it will be rebuilt anyway
    if (p === '-o') {
      i++
      continue
    }
    args.push(/\s/.test(p) ? `"${p.replaceAll('"', '\\"')}"` : p)
  }

  return args.join(' ')
}

const errorMessage = (e: unknown): string => (e instanceof Error ? e.message : String(e))

const TaskRow = memo(function TaskRow({ task, selected, onSelect, s, lang }: {
  task: RPCResult
  selected: boolean
  onSelect: (checked: boolean) => void
  s: S
  lang: 'zh' | 'en'
}) {
  const { client } = useRPC()
  const { pushMessage } = useToast()
  const status = taskStatus(task)
  const percent = percentNumber(task.progress.percentage)
  const galleryDl = isGalleryDl(task)

  // one actionable hint per failure cause, in order of specificity
  const hint = (() => {
    if (status !== 'errored') return undefined

    if (galleryDl) {
      return isRateLimited(task.error) ? s.rateLimitHint : undefined
    }

    const kind = instagramUrlKind(taskUrl(task))
    if (kind === 'profile') return s.igProfileHint
    if (kind === 'unsupported') return s.igUnsupportedHint
    if (isRateLimited(task.error)) return s.rateLimitHint

    return undefined
  })()

  const retry = async () => {
    const url = taskUrl(task)
    if (!url) {
      pushMessage(s.noRetryUrl, 'warning')
      return
    }

    try {
      await client.download({ url, args: retryArgs(task), downloader: downloaderOf(task) })
      pushMessage(s.requeued, 'success')
      refreshTasks()
    } catch (e) {
      pushMessage(s.retryFailedMsg(errorMessage(e)), 'error')
    }
  }

  return (
    <div className={cx('group flex gap-3 px-4 py-3 transition-colors hover:bg-ink-800/50', selected && 'bg-pulse-500/[0.04]')}>
      <div className="pt-1">
        <button
          onClick={() => onSelect(!selected)}
          className="cursor-pointer text-ink-400 hover:text-pulse-300"
          aria-label={selected ? s.deselectTask : s.selectTask}
        >
          {selected ? <CheckSquare size={16} className="text-pulse-400" /> : <Square size={16} />}
        </button>
      </div>

      {task.info.thumbnail ? (
        <img
          src={task.info.thumbnail}
          alt=""
          loading="lazy"
          className="hidden h-14 w-24 shrink-0 rounded-lg border border-ink-700 object-cover sm:block"
        />
      ) : (
        <div className="hidden h-14 w-24 shrink-0 items-center justify-center rounded-lg border border-ink-700 bg-ink-800 text-[10px] text-ink-500 sm:flex">
          {s.noPreview}
        </div>
      )}

      <div className="min-w-0 flex-1 space-y-1.5">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <p className="truncate text-[13px] font-medium text-ink-100" title={task.info.title || taskUrl(task)}>
              {task.info.title || taskUrl(task) || s.fetchingMetadata}
            </p>
            <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-ink-400">
              <Badge tone={statusTone[status]}>{statusText(status, lang)}</Badge>
              {galleryDl && <Badge tone="accent">{s.galleryDlBadge}</Badge>}
              <span className="num">{hostOf(taskUrl(task))}</span>
              {task.info.resolution && <span className="num">{task.info.resolution}</span>}
              {status === 'downloading' && (
                <span className="num text-pulse-300">{fmtSpeed(task.progress.speed)} · ETA {fmtEta(task.progress.eta)}</span>
              )}
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-1 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100">
            {(status === 'errored' || status === 'completed') && (
              <Button variant="ghost" className="px-2" title={s.retryTitle} onClick={() => void retry()}>
                <RotateCcw size={14} />
              </Button>
            )}
            {isActive(task) && (
              <Button
                variant="ghost"
                className="px-2"
                title={s.stopTitle}
                onClick={() => void client.kill(task.id).then(refreshTasks).catch((e: Error) => pushMessage(s.stopFailedMsg(e.message), 'error'))}
              >
                <Ban size={14} />
              </Button>
            )}
            <Button
              variant="ghost"
              className="px-2 hover:text-rose-400"
              title={s.removeTitle}
              onClick={() => void client.clear(task.id).then(refreshTasks).catch((e: Error) => pushMessage(s.removeFailedMsg(e.message), 'error'))}
            >
              <Trash2 size={14} />
            </Button>
          </div>
        </div>

        {(status === 'downloading' || status === 'pending') && (
          <div className="flex items-center gap-3">
            <ProgressBar
              value={status === 'pending' ? 0 : percent}
              // gallery-dl has no percentage: it just writes file after file
              indeterminate={status === 'pending' || galleryDl}
            />
            <span className="num w-14 shrink-0 text-right text-[11px] text-ink-300">
              {status === 'pending' ? s.waiting : galleryDl ? s.filesCount(task.files ?? 0) : `${percent.toFixed(1)}%`}
            </span>
          </div>
        )}

        {status === 'completed' && task.output.savedFilePath && (
          <p className="num truncate text-[11px] text-ink-500" title={task.output.savedFilePath}>
            {galleryDl ? s.filesCount(task.files ?? 0) + ' · ' : '→ '}{task.output.savedFilePath}
          </p>
        )}
        {status === 'errored' && (
          <>
            <p className="num text-[11px] leading-4 break-all text-rose-400/90">
              {task.error || s.genericError}
            </p>
            {hint && (
              <p className="rounded-lg border border-amber-400/25 bg-amber-400/[0.06] px-2.5 py-1.5 text-[11px] leading-4 text-amber-400">
                {hint}
              </p>
            )}
          </>
        )}
      </div>
    </div>
  )
}, (prev, next) =>
  // only re-render the row whose own data changed, not the whole list
  prev.task === next.task
  && prev.selected === next.selected
  && prev.onSelect === next.onSelect
  && prev.s === next.s
  && prev.lang === next.lang,
)

export default function TaskBoard() {
  const tasks = useAtomValue(activeDownloadsState)
  const { client } = useRPC()
  const { pushMessage } = useToast()
  const lang = useConsoleLang()
  const s = strings[lang] as S

  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')
  const [sort, setSort] = useState<Sort>('recent')
  const [selected, setSelected] = useState<Set<string>>(new Set())

  const filterTabs: Array<{ key: Filter; label: string }> = [
    { key: 'all', label: s.filterAll },
    { key: 'active', label: s.filterActive },
    { key: 'completed', label: s.filterCompleted },
    { key: 'errored', label: s.filterErrored },
  ]

  const counts = useMemo(() => ({
    all: tasks.length,
    active: tasks.filter(isActive).length,
    completed: tasks.filter((t) => taskStatus(t) === 'completed').length,
    errored: tasks.filter((t) => taskStatus(t) === 'errored').length,
  }), [tasks])

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase()
    const statusOrder: Record<TaskStatus, number> = { downloading: 0, pending: 1, errored: 2, live: 3, completed: 4 }

    return tasks
      .filter((t) => {
        if (filter === 'active') return isActive(t)
        if (filter === 'completed') return taskStatus(t) === 'completed'
        if (filter === 'errored') return taskStatus(t) === 'errored'
        return true
      })
      .filter((t) => !q || `${t.info.title} ${taskUrl(t)}`.toLowerCase().includes(q))
      .sort((a, b) => {
        switch (sort) {
          case 'progress':
            return percentNumber(b.progress.percentage) - percentNumber(a.progress.percentage)
          case 'speed':
            return (b.progress.speed || 0) - (a.progress.speed || 0)
          case 'status':
            return statusOrder[taskStatus(a)] - statusOrder[taskStatus(b)]
          default:
            return (b.info.created_at || '').localeCompare(a.info.created_at || '')
        }
      })
  }, [tasks, filter, query, sort])

  const handleRowSelect = useCallback((id: string, checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev)
      if (checked) next.add(id)
      else next.delete(id)
      return next
    })
  }, [])

  const allVisibleSelected = visible.length > 0 && visible.every((t) => selected.has(t.id))

  const toggleAll = () => {
    setSelected((prev) => {
      if (allVisibleSelected) return new Set()
      return new Set([...prev, ...visible.map((t) => t.id)])
    })
  }

  const rowHandlers = useMemo(() => {
    const map = new Map<string, (checked: boolean) => void>()
    for (const t of tasks) {
      map.set(t.id, (checked) => handleRowSelect(t.id, checked))
    }
    return map
  }, [tasks, handleRowSelect])

  const selectedTasks = tasks.filter((t) => selected.has(t.id))

  const batch = async (action: 'retry' | 'clear' | 'kill') => {
    const targets = action === 'retry'
      ? selectedTasks.filter((t) => taskStatus(t) === 'errored')
      : action === 'kill'
        ? selectedTasks.filter(isActive)
        : selectedTasks

    if (targets.length === 0) {
      pushMessage(s.nothingToDo, 'info')
      return
    }

    let failed = 0

    for (const t of targets) {
      try {
        if (action === 'retry') {
          const url = taskUrl(t)
          if (!url) throw new Error(s.missingUrl)
          await client.download({ url, args: retryArgs(t), downloader: downloaderOf(t) })
        }
        if (action === 'clear') await client.clear(t.id)
        if (action === 'kill') await client.kill(t.id)
        // keep the list in sync right away for batch operations too
      } catch {
        failed++
      }
    }

    const label = action === 'retry' ? s.labelRetry : action === 'kill' ? s.labelStop : s.labelRemove
    pushMessage(failed > 0 ? s.batchPartial(label, failed) : s.batchDone(label, targets.length), failed > 0 ? 'warning' : 'success')
    setSelected(new Set())
    refreshTasks()
  }

  return (
    <Panel className="overflow-hidden">
      <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-4 py-3">
        <div className="flex rounded-lg border border-ink-700 bg-ink-900/60 p-0.5">
          {filterTabs.map((tab) => (
            <button
              key={tab.key}
              onClick={() => setFilter(tab.key)}
              className={cx(
                'cursor-pointer rounded-md px-3 py-1 text-[12px] transition-colors',
                filter === tab.key ? 'bg-ink-700 text-ink-100' : 'text-ink-400 hover:text-ink-200',
              )}
            >
              {tab.label}
              <span className="num ml-1.5 text-[11px] text-ink-400">{counts[tab.key]}</span>
            </button>
          ))}
        </div>

        <div className="relative min-w-[160px] flex-1 sm:max-w-xs">
          <Search size={13} className="absolute top-1/2 left-2.5 -translate-y-1/2 text-ink-500" />
          <TextInput
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={s.search}
            className="py-1.5 pl-8 text-[12px]"
          />
        </div>

        <div className="flex items-center gap-1.5 text-ink-400">
          <ArrowDownWideNarrow size={13} />
          <Select value={sort} onChange={(e) => setSort(e.target.value as Sort)}>
            <option value="recent">{s.sortRecent}</option>
            <option value="progress">{s.sortProgress}</option>
            <option value="speed">{s.sortSpeed}</option>
            <option value="status">{s.sortStatus}</option>
          </Select>
        </div>
      </div>

      {selected.size > 0 && (
        <div className="animate-rise flex flex-wrap items-center gap-2 border-b border-pulse-500/20 bg-pulse-500/[0.06] px-4 py-2">
          <span className="num text-[12px] text-pulse-300">{s.selected(selected.size)}</span>
          <Button variant="outline" className="py-1 text-[12px]" onClick={() => void batch('retry')}>
            <RotateCcw size={12} /> {s.retryFailed}
          </Button>
          <Button variant="outline" className="py-1 text-[12px]" onClick={() => void batch('kill')}>
            <XOctagon size={12} /> {s.stop}
          </Button>
          <Button variant="danger" className="py-1 text-[12px]" onClick={() => void batch('clear')}>
            <Trash2 size={12} /> {s.remove}
          </Button>
          <Button variant="ghost" className="ml-auto py-1 text-[12px]" onClick={() => setSelected(new Set())}>
            {s.deselect}
          </Button>
        </div>
      )}

      <div className="flex items-center gap-2 border-b border-ink-700/40 px-4 py-1.5 text-[11px] text-ink-500">
        <button onClick={toggleAll} className="flex cursor-pointer items-center gap-1.5 hover:text-ink-200">
          {allVisibleSelected ? <CheckSquare size={13} className="text-pulse-400" /> : <Square size={13} />}
          {s.selectAll}
        </button>
        <span className="ml-auto num">{s.records(visible.length)}</span>
      </div>

      <div className="divide-y divide-ink-700/40">
        {visible.map((task) => (
          <TaskRow
            key={task.id}
            task={task}
            s={s}
            lang={lang}
            selected={selected.has(task.id)}
            onSelect={rowHandlers.get(task.id)!}
          />
        ))}
      </div>

      {visible.length === 0 && (
        <EmptyState
          title={tasks.length === 0 ? s.emptyTitle : s.noMatchTitle}
          hint={tasks.length === 0 ? s.emptyHint : s.noMatchHint}
        />
      )}

      {tasks.length > 0 && (
        <div className="flex justify-end border-t border-ink-700/40 px-4 py-2">
          <Button
            variant="ghost"
            className="text-[12px]"
            onClick={() => {
              client.clearCompleted()
                ?.then(() => {
                  pushMessage(s.cleared, 'success')
                  refreshTasks()
                })
                .catch((e: Error) => pushMessage(s.clearFailedMsg(e.message), 'error'))
            }}
          >
            {s.clearCompleted}
          </Button>
        </div>
      )}
    </Panel>
  )
}