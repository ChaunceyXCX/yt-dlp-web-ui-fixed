import {
  Activity,
  Clapperboard,
  FolderOpen,
  LayoutDashboard,
  LogOut,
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
import { Suspense, useEffect, useMemo, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { serverURL, settingsState } from '../atoms/settings'
import { connectedState, ytdlpRpcVersionState } from '../atoms/status'
import { useToast } from '../hooks/toast'
import { useRPC } from '../hooks/useRPC'
import SocketSubscriber from '../components/SocketSubscriber'
import Toaster from '../providers/ToasterProvider'
import { useConsoleLang, useSetConsoleLang } from './i18n'
import { Button, Spinner, cx } from './ui'

const strings = {
  zh: {
    console: '控制台',
    filebrowser: '文件浏览',
    subscriptions: '订阅任务',
    monitor: '直播监控',
    twitch: 'Twitch',
    log: '运行日志',
    settings: '设置',
    login: '登录',
    tagline: '下载控制台',
    connected: 'RPC 通道正常',
    connecting: '等待连接服务器',
    update: '更新 yt-dlp',
    updateTitle: '更新 yt-dlp（pip 安装会自动走 pip 升级）',
    updated: 'yt-dlp 更新完成',
    updateFailed: 'yt-dlp 更新失败',
    logout: '退出',
    logoutTitle: '退出登录',
    openNav: '打开导航',
    closeNav: '关闭导航',
  },
  en: {
    console: 'Console',
    filebrowser: 'Files',
    subscriptions: 'Subscriptions',
    monitor: 'Live monitor',
    twitch: 'Twitch',
    log: 'Logs',
    settings: 'Settings',
    login: 'Sign in',
    tagline: 'download console',
    connected: 'RPC channel healthy',
    connecting: 'Waiting for the server',
    update: 'Update yt-dlp',
    updateTitle: 'Update yt-dlp (pip installs are upgraded through pip)',
    updated: 'yt-dlp updated',
    updateFailed: 'yt-dlp update failed',
    logout: 'Sign out',
    logoutTitle: 'Sign out',
    openNav: 'Open navigation',
    closeNav: 'Close navigation',
  },
} as const

type Strings = typeof strings.zh

// routes that have been rebuilt with the console design system; everything
// else is rendered inside a MUI dark theme until it gets migrated
const consoleRoutes = new Set(['/', '/settings', '/login'])

function VersionBadge() {
  const version = useAtomValue(ytdlpRpcVersionState)
  return (
    <span className="num hidden rounded-md border border-ink-700 bg-ink-800/60 px-2 py-1 text-[11px] text-ink-400 md:inline">
      yt-dlp {version.ytdlpVersion}
    </span>
  )
}

function LangToggle() {
  const lang = useConsoleLang()
  const setLang = useSetConsoleLang()

  return (
    <div className="hidden items-center rounded-lg border border-ink-700 bg-ink-900/60 p-0.5 sm:flex">
      {(['zh', 'en'] as const).map((code) => (
        <button
          key={code}
          type="button"
          onClick={() => setLang(code)}
          className={cx(
            'cursor-pointer rounded-md px-2 py-0.5 text-[11px] transition-colors',
            lang === code ? 'bg-ink-700 text-ink-100' : 'text-ink-400 hover:text-ink-200',
          )}
        >
          {code === 'zh' ? '中文' : 'EN'}
        </button>
      ))}
    </div>
  )
}

function LogoutButton({ label, title, onDone }: { label: string; title: string; onDone: () => void }) {
  const navigate = useNavigate()

  return (
    <Button
      variant="ghost"
      className="text-[12px]"
      title={title}
      onClick={() => {
        localStorage.removeItem('token')
        onDone()
        navigate('/login')
      }}
    >
      <LogOut size={13} />
      <span className="hidden sm:inline">{label}</span>
    </Button>
  )
}

function UpdateButton({ s }: { s: Strings }) {
  const { client } = useRPC()
  const { pushMessage } = useToast()
  const [busy, setBusy] = useState(false)

  return (
    <Button
      variant="ghost"
      className="text-[12px]"
      disabled={busy}
      title={s.updateTitle}
      onClick={() => {
        setBusy(true)
        client.updateExecutable()
          ?.then(() => pushMessage(s.updated, 'success'))
          .catch((e) => pushMessage(`${s.updateFailed}：${e?.message ?? e}`, 'error'))
          .finally(() => setBusy(false))
      }}
    >
      {busy ? <Spinner /> : <RefreshCw size={13} />}
      <span className="hidden sm:inline">{s.update}</span>
    </Button>
  )
}

export default function AppShell() {
  const settings = useAtomValue(settingsState)
  const connected = useAtomValue(connectedState)
  const location = useLocation()
  const navigate = useNavigate()
  const baseURL = useAtomValue(serverURL)
  const lang = useConsoleLang()
  const [navOpen, setNavOpen] = useState(false)
  const [authRequired, setAuthRequired] = useState(false)
  // the RPC websocket must not be opened before the user is authenticated:
  // it used to fail the handshake with 400 and redirect to the error page
  const [rpcReady, setRpcReady] = useState(false)
  // no authenticated request (and no console page) may render before the auth
  // state is known: Home used to fire /api/v1/template/all and get a 400 while
  // the redirect to the login page was still pending
  const [authResolved, setAuthResolved] = useState(false)

  const s = strings[lang] as Strings

  useEffect(() => {
    let cancelled = false

    fetch(`${baseURL}/auth/config`)
      .then((r) => (r.ok ? r.json() : undefined))
      .then((cfg?: { require_auth?: boolean }) => {
        if (cancelled) return

        const required = !!cfg?.require_auth
        const hasToken = !!localStorage.getItem('token')

        setAuthRequired(required)
        setRpcReady(!required || hasToken)
        setAuthResolved(true)

        if (required && !hasToken && location.pathname !== '/login') {
          navigate('/login', { replace: true })
        }
      })
      .catch(() => {
        if (cancelled) return
        setRpcReady(true)
        setAuthResolved(true)
      })

    return () => { cancelled = true }
  }, [baseURL, location.pathname, navigate])

  const legacyTheme = useMemo(() => createTheme({
    palette: {
      mode: 'dark',
      primary: { main: '#22d3ee' },
      background: { default: '#0b0e14', paper: '#0f141c' },
    },
  }), [])

  const navItems = [
    { to: '/', label: s.console, icon: LayoutDashboard, end: true },
    { to: '/filebrowser', label: s.filebrowser, icon: FolderOpen },
    { to: '/subscriptions', label: s.subscriptions, icon: Timer },
    { to: '/monitor', label: s.monitor, icon: Radio },
    { to: '/twitch', label: s.twitch, icon: Clapperboard },
    { to: '/log', label: s.log, icon: ScrollText },
    { to: '/settings', label: s.settings, icon: Settings2 },
  ]

  const currentTitle = navItems.find((n) => n.to === location.pathname)?.label
    ?? (location.pathname === '/login' ? s.login : s.console)

  const nav = (
    <nav className="flex h-full flex-col gap-1 px-3 py-4">
      <Link to="/" className="mb-5 flex items-center gap-2.5 px-2 no-underline" onClick={() => setNavOpen(false)}>
        <span className="rounded-lg bg-pulse-500/15 p-2 text-pulse-300">
          <Activity size={18} />
        </span>
        <span className="min-w-0">
          <span className="block truncate text-[13px] font-semibold text-ink-100">{settings.appTitle || 'yt-dlp Web UI'}</span>
          <span className="block text-[10px] tracking-[0.18em] text-ink-500 uppercase">{s.tagline}</span>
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
        {connected ? s.connected : s.connecting}
      </div>
    </nav>
  )

  const isConsoleRoute = consoleRoutes.has(location.pathname)
  const showContent = authResolved && (rpcReady || location.pathname === '/login')

  return (
    <div className="flex h-full">
      <title>{settings.appTitle}</title>
      {rpcReady && <SocketSubscriber />}

      <aside className="hidden w-56 shrink-0 border-r border-ink-700/70 bg-ink-900/80 lg:block">{nav}</aside>

      {navOpen && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div className="absolute inset-0 bg-ink-950/70" onClick={() => setNavOpen(false)} />
          <aside className="absolute inset-y-0 left-0 w-64 border-r border-ink-700 bg-ink-900">
            <button
              className="absolute top-4 right-3 cursor-pointer text-ink-400 hover:text-ink-100"
              onClick={() => setNavOpen(false)}
              aria-label={s.closeNav}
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
            aria-label={s.openNav}
          >
            <Menu size={18} />
          </button>

          <div className="flex items-center gap-2">
            <span className={cx('h-2 w-2 rounded-full', connected ? 'bg-mint-400 shadow-[0_0_8px_rgba(52,211,153,0.8)]' : 'bg-rose-400')} />
            <span className="text-[13px] font-medium text-ink-200">{currentTitle}</span>
          </div>

          <div className="ml-auto flex items-center gap-2">
            <LangToggle />
            {rpcReady && <Suspense fallback={null}><VersionBadge /></Suspense>}
            <UpdateButton s={s} />
            {authRequired && (
              <LogoutButton label={s.logout} title={s.logoutTitle} onDone={() => setRpcReady(false)} />
            )}
          </div>
        </header>

        <main className="min-h-0 flex-1 overflow-y-auto">
          {!showContent ? (
            <div className="flex h-full items-center justify-center text-[12px] text-ink-500">
              <Spinner className="mr-2" /> …
            </div>
          ) : isConsoleRoute ? (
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