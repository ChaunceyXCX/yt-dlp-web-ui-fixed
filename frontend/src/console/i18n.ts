import { useAtom, useAtomValue } from 'jotai'
import { languageState } from '../atoms/settings'

export type Lang = 'zh' | 'en'

/** languages the legacy i18n system knows about */
type LegacyLanguage = 'chinese' | 'english' | string

const toLang = (language: LegacyLanguage): Lang => (language === 'chinese' ? 'zh' : 'en')

const toLegacy = (lang: Lang): 'chinese' | 'english' => (lang === 'zh' ? 'chinese' : 'english')

/**
 * Default language: follow the browser, so a Chinese browser gets a Chinese UI
 * (login page included) instead of the previous hardcoded English login.
 */
export const detectDefaultLanguage = (): 'chinese' | 'english' => {
  const stored = localStorage.getItem('language')
  if (stored === 'chinese' || stored === 'english') return stored

  const nav = typeof navigator !== 'undefined' ? navigator.language : 'en'
  return nav.toLowerCase().startsWith('zh') ? 'chinese' : 'english'
}

/**
 * Single source of truth for the console language.
 *
 * The console pages used to be hardcoded Chinese while the login page followed
 * the (English by default) language setting: that mismatch is what made the UI
 * look "half translated". Both now read this atom.
 */
export const useConsoleLang = (): Lang => toLang(useAtomValue(languageState))

export const useSetConsoleLang = () => {
  const [, setLanguage] = useAtom(languageState)

  return (lang: Lang) => setLanguage(toLegacy(lang))
}

/** Helper to type a bilingual dictionary: both languages must share the keys. */
export type Bilingual<T> = Record<Lang, T>

export const dict = <T extends object>(zh: T, en: T): Bilingual<T> => ({ zh, en })
