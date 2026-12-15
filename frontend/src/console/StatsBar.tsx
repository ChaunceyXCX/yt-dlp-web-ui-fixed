import { Activity, CheckCircle2, Gauge, HardDrive, ListVideo, OctagonAlert } from 'lucide-react'
import { useAtom, useAtomValue } from 'jotai'
import { useEffect, useMemo, useRef, useState } from 'react'
import { activeDownloadsState } from '../atoms/downloads'
import { useRPC } from '../hooks/useRPC'
import { fmtBytes, fmtSpeed, pushSpeedSample, speedHistoryState, taskStatus, totalSpeed } from './data'
import { useConsoleLang } from './i18n'
import { Sparkline } from './ui'

const strings = {
  zh: {
    total: '任务总数',
    queued: (n: number) => `${n} 个排队中`,
    running: '正在下载',
    transferring: '实时传输中',
    idle: '队列空闲',
    done: '已完成',
    successRate: (r: string) => `成功率 ${r}`,
    failed: '失败',
    canRetry: '可批量重试',
    noFailed: '没有失败任务',
    disk: '磁盘可用',
    diskSub: '下载目录所在分区',
    diskError: '读取失败（检查 download_path）',
    speed: '聚合速度',
    samples: (n: number) => `最近 ${n} 次采样 · 每 2 秒`,
  },
  en: {
    total: 'Tasks',
    queued: (n: number) => `${n} queued`,
    running: 'Downloading',
    transferring: 'transferring',
    idle: 'queue idle',
    done: 'Completed',
    successRate: (r: string) => `success ${r}`,
    failed: 'Failed',
    canRetry: 'batch retry available',
    noFailed: 'no failures',
    disk: 'Free disk',
    diskSub: 'download volume',
    diskError: 'unavailable (check download_path)',
    speed: 'Aggregate speed',
    samples: (n: number) => `last ${n} samples · every 2s`,
  },
} as const

type S = typeof strings.zh

function Stat({ icon, label, value, sub, tone = 'text-ink-100', title }: {
  icon: React.ReactNode
  label: string
  value: string
  sub?: string
  tone?: string
  title?: string
}) {
  return (
    <div className="flex min-w-0 items-center gap-3 px-4 py-3.5" title={title}>
      <div className="shrink-0 rounded-lg border border-ink-700 bg-ink-800/70 p-2 text-ink-400">{icon}</div>
      <div className="min-w-0">
        <p className="text-[10px] tracking-[0.14em] text-ink-500 uppercase">{label}</p>
        <p className={`num truncate text-[22px] leading-8 font-semibold ${tone}`}>{value}</p>
        {sub && <p className="truncate text-[11px] text-ink-400">{sub}</p>}
      </div>
    </div>
  )
}

export default function StatsBar() {
  const tasks = useAtomValue(activeDownloadsState)
  const [history, setHistory] = useAtom(speedHistoryState)
  const { client } = useRPC()
  // null = the probe failed (bad download_path, unreachable fs)
  const [freeSpace, setFreeSpace] = useState<number | null | undefined>()
  const lang = useConsoleLang()
  const s = strings[lang] as S
  const sparkHistory = useMemo(() => history, [history])

  const running = tasks.filter((t) => taskStatus(t) === 'downloading').length
  const queued = tasks.filter((t) => taskStatus(t) === 'pending').length
  const done = tasks.filter((t) => taskStatus(t) === 'completed').length
  const failed = tasks.filter((t) => taskStatus(t) === 'errored').length
  const speed = totalSpeed(tasks)

  // the task list is replaced on every poll, so the interval must not depend on
  // it: keep the latest value in a ref and sample on a stable timer
  const speedRef = useRef(speed)
  speedRef.current = speed
  const lastPersist = useRef(0)

  useEffect(() => {
    const timer = window.setInterval(() => {
      setHistory((h) => {
        // keep the in-memory history fresh on every sample, but only hit
        // localStorage every 10s: it is a synchronous, main-thread write
        const persist = Date.now() - lastPersist.current > 10000
        if (persist) lastPersist.current = Date.now()

        return pushSpeedSample(h, speedRef.current, persist)
      })
    }, 2000)
    return () => window.clearInterval(timer)
  }, [setHistory])

  useEffect(() => {
    let cancelled = false
    const load = () => {
      client.freeSpace()
        ?.then((res) => {
          if (cancelled) return
          if (typeof res.result === 'number' && res.result >= 0) {
            setFreeSpace(res.result)
          } else {
            setFreeSpace(null)
          }
        })
        .catch(() => {
          if (!cancelled) setFreeSpace(null)
        })
    }
    load()
    // 5 minutes is plenty for a disk-space readout; the failed probe must not
    // pollute the UI with a bogus number either
    const timer = window.setInterval(load, 300000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [client])

  const finished = done + failed
  const successRate = finished > 0 ? `${Math.round((done / finished) * 100)}%` : '—'

  return (
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-[1fr_320px]">
      <div className="panel grid grid-cols-2 divide-ink-700/60 sm:grid-cols-3 xl:grid-cols-5 xl:divide-x">
        <Stat icon={<ListVideo size={17} />} label={s.total} value={String(tasks.length)} sub={s.queued(queued)} />
        <Stat icon={<Activity size={17} />} label={s.running} value={String(running)} tone={running > 0 ? 'text-pulse-300' : undefined} sub={running > 0 ? s.transferring : s.idle} />
        <Stat icon={<CheckCircle2 size={17} />} label={s.done} value={String(done)} tone="text-mint-400" sub={s.successRate(successRate)} />
        <Stat icon={<OctagonAlert size={17} />} label={s.failed} value={String(failed)} tone={failed > 0 ? 'text-rose-400' : undefined} sub={failed > 0 ? s.canRetry : s.noFailed} />
        <Stat
          icon={<HardDrive size={17} />}
          label={s.disk}
          value={freeSpace === undefined ? '…' : freeSpace === null ? '—' : fmtBytes(freeSpace)}
          sub={freeSpace === null ? s.diskError : s.diskSub}
          title={typeof freeSpace === 'number' ? `${freeSpace} bytes (${fmtBytes(freeSpace)})` : undefined}
        />
      </div>

      <div className="panel relative overflow-hidden px-5 py-4">
        <div className="flex items-start justify-between">
          <div>
            <p className="text-[11px] tracking-[0.12em] text-ink-400 uppercase">{s.speed}</p>
            <p className="num mt-0.5 text-2xl leading-8 font-semibold text-pulse-300">{fmtSpeed(speed)}</p>
          </div>
          <Gauge size={18} className="text-ink-400" />
        </div>
        <Sparkline points={sparkHistory} className="mt-2 h-11 w-full" />
        <p className="mt-1 text-[11px] text-ink-500">{s.samples(history.length)}</p>
      </div>
    </div>
  )
}