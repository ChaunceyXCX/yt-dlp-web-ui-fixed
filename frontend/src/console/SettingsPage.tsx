import { Cookie, Globe, LayoutTemplate, Link2, Palette, Plus, Save, Settings2, Trash2 } from 'lucide-react'
import { useAtom, useAtomValue } from 'jotai'
import { useEffect, useState } from 'react'
import { rpcPollingTimeState } from '../atoms/rpc'
import {
  appTitleState,
  autoFileExtensionState,
  enableCustomArgsState,
  fileRenamingState,
  formatSelectionState,
  languageState,
  pathOverridingState,
  serverAddressState,
  serverPortState,
  serverURL,
  servedFromReverseProxyState,
  servedFromReverseProxySubDirState,
} from '../atoms/settings'
import { useToast } from '../hooks/toast'
import { ffetch } from '../lib/httpClient'
import type { CustomTemplate } from '../types'
import { useConsoleLang } from './i18n'
import { Badge, Button, Panel, SectionTitle, Select, TextInput, Toggle } from './ui'

const strings = {
  zh: {
    cookiesTitle: '站点 Cookies',
    cookiesHint: '两种格式都支持：直接粘贴 Chrome 开发者工具里复制的 Cookie 字符串（k=v; k2=v2），会自动转成 Netscape 格式；也接受 Netscape cookies.txt 文件内容。保存在服务器 /config/cookies.txt（权限 0600），下载时自动注入。',
    cookiesParsed: (n: number, domain: string) => `已解析 ${n} 个 cookie（${domain}）并保存为 Netscape 格式`,
    cookiesMerged: (added: number, updated: number, total: number, domain: string) => `增量合并完成：新增 ${added}、更新 ${updated}，共 ${total} 个 cookie（${domain}）`,
    cookiesHintIncremental: '支持增量：只粘贴轮换的那几个 cookie 也会与已保存的合并（同名更新，其余保留）。',
    cookiesSaved: 'Cookies 已保存（新下载任务自动生效）',
    cookiesSaveFailed: (e: string) => `保存失败：${e}`,
    saveCookies: '保存 Cookies',
    clear: '清空',
    templatesTitle: '参数模板',
    templatesHint: '保存常用的 yt-dlp 参数组合，在首页「新建下载 → 套用模板」一键使用。',
    noTemplates: '还没有模板，下面创建一个。',
    deleteTemplate: '删除模板',
    templateDeleted: '模板已删除',
    templateSaved: '模板已保存',
    templateSaveFailed: (e: string) => `模板保存失败：${e}`,
    templateNamePlaceholder: '模板名称，如：带封面归档',
    create: '新建',
    serverTitle: '服务器连接',
    serverHint: '修改地址或端口后需要刷新页面重连。',
    serverAddress: '服务器地址',
    port: '端口',
    polling: 'RPC 轮询间隔',
    pollingHint: '毫秒，越小进度越实时但请求更频繁',
    reverseProxy: '部署在反向代理之后',
    subPath: '子路径前缀',
    uiTitle: '界面与语言',
    appTitle: '应用标题',
    language: '界面语言',
    darkThemeBadge: '控制台页面固定为深色主题',
    defaultsTitle: '下载默认值',
    formatSelection: '允许手动选择格式',
    formatSelectionHint: '首页「解析格式」后可挑选视频/音频轨',
    fileRenaming: '自定义文件名模板',
    fileRenamingHint: '如 %(uploader)s/%(title)s.%(ext)s',
    autoExt: '自动补全扩展名',
    pathOverride: '允许覆盖下载目录',
    customArgs: '启用自定义 yt-dlp 参数',
    footer: '所有设置保存在浏览器本地；Cookies 与模板保存在服务器端。',
  },
  en: {
    cookiesTitle: 'Site cookies',
    cookiesHint: 'Both formats are accepted: paste the Cookie string copied from Chrome DevTools (k=v; k2=v2) and it is converted to Netscape format, or paste a Netscape cookies.txt file. Stored server side as /config/cookies.txt (0600) and injected into downloads automatically.',
    cookiesParsed: (n: number, domain: string) => `Parsed ${n} cookies (${domain}) and stored them in Netscape format`,
    cookiesMerged: (added: number, updated: number, total: number, domain: string) => `Incremental merge: ${added} added, ${updated} updated, ${total} total (${domain})`,
    cookiesHintIncremental: 'Incremental: pasting only the rotated cookies merges them into the stored file (same name updated, the rest kept).',
    cookiesSaved: 'Cookies saved (applied to new downloads)',
    cookiesSaveFailed: (e: string) => `Save failed: ${e}`,
    saveCookies: 'Save cookies',
    clear: 'Clear',
    templatesTitle: 'Argument templates',
    templatesHint: 'Save frequently used yt-dlp argument sets and apply them from "New download → Apply template".',
    noTemplates: 'No template yet, create one below.',
    deleteTemplate: 'Delete template',
    templateDeleted: 'Template deleted',
    templateSaved: 'Template saved',
    templateSaveFailed: (e: string) => `Template save failed: ${e}`,
    templateNamePlaceholder: 'Template name, e.g. archive with cover',
    create: 'Create',
    serverTitle: 'Server connection',
    serverHint: 'Reload the page after changing the address or the port.',
    serverAddress: 'Server address',
    port: 'Port',
    polling: 'RPC polling interval',
    pollingHint: 'milliseconds: lower is more real time but issues more requests',
    reverseProxy: 'Behind a reverse proxy',
    subPath: 'Sub path prefix',
    uiTitle: 'Interface and language',
    appTitle: 'Application title',
    language: 'Interface language',
    darkThemeBadge: 'The console is always dark themed',
    defaultsTitle: 'Download defaults',
    formatSelection: 'Allow manual format selection',
    formatSelectionHint: 'pick video/audio tracks after "Resolve formats" on the home page',
    fileRenaming: 'Custom filename template',
    fileRenamingHint: 'e.g. %(uploader)s/%(title)s.%(ext)s',
    autoExt: 'Append the extension automatically',
    pathOverride: 'Allow overriding the download directory',
    customArgs: 'Enable custom yt-dlp arguments',
    footer: 'Settings are stored in the browser; cookies and templates are stored on the server.',
  },
} as const

