import { AlertTriangle, CheckCircle2, Info, OctagonAlert, X } from 'lucide-react'
import { useAtom } from 'jotai'
import { useEffect } from 'react'
import { toastListState } from '../atoms/toast'
import { cx } from '../console/ui'

const toastStyles = {
  success: { icon: CheckCircle2, className: 'border-mint-400/30 text-mint-400' },
  error: { icon: OctagonAlert, className: 'border-rose-400/30 text-rose-400' },
  warning: { icon: AlertTriangle, className: 'border-amber-400/30 text-amber-400' },
  info: { icon: Info, className: 'border-pulse-500/30 text-pulse-300' },
} as const

const TOAST_TTL = 4200

const Toaster: React.FC = () => {
  const [toasts, setToasts] = useAtom(toastListState)

  useEffect(() => {
    if (toasts.length === 0) return

    const cleaner = window.setInterval(() => {
      setToasts((list) => list.filter((t) => Date.now() - t.createdAt < TOAST_TTL))
    }, 500)

    return () => window.clearInterval(cleaner)
  }, [toasts.length, setToasts])

  return (
    <div className="pointer-events-none fixed right-4 bottom-4 z-50 flex w-[min(360px,calc(100vw-32px))] flex-col gap-2">
      {toasts.map((toast, index) => {
        const style = toastStyles[toast.severity ?? 'info']
        const Icon = style.icon

        return (
          <div
            key={`${toast.createdAt}-${index}`}
            className={cx(
              'animate-toast pointer-events-auto flex items-start gap-2.5 rounded-xl border bg-ink-850/95 px-3.5 py-3 shadow-2xl shadow-ink-950/60 backdrop-blur',
              style.className,
            )}
            role="status"
          >
            <Icon size={16} className="mt-0.5 shrink-0" />
            <p className="min-w-0 flex-1 text-[12.5px] leading-5 break-words text-ink-100">{toast.message}</p>
            <button
              className="cursor-pointer text-ink-400 hover:text-ink-100"
              aria-label="关闭提示"
              onClick={() => setToasts((list) => list.filter((_, i) => i !== index))}
            >
              <X size={13} />
            </button>
          </div>
        )
      })}
    </div>
  )
}

export default Toaster
