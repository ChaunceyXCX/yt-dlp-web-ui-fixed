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
  // PiB is included: some NAS/network volumes report a pool of 1 PiB or more,
  // which used to be rendered as "1024.0 TiB"
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB', 'EiB']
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

export const pushSpeedSample = (history: number[], speed: number, persist = true): number[] => {
  const next = [...history, speed].slice(-HISTORY_LIMIT)

  if (!persist) return next

  try {
    localStorage.setItem(HISTORY_KEY, JSON.stringify(next))
  } catch {
    // storage full / unavailable: keep the in-memory history only
  }

  return next
}
/**
 * Classifies an Instagram url against the extractors that yt-dlp actually
 * ships (checked against 2026.12.12):
 *
 *   InstagramIE       /[user]/(p|tv|reel|reels)/<id>      -> 'post'
 *   InstagramStoryIE  /stories/<user>[/<id>]             -> 'story'
 *   InstagramTagIE    /explore/tags/<tag>                -> 'tag'
 *   InstagramUserIE   /<user>            (_WORKING=False) -> 'profile'
 *   anything else on instagram.com                       -> 'unsupported'
 *
 * 'unsupported' covers /<user>/reels/, /<user>/tagged/, /<user>/p/, /explore,
 * /accounts/..., /share/... : yt-dlp answers "Unsupported URL" (or falls back
 * to the generic extractor and gets rate limited), so the UI must say so.
 */
export type InstagramUrlKind = 'post' | 'story' | 'tag' | 'profile' | 'unsupported' | null

export const instagramUrlKind = (url: string | undefined): InstagramUrlKind => {
  if (!url) return null

  let parsed: URL
  try {
    parsed = new URL(url)
  } catch {
    return null
  }

  if (!/(^|\.)instagram\.com$/i.test(parsed.hostname)) return null

  const path = parsed.pathname.replace(/\/+$/, '')

  if (/^\/(?:[^/]+\/)?(?:p|tv|reel|reels)\/(?!audio\/)[^/]+$/i.test(path)) return 'post'
  if (/^\/stories\/[^/]+(?:\/\d+)?$/i.test(path)) return 'story'
  if (/^\/explore\/tags\/[^/]+$/i.test(path)) return 'tag'
  if (/^\/[^/]{2,}$/.test(path)) return 'profile'

  return 'unsupported'
}

/** kept for the existing profile check */
export const isInstagramProfileUrl = (url: string | undefined): boolean =>
  instagramUrlKind(url) === 'profile'

/** Instagram (or any host) answered 429: the IP/session is rate limited */
export const isRateLimited = (error: string | undefined): boolean =>
  !!error && /HTTP Error 429|Too Many Requests/i.test(error)

/** gallery-dl tasks produce many files and have no percentage progress */
export const isGalleryDl = (task: { downloader_name?: string }): boolean =>
  task.downloader_name === 'gallery-dl'

/** downloader choice to send when retrying an existing task */
export const downloaderOf = (task: { downloader_name?: string }): 'auto' | 'gallery-dl' =>
  isGalleryDl(task) ? 'gallery-dl' : 'auto'

/** Window event name used to request an immediate task list refresh. */
export const REFRESH_TASKS_EVENT = 'ytdlp:refresh-tasks'

/**
 * Asks the socket subscriber to pull the task list right now.
 *
 * Call after any mutating action (submit, retry, kill, clear): the poll only
 * runs every few seconds when the queue is idle, so a fresh task would
 * otherwise appear with a noticeable delay.
 */
export const refreshTasks = (): void => {
  window.dispatchEvent(new Event(REFRESH_TASKS_EVENT))
}
