import { describe, expect, it } from 'vitest'

import { downloaderOf, fmtBytes, instagramUrlKind, isGalleryDl, isInstagramProfileUrl, isRateLimited, percentNumber } from './data'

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

  it('classifies the url shapes yt-dlp really supports', () => {
    expect(instagramUrlKind('https://www.instagram.com/p/CxYz123abcd/')).toBe('post')
    expect(instagramUrlKind('https://www.instagram.com/hannazuki22/reel/CxYz123abcd/')).toBe('post')
    expect(instagramUrlKind('https://www.instagram.com/stories/hannazuki22/')).toBe('story')
    expect(instagramUrlKind('https://www.instagram.com/stories/hannazuki22/1234567890/')).toBe('story')
    expect(instagramUrlKind('https://www.instagram.com/explore/tags/cats/')).toBe('tag')
    expect(instagramUrlKind('https://www.instagram.com/hannazuki22/')).toBe('profile')
  })

  it('flags the shapes yt-dlp rejects as Unsupported URL', () => {
    expect(instagramUrlKind('https://www.instagram.com/hannazuki22/reels/')).toBe('unsupported')
    expect(instagramUrlKind('https://www.instagram.com/hannazuki22/tagged/')).toBe('unsupported')
    expect(instagramUrlKind('https://www.instagram.com/hannazuki22/p/')).toBe('unsupported')
    expect(instagramUrlKind('https://www.instagram.com/accounts/login/')).toBe('unsupported')
    expect(instagramUrlKind('https://www.instagram.com/reels/audio/123/')).toBe('unsupported')
    expect(instagramUrlKind('https://www.instagram.com/share/abc/')).toBe('unsupported')

    // yt-dlp matches any single path segment with InstagramUserIE, so /explore
    // is (wrongly) treated as a profile: keep that behaviour in the classifier
    expect(instagramUrlKind('https://www.instagram.com/explore/')).toBe('profile')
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

describe('isRateLimited', () => {
  it('detects a 429 from yt-dlp', () => {
    expect(isRateLimited('ERROR: [generic] reels: Unable to download webpage: HTTP Error 429: Too Many Requests')).toBe(true)
    expect(isRateLimited('HTTP Error 429')).toBe(true)
  })

  it('ignores other errors', () => {
    expect(isRateLimited('ERROR: Unsupported URL: https://www.instagram.com/x/reels/')).toBe(false)
    expect(isRateLimited('ERROR: [instagram:user] x: Unable to extract data')).toBe(false)
    expect(isRateLimited(undefined)).toBe(false)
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

describe('downloader helpers', () => {
  it('detects gallery-dl tasks', () => {
    expect(isGalleryDl({ downloader_name: 'gallery-dl' })).toBe(true)
    expect(isGalleryDl({ downloader_name: 'generic' })).toBe(false)
    expect(isGalleryDl({})).toBe(false)
  })

  it('retries a task with the downloader it was created with', () => {
    expect(downloaderOf({ downloader_name: 'gallery-dl' })).toBe('gallery-dl')
    expect(downloaderOf({ downloader_name: 'generic' })).toBe('auto')
    expect(downloaderOf({})).toBe('auto')
  })
})