type S = typeof strings.zh

function Row({ title, hint, control }: { title: string; hint?: string; control: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4 px-5 py-3.5">
      <div className="min-w-0">
        <p className="text-[13px] text-ink-100">{title}</p>
        {hint && <p className="mt-0.5 text-[11px] leading-4 text-ink-400">{hint}</p>}
      </div>
      <div className="shrink-0">{control}</div>
    </div>
  )
}

function CookiesPanel({ s }: { s: S }) {
  const baseURL = useAtomValue(serverURL)
  const { pushMessage } = useToast()
  const [cookies, setCookies] = useState('')
  const [loaded, setLoaded] = useState(false)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    fetch(`${baseURL}/api/v1/cookies`)
      .then((r) => (r.ok ? r.json() : { cookies: '' }))
      .then((data) => {
        setCookies(data.cookies ?? '')
        setLoaded(true)
      })
      .catch(() => setLoaded(true))
  }, [baseURL])

  const save = async (value: string) => {
    setBusy(true)
    try {
      const res = await fetch(`${baseURL}/api/v1/cookies`, {
        method: 'POST',
        body: JSON.stringify({ cookies: value }),
      })
      if (!res.ok) throw new Error(await res.text())

      const parsed = await res.json().catch(() => ({ count: 0, added: 0, updated: 0, total: 0, domain: '' }))
      pushMessage(
        parsed.count > 0
          ? s.cookiesMerged(parsed.added ?? 0, parsed.updated ?? 0, parsed.total ?? parsed.count, parsed.domain || '—')
          : s.cookiesSaved,
        'success',
      )

      // reload so the textarea shows the normalized Netscape content
      if (value.trim() !== '') {
        fetch(`${baseURL}/api/v1/cookies`)
          .then((r) => (r.ok ? r.json() : { cookies: '' }))
          .then((data) => setCookies(data.cookies ?? ''))
          .catch(() => undefined)
      }
    } catch (e) {
      pushMessage(s.cookiesSaveFailed(e instanceof Error ? e.message : String(e)), 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Panel>
      <SectionTitle
        title={s.cookiesTitle}
        hint={`${s.cookiesHint} ${s.cookiesHintIncremental}`}
        right={<Cookie size={15} className="text-ink-400" />}
      />
      <div className="space-y-3 px-5 pb-5">
        <textarea
          value={cookies}
          onChange={(e) => setCookies(e.target.value)}
          rows={6}
          spellCheck={false}
          disabled={!loaded}
          placeholder="ig_did=…; ds_user_id=…; sessionid=…   （Chrome DevTools 的 Cookie 字符串，或 Netscape cookies.txt 内容）"
          className="focus-ring num w-full resize-y rounded-lg border border-ink-600 bg-ink-900/70 px-3 py-2 text-[12px] leading-5 text-ink-100 placeholder:text-ink-500"
        />
        <div className="flex gap-2">
          <Button variant="primary" disabled={busy} onClick={() => void save(cookies)}>
            <Save size={13} /> {s.saveCookies}
          </Button>
          <Button
            variant="danger"
            disabled={busy}
            onClick={() => {
              setCookies('')
              void save('')
            }}
          >
            <Trash2 size={13} /> {s.clear}
          </Button>
        </div>
      </div>
    </Panel>
  )
}

function TemplatesPanel({ s }: { s: S }) {
  const baseURL = useAtomValue(serverURL)
  const { pushMessage } = useToast()
  const [templates, setTemplates] = useState<CustomTemplate[]>([])
  const [name, setName] = useState('')
  const [content, setContent] = useState('')

  const load = () => {
    ffetch<CustomTemplate[]>(`${baseURL}/api/v1/template/all`)()
      .then((either) => {
        if (either._tag === 'Right') setTemplates(either.right)
      })
  }

  useEffect(load, [baseURL])

  const submit = async (method: 'POST' | 'PUT', body: unknown) => {
    const either = await ffetch(`${baseURL}/api/v1/template`, {
      method,
      body: JSON.stringify(body),
    })()
    if (either._tag === 'Left') {
      pushMessage(s.templateSaveFailed(String(either.left)), 'error')
      return
    }
    pushMessage(s.templateSaved, 'success')
    setName('')
    setContent('')
    load()
  }

  return (
    <Panel>
      <SectionTitle
        title={s.templatesTitle}
        hint={s.templatesHint}
        right={<LayoutTemplate size={15} className="text-ink-400" />}
      />
      <div className="space-y-3 px-5 pb-5">
        {templates.length === 0 && <p className="text-[12px] text-ink-500">{s.noTemplates}</p>}
        <ul className="space-y-2">
          {templates.map((t) => (
            <li key={t.id} className="flex items-center gap-3 rounded-lg border border-ink-700 bg-ink-900/50 px-3 py-2">
              <div className="min-w-0 flex-1">
                <p className="text-[13px] text-ink-100">{t.name}</p>
                <p className="num truncate text-[11px] text-ink-400" title={t.content}>{t.content}</p>
              </div>
              <Button
                variant="ghost"
                className="px-2 hover:text-rose-400"
                title={s.deleteTemplate}
                onClick={() => {
                  void ffetch(`${baseURL}/api/v1/template/${t.id}`, { method: 'DELETE' })().then(() => {
                    pushMessage(s.templateDeleted, 'success')
                    load()
                  })
                }}
              >
                <Trash2 size={14} />
              </Button>
            </li>
          ))}
        </ul>

        <div className="grid gap-2 border-t border-ink-700/60 pt-3 sm:grid-cols-[200px_1fr_auto]">
          <TextInput value={name} onChange={(e) => setName(e.target.value)} placeholder={s.templateNamePlaceholder} />
          <TextInput className="num" value={content} onChange={(e) => setContent(e.target.value)} placeholder="--write-thumbnail --write-info-json --no-mtime" spellCheck={false} />
          <Button
            variant="outline"
            disabled={!name.trim() || !content.trim()}
            onClick={() => void submit('POST', { name, content })}
          >
            <Plus size={13} /> {s.create}
          </Button>
        </div>
      </div>
    </Panel>
  )
}

export default function SettingsPage() {
  const [serverAddr, setServerAddr] = useAtom(serverAddressState)
  const [serverPort, setServerPort] = useAtom(serverPortState)
  const [pollingTime, setPollingTime] = useAtom(rpcPollingTimeState)
  const [reverseProxy, setReverseProxy] = useAtom(servedFromReverseProxyState)
  const [basePath, setBasePath] = useAtom(servedFromReverseProxySubDirState)
  const [appTitle, setAppTitle] = useAtom(appTitleState)
  const [language, setLanguage] = useAtom(languageState)
  const [formatSelection, setFormatSelection] = useAtom(formatSelectionState)
  const [fileRenaming, setFileRenaming] = useAtom(fileRenamingState)
  const [autoExt, setAutoExt] = useAtom(autoFileExtensionState)
  const [pathOverriding, setPathOverriding] = useAtom(pathOverridingState)
  const [enableArgs, setEnableArgs] = useAtom(enableCustomArgsState)
  const lang = useConsoleLang()
  const s = strings[lang] as S

  return (
    <div className="mx-auto grid max-w-6xl gap-4 px-5 py-6 lg:grid-cols-2">
      <div className="space-y-4">
        <Panel>
          <SectionTitle title={s.serverTitle} hint={s.serverHint} right={<Link2 size={15} className="text-ink-400" />} />
          <div className="grid grid-cols-[1fr_110px] gap-3 px-5 pb-3">
            <label className="space-y-1.5">
              <span className="text-[11px] text-ink-400">{s.serverAddress}</span>
              <TextInput className="num" value={serverAddr} onChange={(e) => setServerAddr(e.target.value)} />
            </label>
            <label className="space-y-1.5">
              <span className="text-[11px] text-ink-400">{s.port}</span>
              <TextInput className="num" type="number" value={serverPort} onChange={(e) => setServerPort(Number(e.target.value))} />
            </label>
          </div>
          <div className="divide-y divide-ink-700/40 border-t border-ink-700/40">
            <Row
              title={s.polling}
              hint={s.pollingHint}
              control={
                <div className="w-32">
                  <TextInput className="num" type="number" min={250} step={250} value={pollingTime} onChange={(e) => setPollingTime(Number(e.target.value))} />
                </div>
              }
            />
            <Row title={s.reverseProxy} control={<Toggle checked={reverseProxy} onChange={setReverseProxy} label={s.reverseProxy} />} />
            {reverseProxy && (
              <Row
                title={s.subPath}
                control={
                  <div className="w-44">
                    <TextInput className="num" value={basePath} onChange={(e) => setBasePath(e.target.value)} placeholder="yt-dlp" />
                  </div>
                }
              />
            )}
          </div>
        </Panel>

        <Panel>
          <SectionTitle title={s.uiTitle} right={<Palette size={15} className="text-ink-400" />} />
          <div className="space-y-3 px-5 pb-5">
            <label className="block space-y-1.5">
              <span className="text-[11px] text-ink-400">{s.appTitle}</span>
              <TextInput value={appTitle} onChange={(e) => setAppTitle(e.target.value)} />
            </label>
            <div className="flex items-center justify-between gap-3">
              <span className="text-[13px] text-ink-100">{s.language}</span>
              <Select value={language} onChange={(e) => setLanguage(e.target.value as typeof language)}>
                <option value="english">English</option>
                <option value="chinese">{lang === 'zh' ? '中文' : 'Chinese (中文)'}</option>
                <option value="italian">Italiano</option>
              </Select>
            </div>
            <Badge tone="accent">{s.darkThemeBadge}</Badge>
          </div>
        </Panel>
      </div>

      <div className="space-y-4">
        <Panel>
          <SectionTitle title={s.defaultsTitle} right={<Settings2 size={15} className="text-ink-400" />} />
          <div className="divide-y divide-ink-700/40">
            <Row title={s.formatSelection} hint={s.formatSelectionHint} control={<Toggle checked={formatSelection} onChange={setFormatSelection} label={s.formatSelection} />} />
            <Row title={s.fileRenaming} hint={s.fileRenamingHint} control={<Toggle checked={fileRenaming} onChange={setFileRenaming} label={s.fileRenaming} />} />
            <Row title={s.autoExt} control={<Toggle checked={autoExt} onChange={setAutoExt} label={s.autoExt} />} />
            <Row title={s.pathOverride} control={<Toggle checked={pathOverriding} onChange={setPathOverriding} label={s.pathOverride} />} />
            <Row title={s.customArgs} control={<Toggle checked={enableArgs} onChange={setEnableArgs} label={s.customArgs} />} />
          </div>
        </Panel>

        <TemplatesPanel s={s} />
      </div>

      <div className="lg:col-span-2">
        <CookiesPanel s={s} />
      </div>

      <p className="flex items-center gap-2 text-[11px] text-ink-500 lg:col-span-2">
        <Globe size={12} /> {s.footer}
      </p>
    </div>
  )
}