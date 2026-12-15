import { KeyRound, LogIn, ShieldAlert, ShieldCheck, UserCheck } from 'lucide-react'
import { useAtomValue } from 'jotai'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { serverURL } from '../atoms/settings'
import { useToast } from '../hooks/toast'
import { useConsoleLang, useSetConsoleLang } from './i18n'
import { Badge, Button, Panel, Spinner, TextInput } from './ui'

type AuthConfig = {
  require_auth: boolean
  openid: boolean
  has_password: boolean
  has_plaintext_password: boolean
}

const copy = {
  zh: {
    title: '登录',
    subtitle: '此实例已启用访问认证',
    username: '用户名',
    password: '密码',
    submit: '登录',
    submitting: '正在验证…',
    or: '或使用身份提供商',
    openid: '使用 OpenID 登录',
    disabled: '此实例未启用认证，可直接使用',
    goHome: '进入控制台',
    noCredentials: '服务器已启用认证，但未配置用户名/密码（authentication.username 与 password_hash 或 password）。请在 config.yml 中补全后重启容器。',
    invalid: '用户名或密码错误',
    failed: '登录失败',
    plaintextHint: '服务器正在使用明文密码，建议改用 password_hash（--hash-password 可生成）',
    openidHidden: '未配置身份提供商（OpenID），已隐藏该登录方式',
  },
  en: {
    title: 'Sign in',
    subtitle: 'This instance requires authentication',
    username: 'Username',
    password: 'Password',
    submit: 'Sign in',
    submitting: 'Verifying…',
    or: 'or use your identity provider',
    openid: 'Continue with OpenID',
    disabled: 'Authentication is disabled on this instance',
    goHome: 'Open the console',
    noCredentials: 'Authentication is enabled but no username/password is configured on the server (authentication.username plus password_hash or password).',
    invalid: 'Invalid username or password',
    failed: 'Sign in failed',
    plaintextHint: 'The server uses a plaintext password, prefer password_hash (generate it with --hash-password)',
    openidHidden: 'No identity provider (OpenID) is configured, the option is hidden',
  },
} as const

export default function LoginPage() {
  const baseURL = useAtomValue(serverURL)
  const lang = useConsoleLang()
  const setLang = useSetConsoleLang()
  const navigate = useNavigate()
  const { pushMessage } = useToast()

  const t = copy[lang]

  const [config, setConfig] = useState<AuthConfig>()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  useEffect(() => {
    fetch(`${baseURL}/auth/config`)
      .then((r) => (r.ok ? r.json() : undefined))
      .then((data: AuthConfig | undefined) => {
        setConfig(data)
        // nothing to log into: send the user straight to the console
        if (data && !data.require_auth) navigate('/', { replace: true })
      })
      .catch(() => setConfig(undefined))
  }, [baseURL, navigate])

  const submit = async () => {
    setBusy(true)
    setError(undefined)

    try {
      const res = await fetch(`${baseURL}/auth/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      })

      if (!res.ok) {
        const text = await res.text().catch(() => '')
        setError(res.status === 400 ? t.invalid : `${t.failed}: ${text.trim().slice(0, 160)}`)
        return
      }

      const token = (await res.json()) as string
      localStorage.setItem('token', token)
      navigate('/', { replace: true })
      window.location.reload()
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e)
      setError(`${t.failed}: ${message}`)
      pushMessage(message, 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex min-h-full items-center justify-center px-4 py-12">
      <Panel className="animate-rise w-full max-w-sm p-6">
        <div className="mb-4 flex justify-end gap-1">
          {(['zh', 'en'] as const).map((code) => (
            <button
              key={code}
              type="button"
              onClick={() => setLang(code)}
              className={`cursor-pointer rounded-md px-2 py-1 text-[11px] transition-colors ${
                lang === code ? 'bg-ink-700 text-ink-100' : 'text-ink-400 hover:text-ink-200'
              }`}
            >
              {code === 'zh' ? '中文' : 'English'}
            </button>
          ))}
        </div>

        <div className="mb-5 flex items-center gap-3">
          <div className="rounded-xl border border-pulse-500/30 bg-pulse-500/10 p-2.5 text-pulse-300">
            <KeyRound size={20} />
          </div>
          <div>
            <h1 className="text-base font-semibold text-ink-100">{t.title}</h1>
            <p className="text-[12px] text-ink-400">{t.subtitle}</p>
          </div>
        </div>

        {config && !config.has_password && (
          <div className="mb-4 flex gap-2 rounded-lg border border-amber-400/30 bg-amber-400/10 p-3 text-[12px] leading-5 text-amber-400">
            <ShieldAlert size={15} className="mt-0.5 shrink-0" />
            <span>{t.noCredentials}</span>
          </div>
        )}

        {config?.has_plaintext_password && (
          <p className="mb-3 text-[11px] leading-4 text-ink-400">{t.plaintextHint}</p>
        )}

        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault()
            void submit()
          }}
        >
          <label className="block space-y-1.5">
            <span className="text-[11px] text-ink-400">{t.username}</span>
            <TextInput
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoComplete="username"
              autoFocus
            />
          </label>
          <label className="block space-y-1.5">
            <span className="text-[11px] text-ink-400">{t.password}</span>
            <TextInput
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
            />
          </label>

          {error && <p className="text-[12px] text-rose-400">{error}</p>}

          <Button type="submit" variant="primary" className="w-full py-2" disabled={busy}>
            {busy ? <Spinner /> : <LogIn size={14} />}
            {busy ? t.submitting : t.submit}
          </Button>
        </form>

        {config?.openid && (
          <>
            <div className="my-4 flex items-center gap-3 text-[11px] text-ink-500">
              <span className="h-px flex-1 bg-ink-700" />
              {t.or}
              <span className="h-px flex-1 bg-ink-700" />
            </div>
            <Button
              variant="outline"
              className="w-full py-2"
              onClick={() => window.open(`${baseURL}/auth/openid/login`)}
            >
              <UserCheck size={14} /> {t.openid}
            </Button>
          </>
        )}

        {!config?.require_auth && (
          <div className="mt-4 flex items-center justify-between gap-2 rounded-lg border border-mint-400/25 bg-mint-400/5 px-3 py-2">
            <span className="flex items-center gap-1.5 text-[12px] text-mint-400">
              <ShieldCheck size={14} /> {t.disabled}
            </span>
            <Button variant="ghost" className="py-1 text-[12px]" onClick={() => navigate('/')}>
              {t.goHome}
            </Button>
          </div>
        )}

        {config && !config.openid && (
          <p className="mt-4 text-[11px] leading-4 text-ink-500">
            <Badge tone="idle">OpenID</Badge>
            <span className="ml-1.5">{t.openidHidden}</span>
          </p>
        )}
      </Panel>
    </div>
  )
}