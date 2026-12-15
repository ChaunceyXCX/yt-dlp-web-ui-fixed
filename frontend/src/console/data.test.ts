import { describe, expect, it } from 'vitest'

import { fmtBytes, isInstagramProfileUrl, percentNumber } from './data'

describe('isInstagramProfileUrl', () => {
  it('detects a bare profile url', () => {
    expect(isInstagramProfileUrl('https://www.instagram.com/hannazuki22/')).toBe(true)
    expect(isInstagramProfileUrl('https://instagram.com/nasa')).toBe(true)
    expect(isInstagramProfileUrl('https://www.instagram.com/hannazuki22/?hl=en')).toBe(true)
  })

  it('does not flag single posts or reels', () => {
    expect(isInstagramProfileUrl('https://www.instagram.com/p/CxYz123abcd/')).toBe(false)
    expect(isInstagramProfileUrl('https://www.instagram.com/reel/CxYz123abcd/')).toBe(false)
    expect(isInstagramProfileUrl('https://www.instagram.com/reels/CxYz123abcd/')).toBe(false)
    expect(isInstagramProfileUrl('https://www.instagram.com/tv/CxYz123abcd/')).toBe(false)
  })

  it('does not flag stories or other hosts', () => {
    expect(isInstagramProfileUrl('https://www.instagram.com/stories/hannazuki22/123/')).toBe(false)
    expect(isInstagramProfileUrl('https://www.youtube.com/watch?v=abc')).toBe(false)
    expect(isInstagramProfileUrl('https://notinstagram.com/hannazuki22/')).toBe(false)
  })

  it('tolerates empty and malformed urls', () => {
    expect(isInstagramProfileUrl(undefined)).toBe(false)
    expect(isInstagramProfileUrl('')).toBe(false)
    expect(isInstagramProfileUrl('not a url')).toBe(false)
  })
})

describe('fmtBytes', () => {
  it('scales to the right unit', () => {
    expect(fmtBytes(0)).toBe('0 B')
    expect(fmtBytes(1024)).toBe('1.0 KiB')
    expect(fmtBytes(1024 ** 3)).toBe('1.0 GiB')
    expect(fmtBytes(1024 ** 4)).toBe('1.0 TiB')
  })

  it('scales up to PiB/EiB instead of showing 1024 TiB', () => {
    expect(fmtBytes(1024 * 1024 ** 4)).toBe('1.0 PiB')
    expect(fmtBytes(1024 * 1024 ** 5)).toBe('1.0 EiB')
    expect(fmtBytes(Number.MAX_SAFE_INTEGER)).not.toContain('NaN')
  })
})

describe('percentNumber', () => {
  it('parses yt-dlp percentage strings', () => {
    expect(percentNumber(' 42.5% ')).toBeCloseTo(42.5)
    expect(percentNumber('')).toBe(0)
    expect(percentNumber(undefined)).toBe(0)
    expect(percentNumber('N/A')).toBe(0)
  })
})
