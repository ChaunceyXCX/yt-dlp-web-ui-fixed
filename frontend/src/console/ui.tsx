import { LoaderCircle, Inbox } from 'lucide-react'
import { memo } from 'react'
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from 'react'

export const cx = (...parts: Array<string | false | null | undefined>) =>
  parts.filter(Boolean).join(' ')

export function Panel({ children, className }: { children: ReactNode; className?: string }) {
  return <section className={cx('panel', className)}>{children}</section>
}

export function SectionTitle({ title, hint, right }: { title: string; hint?: string; right?: ReactNode }) {
  return (
    <div className="flex items-end justify-between gap-4 px-5 pt-4 pb-3">
      <div>
        <h2 className="text-[13px] font-semibold tracking-[0.14em] text-ink-300 uppercase">{title}</h2>
        {hint && <p className="mt-1 text-xs text-ink-400">{hint}</p>}
      </div>
      {right}
    </div>
  )
}

type BadgeTone = 'idle' | 'active' | 'ok' | 'err' | 'warn' | 'accent'

const badgeTones: Record<BadgeTone, string> = {
  idle: 'bg-ink-700/60 text-ink-300 border-ink-600',
  active: 'bg-pulse-500/10 text-pulse-300 border-pulse-500/30',
  ok: 'bg-mint-400/10 text-mint-400 border-mint-400/30',
  err: 'bg-rose-400/10 text-rose-400 border-rose-400/30',
  warn: 'bg-amber-400/10 text-amber-400 border-amber-400/30',
  accent: 'bg-pulse-500/15 text-pulse-300 border-pulse-500/40',
}

export function Badge({ tone = 'idle', children, className }: { tone?: BadgeTone; children: ReactNode; className?: string }) {
  return (
    <span className={cx('inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[11px] leading-4 font-medium whitespace-nowrap', badgeTones[tone], className)}>
      {children}
    </span>
  )
}

type ButtonVariant = 'primary' | 'ghost' | 'outline' | 'danger'

const buttonVariants: Record<ButtonVariant, string> = {
  primary: 'bg-pulse-500 text-ink-950 hover:bg-pulse-400 font-semibold shadow-[0_0_18px_-4px_rgba(34,211,238,0.55)]',
  ghost: 'text-ink-300 hover:text-ink-100 hover:bg-ink-700/50',
  outline: 'border border-ink-600 text-ink-200 hover:border-pulse-500/60 hover:text-pulse-300 bg-ink-800/40',
  danger: 'border border-rose-400/30 text-rose-400 hover:bg-rose-400/10',
}

export function Button({
  variant = 'outline',
  className,
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant }) {
  return (
    <button
      {...rest}
      className={cx(
        'focus-ring inline-flex cursor-pointer items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-[13px] transition-colors disabled:cursor-not-allowed disabled:opacity-40',
        buttonVariants[variant],
        className,
      )}
    >
      {children}
    </button>
  )
}

export function TextInput({ className, ...rest }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      {...rest}
      className={cx(
        'focus-ring w-full rounded-lg border border-ink-600 bg-ink-900/70 px-3 py-2 text-[13px] text-ink-100 placeholder:text-ink-500',
        className,
      )}
    />
  )
}

export function Select({ className, children, ...rest }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      {...rest}
      className={cx(
        'focus-ring cursor-pointer rounded-lg border border-ink-600 bg-ink-900/70 px-2.5 py-1.5 text-[13px] text-ink-200',
        className,
      )}
    >
      {children}
    </select>
  )
}

export function ProgressBar({ value, tone = 'active', indeterminate = false }: { value?: number; tone?: 'active' | 'ok' | 'err'; indeterminate?: boolean }) {
  const bar = tone === 'ok' ? 'bg-mint-400' : tone === 'err' ? 'bg-rose-400' : 'bg-gradient-to-r from-pulse-600 to-pulse-300'

  return (
    <div className="h-1.5 w-full overflow-hidden rounded-full bg-ink-700/70">
      {indeterminate ? (
        <div className={cx('indeterminate-bar h-full w-2/5 rounded-full', bar)} />
      ) : (
        <div
          className={cx('h-full rounded-full transition-[width] duration-500', bar)}
          style={{ width: `${Math.min(100, Math.max(0, value ?? 0))}%` }}
        />
      )}
    </div>
  )
}

export const Sparkline = memo(function Sparkline({ points, className }: { points: number[]; className?: string }) {
  const w = 220
  const h = 44
  const max = Math.max(1, ...points)
  const step = points.length > 1 ? w / (points.length - 1) : w

  const coords = points.map((p, i) => [i * step, h - 4 - (p / max) * (h - 10)] as const)
  const line = coords.map(([x, y], i) => `${i === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`).join(' ')
  const area = coords.length > 1 ? `${line} L${w},${h} L0,${h} Z` : ''

  return (
    <svg viewBox={`0 0 ${w} ${h}`} className={className} preserveAspectRatio="none" aria-hidden>
      <defs>
        <linearGradient id="spark-fill" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.35" />
          <stop offset="100%" stopColor="#22d3ee" stopOpacity="0" />
        </linearGradient>
      </defs>
      {area && <path d={area} fill="url(#spark-fill)" />}
      {coords.length > 1 && <path d={line} fill="none" stroke="#22d3ee" strokeWidth="1.6" strokeLinejoin="round" />}
    </svg>
  )
}, (prev, next) =>
  prev.className === next.className
  && prev.points.length === next.points.length
  && prev.points.every((p, i) => p === next.points[i]),
)

export function EmptyState({ title, hint, action }: { title: string; hint?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 px-6 py-16 text-center">
      <div className="rounded-2xl border border-dashed border-ink-600 bg-ink-800/40 p-4 text-ink-400">
        <Inbox size={26} strokeWidth={1.5} />
      </div>
      <p className="text-sm font-medium text-ink-200">{title}</p>
      {hint && <p className="max-w-md text-xs leading-5 text-ink-400">{hint}</p>}
      {action}
    </div>
  )
}

export function Spinner({ className }: { className?: string }) {
  return <LoaderCircle className={cx('animate-spin', className)} size={16} />
}

export function Toggle({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label?: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={cx(
        'focus-ring relative h-5 w-9 shrink-0 cursor-pointer rounded-full transition-colors',
        checked ? 'bg-pulse-500' : 'bg-ink-500',
      )}
    >
      <span
        className={cx(
          'absolute top-0.5 left-0.5 h-4 w-4 rounded-full bg-ink-100 transition-transform',
          checked && 'translate-x-4',
        )}
      />
    </button>
  )
}