import { getOrElse } from 'fp-ts/lib/Either'
import { pipe } from 'fp-ts/lib/function'
import { atom } from 'jotai'
import { atomWithStorage } from 'jotai/utils'
import { ffetch } from '../lib/httpClient'
import { CustomTemplate } from '../types'
import { serverSideCookiesState, serverURL } from './settings'

// The stored cookies file lives server side: the UI only needs its path so
// that yt-dlp can be pointed at it with an absolute path (the value is quoted
// because the path may contain spaces).
export const cookiesTemplateState = atom<Promise<string>>(async (get) => {
  const { cookies, path } = await get(serverSideCookiesState)
  if (!cookies || !path) {
    return ''
  }
  return `--cookies="${path}"`
})

/** which backend new tasks use: auto (default), yt-dlp or gallery-dl */
export const downloaderState = atomWithStorage<'auto' | 'yt-dlp' | 'gallery-dl'>(
  'downloader',
  (localStorage.getItem('downloader') as 'auto' | 'yt-dlp' | 'gallery-dl') || 'auto'
)

export const customArgsState = atomWithStorage(
  'customArgs',
  localStorage.getItem('customArgs') ?? ''
)

export const filenameTemplateState = atomWithStorage(
  'lastFilenameTemplate',
  localStorage.getItem('lastFilenameTemplate') ?? ''
)

export const savedTemplatesState = atom<Promise<CustomTemplate[]>>(async (get) => {
  const task = ffetch<CustomTemplate[]>(`${get(serverURL)}/api/v1/template/all`)
  const either = await task()

  return pipe(
    either,
    getOrElse(() => new Array<CustomTemplate>())
  )
}
)