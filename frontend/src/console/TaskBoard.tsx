import { ArrowDownWideNarrow, Ban, CheckSquare, RotateCcw, Search, Square, Trash2, XOctagon } from 'lucide-react'
import { useAtomValue } from 'jotai'
import { useMemo, useState } from 'react'
import { activeDownloadsState } from '../atoms/downloads'
import { useToast } from '../hooks/toast'
import { useRPC } from '../hooks/useRPC'
import type { RPCResult } from '../types'
import { fmtEta, fmtSpeed, hostOf, percentNumber, statusLabel, statusTone, taskStatus, type TaskStatus } from './data'
import { Badge, Button, EmptyState, Panel, ProgressBar, Select, TextInput, cx } from './ui'

type Filter = 'all' | 'active' | 'completed' | 'errored'
type Sort = 'recent' | 'progress' | 'speed' | 'status'

const filterTabs: Array<{ key: Filter; label: string }> = [
  { key: 'all', label: '全部' },
  { key: 'active', label: '进行中' },
  { key: 'completed', label: '已完成' },
  { key: 'errored', label: '失败' },
]

const isActive = (t: RPCResult) => {
  const s = taskStatus(t)
  return s === 'downloading' || s === 'pending'
}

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

function TaskRow({ task, selected, onSelect }: {
  task: RPCResult
  selected: boolean
  onSelect: (checked: boolean) => void
}) {
  const { client } = useRPC()
  const { pushMessage } = useToast()
  const status = taskStatus(task)
  const percent = percentNumber(task.progress.percentage)

  const retry = () => {
    client.download({ url: task.info.url, args: retryArgs(task) })
    pushMessage('已重新加入下载队列', 'success')
  }

  return (
    <div className={cx('group flex gap-3 px-4 py-3 transition-colors hover:bg-ink-800/50', selected && 'bg-pulse-500/[0.04]')}>
      <div className="pt-1">
        <button
          onClick={() => onSelect(!selected)}
          className="cursor-pointer text-ink-400 hover:text-pulse-300"
          aria-label={selected ? '取消选择' : '选择任务'}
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
          无预览
        </div>
      )}

      <div className="min-w-0 flex-1 space-y-1.5">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <p className="truncate text-[13px] font-medium text-ink-100" title={task.info.title || task.info.url}>
              {task.info.title || task.info.url || '获取元数据中…'}
            </p>
            <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-ink-400">
              <Badge tone={statusTone[status]}>{statusLabel[status]}</Badge>
              <span className="num">{hostOf(task.info.url)}</span>
              {task.info.resolution && <span className="num">{task.info.resolution}</span>}
              {status === 'downloading' && (
                <span className="num text-pulse-300">{fmtSpeed(task.progress.speed)} · ETA {fmtEta(task.progress.eta)}</span>
              )}
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-1 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100">
            {(status === 'errored' || status === 'completed') && (
              <Button variant="ghost" className="px-2" title="重试" onClick={retry}>
                <RotateCcw size={14} />
              </Button>
            )}
            {isActive(task) && (
              <Button variant="ghost" className="px-2" title="停止" onClick={() => client.kill(task.id)}>
                <Ban size={14} />
              </Button>
            )}
            <Button variant="ghost" className="px-2 hover:text-rose-400" title="从列表移除" onClick={() => client.clear(task.id)}>
              <Trash2 size={14} />
            </Button>
          </div>
        </div>

        {(status === 'downloading' || status === 'pending') && (
          <div className="flex items-center gap-3">
            <ProgressBar value={status === 'pending' ? 0 : percent} indeterminate={status === 'pending'} />
            <span className="num w-14 shrink-0 text-right text-[11px] text-ink-300">
              {status === 'pending' ? '等待中' : `${percent.toFixed(1)}%`}
            </span>
          </div>
        )}

        {status === 'completed' && task.output.savedFilePath && (
          <p className="num truncate text-[11px] text-ink-500" title={task.output.savedFilePath}>
            → {task.output.savedFilePath}
          </p>
        )}
        {status === 'errored' && (
          <p className="text-[11px] text-rose-400/90">
            下载失败：请查看「日志」页定位原因，常见为链接失效、需要登录 cookies 或提取器暂不支持。
          </p>
        )}
      </div>
    </div>
  )
}

