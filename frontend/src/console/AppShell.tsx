import {
  Activity,
  Clapperboard,
  FolderOpen,
  LayoutDashboard,
  Menu,
  Radio,
  RefreshCw,
  ScrollText,
  Settings2,
  Timer,
  X,
} from 'lucide-react'
import { ThemeProvider, createTheme } from '@mui/material'
import CssBaseline from '@mui/material/CssBaseline'
import { useAtomValue } from 'jotai'
import { Suspense, useMemo, useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router-dom'
import { settingsState } from '../atoms/settings'
import { connectedState, ytdlpRpcVersionState } from '../atoms/status'
import { useToast } from '../hooks/toast'
import { useRPC } from '../hooks/useRPC'
import SocketSubscriber from '../components/SocketSubscriber'
import Toaster from '../providers/ToasterProvider'
import { Button, Spinner, cx } from './ui'

const navItems = [
  { to: '/', label: '控制台', icon: LayoutDashboard, end: true },
  { to: '/filebrowser', label: '文件浏览', icon: FolderOpen },
  { to: '/subscriptions', label: '订阅任务', icon: Timer },
  { to: '/monitor', label: '直播监控', icon: Radio },
  { to: '/twitch', label: 'Twitch', icon: Clapperboard },
  { to: '/log', label: '运行日志', icon: ScrollText },
  { to: '/settings', label: '设置', icon: Settings2 },
]

// routes that have been rebuilt with the console design system; everything
// else is rendered inside a MUI dark theme until it gets migrated
const consoleRoutes = new Set(['/', '/settings'])

function VersionBadge() {
  const version = useAtomValue(ytdlpRpcVersionState)
  return (
    <span className="num hidden rounded-md border border-ink-700 bg-ink-800/60 px-2 py-1 text-[11px] text-ink-400 md:inline">
      yt-dlp {version.ytdlpVersion}
    </span>
  )
}

function UpdateButton() {
  const { client } = useRPC()
  const { pushMessage } = useToast()
  const [busy, setBusy] = useState(false)

  return (
    <Button
      variant="ghost"
      className="text-[12px]"
      disabled={busy}
      title="更新 yt-dlp（pip 安装会自动走 pip 升级）"
      onClick={() => {
        setBusy(true)
        client.updateExecutable()
          ?.then(() => pushMessage('yt-dlp 更新完成', 'success'))
          .catch((e) => pushMessage(`yt-dlp 更新失败：${e?.message ?? e}`, 'error'))
          .finally(() => setBusy(false))
      }}
    >
      {busy ? <Spinner /> : <RefreshCw size={13} />}
      <span className="hidden sm:inline">更新 yt-dlp</span>
    </Button>
  )
}

export default function AppShell() {
  const settings = useAtomValue(settingsState)
  const connected = useAtomValue(connectedState)
  const location = useLocation()
  const [navOpen, setNavOpen] = useState(false)

  const isConsoleRoute = consoleRoutes.has(location.pathname)

  const legacyTheme = useMemo(() => createTheme({
    palette: {
      mode: 'dark',
      primary: { main: '#22d3ee' },
      background: { default: '#0b0e14', paper: '#0f141c' },
    },
  }), [])

  const nav = (
    <nav className="flex h-full flex-col gap-1 px-3 py-4">
      <Link to="/" className="mb-5 flex items-center gap-2.5 px-2 no-underline" onClick={() => setNavOpen(false)}>
        <span className="rounded-lg bg-pulse-500/15 p-2 text-pulse-300">
          <Activity size={18} />
        </span>
        <span className="min-w-0">
          <span className="block truncate text-[13px] font-semibold text-ink-100">{settings.appTitle || 'yt-dlp Web UI'}</span>
          <span className="block text-[10px] tracking-[0.18em] text-ink-500 uppercase">download console</span>
        </span>
      </Link>

      {navItems.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.end}
          onClick={() => setNavOpen(false)}
          className={({ isActive }) => cx(
            'flex items-center gap-2.5 rounded-lg px-3 py-2 text-[13px] no-underline transition-colors',
            isActive
              ? 'border border-pulse-500/25 bg-pulse-500/10 text-pulse-300'
              : 'border border-transparent text-ink-300 hover:bg-ink-800 hover:text-ink-100',
          )}
        >
          <item.icon size={15} />
          {item.label}
        </NavLink>
      ))}

      <div className="mt-auto rounded-lg border border-ink-700/70 bg-ink-800/40 px-3 py-2.5 text-[11px] leading-5 text-ink-400">
        <span className={cx('mr-1.5 inline-block h-1.5 w-1.5 rounded-full', connected ? 'bg-mint-400' : 'bg-rose-400')} />
        {connected ? 'RPC 通道正常' : '等待连接服务器'}
      </div>
    </nav>
  )

  return (
    <div className="flex h-full">
      <title>{settings.appTitle}</title>
      <SocketSubscriber />

      <aside className="hidden w-56 shrink-0 border-r border-ink-700/70 bg-ink-900/80 lg:block">{nav}</aside>

      {navOpen && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div className="absolute inset-0 bg-ink-950/70" onClick={() => setNavOpen(false)} />
          <aside className="absolute inset-y-0 left-0 w-64 border-r border-ink-700 bg-ink-900">
            <button
              className="absolute top-4 right-3 cursor-pointer text-ink-400 hover:text-ink-100"
              onClick={() => setNavOpen(false)}
              aria-label="关闭导航"
            >
              <X size={17} />
            </button>
            {nav}
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center gap-3 border-b border-ink-700/70 bg-ink-900/85 px-4 backdrop-blur">
          <button
            className="cursor-pointer rounded-md p-1.5 text-ink-300 hover:bg-ink-800 lg:hidden"
            onClick={() => setNavOpen(true)}
            aria-label="打开导航"
          >
            <Menu size={18} />
          </button>

          <div className="flex items-center gap-2">
            <span className={cx('h-2 w-2 rounded-full', connected ? 'bg-mint-400 shadow-[0_0_8px_rgba(52,211,153,0.8)]' : 'bg-rose-400')} />
            <span className="text-[13px] font-medium text-ink-200">
              {navItems.find((n) => n.to === location.pathname)?.label ?? '控制台'}
            </span>
          </div>

          <div className="ml-auto flex items-center gap-2">
            <Suspense fallback={null}><VersionBadge /></Suspense>
            <UpdateButton />
          </div>
        </header>

        <main className="min-h-0 flex-1 overflow-y-auto">
          {isConsoleRoute ? (
            <Outlet />
          ) : (
            <ThemeProvider theme={legacyTheme}>
              <CssBaseline />
              <div className="legacy-page">
                <Outlet />
              </div>
            </ThemeProvider>
          )}
        </main>
      </div>

      <Toaster />
    </div>
  )
}