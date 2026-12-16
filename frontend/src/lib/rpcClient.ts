import { Observable } from 'rxjs'
import type { DLMetadata, LiveStreamProgress, RPCRequest, RPCResponse, RPCResult } from '../types'
import { sanitizeDownloadArgs } from './args'

import { WebSocketSubject, webSocket } from 'rxjs/webSocket'

export type DownloaderChoice = 'auto' | 'yt-dlp' | 'gallery-dl'

type DownloadRequestArgs = {
  url: string,
  args: string,
  pathOverride?: string,
  renameTo?: string,
  playlist?: boolean
  downloader?: DownloaderChoice
}

export class RPCClient {
  private seq: number
  private httpEndpoint: string
  private readonly _socket$: WebSocketSubject<any>
  private readonly token?: string

  constructor(httpEndpoint: string, webSocketEndpoint: string, token?: string) {
    this.seq = 0
    this.httpEndpoint = httpEndpoint
    this._socket$ = webSocket<any>({
      url: token ? `${webSocketEndpoint}?token=${token}` : webSocketEndpoint
    })
    this.token = token
  }

  public get socket$(): Observable<RPCResponse<RPCResult[]>> {
    return this._socket$
  }

  private incrementSeq() {
    return String(this.seq++)
  }

  private send(req: RPCRequest) {
    this._socket$.next({
      ...req,
      id: this.incrementSeq(),
    })
  }

  private async sendHTTP<T>(req: RPCRequest) {
    const res = await fetch(this.httpEndpoint, {
      method: 'POST',
      headers: {
        'X-Authentication': this.token ?? ''
      },
      body: JSON.stringify({
        ...req,
        id: this.incrementSeq(),
      })
    })

    // a rejected request (bad token, server error) used to be silently ignored:
    // "nothing happens" when creating a task was the visible symptom
    if (!res.ok) {
      const text = await res.text().catch(() => '')
      throw new Error(`${req.method} failed (HTTP ${res.status})${text ? `: ${text.trim().slice(0, 200)}` : ''}`)
    }

    let data: RPCResponse<T>
    try {
      data = await res.json()
    } catch {
      throw new Error(`${req.method} returned an invalid response`)
    }

    if (data.error !== null && data.error !== undefined) {
      throw new Error(`${req.method} failed: ${String(data.error)}`)
    }

    return data
  }

  public download(req: DownloadRequestArgs) {
    if (!req.url) {
      return
    }

    // tokenization, quote handling and the -o extraction are unit tested in
    // src/lib/args.test.ts
    const { params, rename } = sanitizeDownloadArgs(req.args)

    if (req.playlist) {
      return this.sendHTTP({
        method: 'Service.ExecPlaylist',
        params: [{
          URL: req.url,
          Params: params,
          Path: req.pathOverride,
          Rename: req.renameTo || rename,
          Downloader: req.downloader ?? 'auto',
        }]
      })
    }
    // the promise must be returned: callers await it to surface rejections
    return this.sendHTTP({
      method: 'Service.Exec',
      params: [{
        URL: req.url.split('?list').at(0)!,
        Params: params,
        Path: req.pathOverride,
        Rename: req.renameTo || rename,
        Downloader: req.downloader ?? 'auto',
      }]
    })
  }

  public formats(url: string) {
    if (url) {
      return this.sendHTTP<DLMetadata>({
        method: 'Service.Formats',
        params: [{
          URL: url.split('?list').at(0)!,
        }]
      })
    }
  }

  public running() {
    this.send({
      method: 'Service.Running',
      params: [],
    })
  }

  /**
   * Requests an immediate task list refresh over the websocket.
   *
   * Used right after submitting, killing or clearing a task: the polling
   * interval can be seconds long when the queue is idle, so a change would not
   * show up until the next tick. The response flows through socket$ like any
   * other websocket call — sendHTTP responses do NOT reach the subscriber.
   */
  public refreshRunning() {
    this.running()
    return Promise.resolve()
  }

  public kill(id: string) {
    return this.sendHTTP({
      method: 'Service.Kill',
      params: [id],
    })
  }

  public clear(id: string) {
    return this.sendHTTP({
      method: 'Service.Clear',
      params: [id],
    })
  }

  public killAll() {
    return this.sendHTTP({
      method: 'Service.KillAll',
      params: [],
    })
  }

  public freeSpace() {
    return this.sendHTTP<number>({
      method: 'Service.FreeSpace',
      params: [],
    })
  }

  public directoryTree() {
    return this.sendHTTP<string[]>({
      method: 'Service.DirectoryTree',
      params: [],
    })
  }

  public execLivestream(url: string) {
    return this.sendHTTP({
      method: 'Service.ExecLivestream',
      params: [{
        URL: url
      }]
    })
  }

  public progressLivestream() {
    return this.sendHTTP<LiveStreamProgress>({
      method: 'Service.ProgressLivestream',
      params: []
    })
  }

  public killLivestream(url: string) {
    return this.sendHTTP({
      method: 'Service.KillLivestream',
      params: [url]
    })
  }

  public killAllLivestream() {
    return this.sendHTTP({
      method: 'Service.KillAllLivestream',
      params: []
    })
  }

  public updateExecutable() {
    return this.sendHTTP({
      method: 'Service.UpdateExecutable',
      params: []
    })
  }

  public clearCompleted() {
    return this.sendHTTP({
      method: 'Service.ClearCompleted',
      params: []
    })
  }
}