export default function TaskBoard() {
  const tasks = useAtomValue(activeDownloadsState)
  const { client } = useRPC()
  const { pushMessage } = useToast()

  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')
  const [sort, setSort] = useState<Sort>('recent')
  const [selected, setSelected] = useState<Set<string>>(new Set())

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
      .filter((t) => !q || `${t.info.title} ${t.info.url}`.toLowerCase().includes(q))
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

  const allVisibleSelected = visible.length > 0 && visible.every((t) => selected.has(t.id))

  const toggleAll = () => {
    setSelected((prev) => {
      if (allVisibleSelected) return new Set()
      return new Set([...prev, ...visible.map((t) => t.id)])
    })
  }

  const selectedTasks = tasks.filter((t) => selected.has(t.id))

  const batch = (action: 'retry' | 'clear' | 'kill') => {
    const targets = action === 'retry'
      ? selectedTasks.filter((t) => taskStatus(t) === 'errored')
      : action === 'kill'
        ? selectedTasks.filter(isActive)
        : selectedTasks

    if (targets.length === 0) {
      pushMessage('当前选择没有可执行该操作的任务', 'info')
      return
    }

    for (const t of targets) {
      if (action === 'retry') client.download({ url: t.info.url, args: retryArgs(t) })
      if (action === 'clear') client.clear(t.id)
      if (action === 'kill') client.kill(t.id)
    }

    pushMessage(`已对 ${targets.length} 个任务执行${action === 'retry' ? '重试' : action === 'kill' ? '停止' : '移除'}`, 'success')
    setSelected(new Set())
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
            placeholder="搜索标题或链接…"
            className="py-1.5 pl-8 text-[12px]"
          />
        </div>

        <div className="flex items-center gap-1.5 text-ink-400">
          <ArrowDownWideNarrow size={13} />
          <Select value={sort} onChange={(e) => setSort(e.target.value as Sort)}>
            <option value="recent">最新优先</option>
            <option value="progress">按进度</option>
            <option value="speed">按速度</option>
            <option value="status">按状态</option>
          </Select>
        </div>
      </div>

      {selected.size > 0 && (
        <div className="animate-rise flex flex-wrap items-center gap-2 border-b border-pulse-500/20 bg-pulse-500/[0.06] px-4 py-2">
          <span className="num text-[12px] text-pulse-300">已选 {selected.size} 项</span>
          <Button variant="outline" className="py-1 text-[12px]" onClick={() => batch('retry')}>
            <RotateCcw size={12} /> 重试失败
          </Button>
          <Button variant="outline" className="py-1 text-[12px]" onClick={() => batch('kill')}>
            <XOctagon size={12} /> 停止
          </Button>
          <Button variant="danger" className="py-1 text-[12px]" onClick={() => batch('clear')}>
            <Trash2 size={12} /> 移除
          </Button>
          <Button variant="ghost" className="ml-auto py-1 text-[12px]" onClick={() => setSelected(new Set())}>
            取消选择
          </Button>
        </div>
      )}

      <div className="flex items-center gap-2 border-b border-ink-700/40 px-4 py-1.5 text-[11px] text-ink-500">
        <button onClick={toggleAll} className="flex cursor-pointer items-center gap-1.5 hover:text-ink-200">
          {allVisibleSelected ? <CheckSquare size={13} className="text-pulse-400" /> : <Square size={13} />}
          全选当前列表
        </button>
        <span className="ml-auto num">{visible.length} 条记录</span>
      </div>

      <div className="divide-y divide-ink-700/40">
        {visible.map((task) => (
          <TaskRow
            key={task.id}
            task={task}
            selected={selected.has(task.id)}
            onSelect={(checked) => setSelected((prev) => {
              const next = new Set(prev)
              if (checked) next.add(task.id)
              else next.delete(task.id)
              return next
            })}
          />
        ))}
      </div>

      {visible.length === 0 && (
        <EmptyState
          title={tasks.length === 0 ? '队列空空如也' : '没有匹配的任务'}
          hint={tasks.length === 0
            ? '在上方粘贴链接即可开始。任务进度、速度与失败原因都会实时显示在这里。'
            : '试试切换状态过滤，或清空搜索关键字。'}
        />
      )}

      {tasks.length > 0 && (
        <div className="flex justify-end border-t border-ink-700/40 px-4 py-2">
          <Button
            variant="ghost"
            className="text-[12px]"
            onClick={() => {
              client.clearCompleted()
              pushMessage('已清理所有已完成任务', 'success')
            }}
          >
            清理已完成
          </Button>
        </div>
      )}
    </Panel>
  )
}

// re-exported for the shell's status light