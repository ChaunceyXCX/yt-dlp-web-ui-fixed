import { atom } from 'jotai'
import { ProcessStatus, type RPCResult } from '../types'

export type TaskStatus = 'pending' | 'downloading' | 'completed' | 'errored' | 'live'

export const taskStatus = (task: RPCResult): TaskStatus => {
  switch (task.progress.process_status) {
    case ProcessStatus.DOWNLOADING:
      return 'downloading'
    case ProcessStatus.COMPLETED:
      return 'completed'
    case ProcessStatus.ERRORED:
      return 'errored'
    case ProcessStatus.LIVESTREAM:
      return 'live'
    default:
      return 'pending'
  }
}

export const statusLabel: Record<TaskStatus, string> = {
  pending: '排队中',
  downloading: '下载中',
  completed: '已完成',
  errored: '失败',
  live: '直播',
}

export const statusLabelEn: Record<TaskStatus, string> = {
  pending: 'Queued',
  downloading: 'Downloading',
  completed: 'Completed',
  errored: 'Failed',
  live: 'Live',
}

export const statusText = (status: TaskStatus, lang: 'zh' | 'en'): string =>
  lang === 'zh' ? statusLabel[status] : statusLabelEn[status]

export const statusTone: Record<TaskStatus, 'idle' | 'active' | 'ok' | 'err' | 'warn'> = {
  pending: 'idle',
  downloading: 'active',
  completed: 'ok',
  errored: 'err',
  live: 'warn',
}

export const percentNumber = (percentage: string | undefined): number => {
  if (!percentage) return 0
  const n = Number.parseFloat(percentage.replace('%', '').trim())
  return Number.isFinite(n) ? n : 0
}

export const fmtBytes = (bytes: number | undefined | null, digits = 1): string => {
  if (!bytes || bytes <= 0 || !Number.isFinite(bytes)) return '0 B'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  const i = Math.min(units.length - 1, Math.floor(Math.log2(bytes) / 10))
  return `${(bytes / 2 ** (10 * i)).toFixed(i === 0 ? 0 : digits)} ${units[i]}`
}

export const fmtSpeed = (bytesPerSecond: number | undefined): string =>
  bytesPerSecond && bytesPerSecond > 0 ? `${fmtBytes(bytesPerSecond)}/s` : '—'

export const fmtEta = (seconds: number | undefined): string => {
  if (!seconds || seconds <= 0 || !Number.isFinite(seconds)) return '—'
  const m = Math.floor(seconds / 60)
  const s = Math.floor(seconds % 60)
  if (m >= 60) return `${Math.floor(m / 60)}h ${m % 60}m`
  return m > 0 ? `${m}m ${s}s` : `${s}s`
}

export const hostOf = (url: string | undefined): string => {
  if (!url) return '未知来源'
  try {
    return new URL(url).hostname.replace(/^www\./, '')
  } catch {
    return url.slice(0, 40)
  }
}

export const totalSpeed = (tasks: RPCResult[]): number =>
  tasks.reduce((acc, t) => (taskStatus(t) === 'downloading' ? acc + (t.progress.speed || 0) : acc), 0)

const HISTORY_KEY = 'console-speed-history'
const HISTORY_LIMIT = 90

const readHistory = (): number[] => {
  try {
    const raw = JSON.parse(localStorage.getItem(HISTORY_KEY) ?? '[]')
    return Array.isArray(raw) ? raw.filter((n) => typeof n === 'number').slice(-HISTORY_LIMIT) : []
  } catch {
    return []
  }
}

/** sliding window of aggregate download speed samples, persisted across reloads */
export const speedHistoryState = atom<number[]>(readHistory())

export const pushSpeedSample = (history: number[], speed: number): number[] => {
  const next = [...history, speed].slice(-HISTORY_LIMIT)
  try {
    localStorage.setItem(HISTORY_KEY, JSON.stringify(next))
  } catch {
    // storage full / unavailable: keep the in-memory history only
  }
  return next
}