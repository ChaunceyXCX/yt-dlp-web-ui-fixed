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
import { Badge, Button, Panel, SectionTitle, Select, TextInput, Toggle } from './ui'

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

function CookiesPanel() {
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
      pushMessage('Cookies 已保存（新下载任务自动生效）', 'success')
    } catch (e) {
      pushMessage(`保存失败：${e instanceof Error ? e.message : e}`, 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Panel>
      <SectionTitle
        title="站点 Cookies"
        hint="Netscape 格式，保存到服务器 /config/cookies.txt，权限 0600；用于需要登录的站点（如 Instagram 帖子）。"
        right={<Cookie size={15} className="text-ink-400" />}
      />
      <div className="space-y-3 px-5 pb-5">
        <textarea
          value={cookies}
          onChange={(e) => setCookies(e.target.value)}
          rows={6}
          spellCheck={false}
          disabled={!loaded}
          placeholder="# Netscape HTTP Cookie File&#10;.instagram.com&#9;TRUE&#9;/&#9;TRUE&#9;0&#9;sessionid&#9;…"
          className="focus-ring num w-full resize-y rounded-lg border border-ink-600 bg-ink-900/70 px-3 py-2 text-[12px] leading-5 text-ink-100 placeholder:text-ink-500"
        />
        <div className="flex gap-2">
          <Button variant="primary" disabled={busy} onClick={() => void save(cookies)}>
            <Save size={13} /> 保存 Cookies
          </Button>
          <Button
            variant="danger"
            disabled={busy}
            onClick={() => {
              setCookies('')
              void save('')
            }}
          >
            <Trash2 size={13} /> 清空
          </Button>
        </div>
      </div>
    </Panel>
  )
}

function TemplatesPanel() {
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
      pushMessage(`模板保存失败：${either.left}`, 'error')
      return
    }
    pushMessage('模板已保存', 'success')
    setName('')
    setContent('')
    load()
  }

  return (
    <Panel>
      <SectionTitle
        title="参数模板"
        hint="保存常用的 yt-dlp 参数组合，在首页「新建下载 → 套用模板」一键使用。"
        right={<LayoutTemplate size={15} className="text-ink-400" />}
      />
      <div className="space-y-3 px-5 pb-5">
        {templates.length === 0 && <p className="text-[12px] text-ink-500">还没有模板，下面创建一个。</p>}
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
                title="删除模板"
                onClick={() => {
                  void ffetch(`${baseURL}/api/v1/template/${t.id}`, { method: 'DELETE' })().then(() => {
                    pushMessage('模板已删除', 'success')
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
          <TextInput value={name} onChange={(e) => setName(e.target.value)} placeholder="模板名称，如：带封面归档" />
          <TextInput className="num" value={content} onChange={(e) => setContent(e.target.value)} placeholder="--write-thumbnail --write-info-json --no-mtime" spellCheck={false} />
          <Button
            variant="outline"
            disabled={!name.trim() || !content.trim()}
            onClick={() => void submit('POST', { name, content })}
          >
            <Plus size={13} /> 新建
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

  return (
    <div className="mx-auto grid max-w-6xl gap-4 px-5 py-6 lg:grid-cols-2">
      <div className="space-y-4">
        <Panel>
          <SectionTitle title="服务器连接" hint="修改地址或端口后需要刷新页面重连。" right={<Link2 size={15} className="text-ink-400" />} />
          <div className="grid grid-cols-[1fr_110px] gap-3 px-5 pb-3">
            <label className="space-y-1.5">
              <span className="text-[11px] text-ink-400">服务器地址</span>
              <TextInput className="num" value={serverAddr} onChange={(e) => setServerAddr(e.target.value)} />
            </label>
            <label className="space-y-1.5">
              <span className="text-[11px] text-ink-400">端口</span>
              <TextInput className="num" type="number" value={serverPort} onChange={(e) => setServerPort(Number(e.target.value))} />
            </label>
          </div>
          <div className="divide-y divide-ink-700/40 border-t border-ink-700/40">
            <Row
              title="RPC 轮询间隔"
              hint="毫秒，越小进度越实时但请求更频繁"
              control={
                <div className="w-32">
                  <TextInput className="num" type="number" min={250} step={250} value={pollingTime} onChange={(e) => setPollingTime(Number(e.target.value))} />
                </div>
              }
            />
            <Row title="部署在反向代理之后" control={<Toggle checked={reverseProxy} onChange={setReverseProxy} label="反向代理" />} />
            {reverseProxy && (
              <Row
                title="子路径前缀"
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
          <SectionTitle title="界面与语言" right={<Palette size={15} className="text-ink-400" />} />
          <div className="space-y-3 px-5 pb-5">
            <label className="block space-y-1.5">
              <span className="text-[11px] text-ink-400">应用标题</span>
              <TextInput value={appTitle} onChange={(e) => setAppTitle(e.target.value)} />
            </label>
            <div className="flex items-center justify-between gap-3">
              <span className="text-[13px] text-ink-100">界面语言（旧版页面）</span>
              <Select value={language} onChange={(e) => setLanguage(e.target.value as typeof language)}>
                <option value="english">English</option>
                <option value="chinese">中文</option>
                <option value="italian">Italiano</option>
              </Select>
            </div>
            <Badge tone="accent">控制台页面固定为深色主题</Badge>
          </div>
        </Panel>
      </div>

      <div className="space-y-4">
        <Panel>
          <SectionTitle title="下载默认值" right={<Settings2 size={15} className="text-ink-400" />} />
          <div className="divide-y divide-ink-700/40">
            <Row title="允许手动选择格式" hint="首页「解析格式」后可挑选视频/音频轨" control={<Toggle checked={formatSelection} onChange={setFormatSelection} label="格式选择" />} />
            <Row title="自定义文件名模板" hint="如 %(uploader)s/%(title)s.%(ext)s" control={<Toggle checked={fileRenaming} onChange={setFileRenaming} label="文件名模板" />} />
            <Row title="自动补全扩展名" control={<Toggle checked={autoExt} onChange={setAutoExt} label="自动扩展名" />} />
            <Row title="允许覆盖下载目录" control={<Toggle checked={pathOverriding} onChange={setPathOverriding} label="路径覆盖" />} />
            <Row title="启用自定义 yt-dlp 参数" control={<Toggle checked={enableArgs} onChange={setEnableArgs} label="自定义参数" />} />
          </div>
        </Panel>

        <TemplatesPanel />
      </div>

      <div className="lg:col-span-2">
        <CookiesPanel />
      </div>

      <p className="flex items-center gap-2 text-[11px] text-ink-500 lg:col-span-2">
        <Globe size={12} /> 所有设置保存在浏览器本地；Cookies 与模板保存在服务器端。
      </p>
    </div>
  )
}