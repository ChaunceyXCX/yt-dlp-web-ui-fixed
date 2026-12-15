import { describe, expect, it } from 'vitest'

import { extractOutputTemplate, sanitizeDownloadArgs, tokenizeArgs } from './args'

describe('tokenizeArgs', () => {
  it('splits on whitespace', () => {
    expect(tokenizeArgs('--no-mtime --write-thumbnail')).toEqual([
      '--no-mtime',
      '--write-thumbnail',
    ])
  })

  it('strips quotes instead of keeping them', () => {
    expect(tokenizeArgs('--cookies "/config/my cookies.txt"')).toEqual([
      '--cookies',
      '/config/my cookies.txt',
    ])
  })

  it('keeps single quoted values together', () => {
    expect(tokenizeArgs("--referer 'https://example.com/a b'")).toEqual([
      '--referer',
      'https://example.com/a b',
    ])
  })

  it('yields an empty token for a pair of empty quotes', () => {
    expect(tokenizeArgs('--no-mtime "" -o x')).toEqual(['--no-mtime', '', '-o', 'x'])
  })

  it('handles escaped quotes inside double quotes', () => {
    expect(tokenizeArgs('--referer "a\\"b"')).toEqual(['--referer', 'a"b'])
  })

  it('handles empty input', () => {
    expect(tokenizeArgs('')).toEqual([])
    expect(tokenizeArgs(undefined)).toEqual([])
  })
})

describe('extractOutputTemplate', () => {
  it('removes the -o flag and returns the template', () => {
    const { params, rename } = extractOutputTemplate(
      tokenizeArgs('--no-mtime -o "%(uploader|PostUrl)s/%(id)s-%(title)s.%(ext)s"'),
    )

    expect(rename).toBe('%(uploader|PostUrl)s/%(id)s-%(title)s.%(ext)s')
    expect(params).toEqual(['--no-mtime'])
  })

  it('does not confuse -o with --output', () => {
    const { params, rename } = extractOutputTemplate(
      tokenizeArgs('--output "%(title)s.%(ext)s" --no-mtime'),
    )

    expect(rename).toBe('%(title)s.%(ext)s')
    expect(params).toEqual(['--no-mtime'])
  })

  it('supports the --output= form', () => {
    const { params, rename } = extractOutputTemplate(
      tokenizeArgs('--output=%(title)s.%(ext)s -f bv'),
    )

    expect(rename).toBe('%(title)s.%(ext)s')
    expect(params).toEqual(['-f', 'bv'])
  })

  it('keeps a template containing spaces intact', () => {
    const { rename } = extractOutputTemplate(tokenizeArgs('-o "my videos/%(title)s.%(ext)s"'))

    expect(rename).toBe('my videos/%(title)s.%(ext)s')
  })
})

describe('sanitizeDownloadArgs', () => {
  it('never leaks the quotes of the output template (regression)', () => {
    const args = '--no-mtime --write-info-json --write-thumbnail --convert-thumbnails png -o "%(uploader|PostUrl)s/%(id)s-%(fulltitle,title)s.%(ext)s"'

    const { params, rename } = sanitizeDownloadArgs(args)

    expect(params).toEqual([
      '--no-mtime',
      '--write-info-json',
      '--write-thumbnail',
      '--convert-thumbnails',
      'png',
    ])
    expect(params).not.toContain('""')
    expect(rename).toBe('%(uploader|PostUrl)s/%(id)s-%(fulltitle,title)s.%(ext)s')
  })

  it('drops stray empty tokens', () => {
    const { params } = sanitizeDownloadArgs('--no-mtime ""  \'\'')

    expect(params).toEqual(['--no-mtime'])
  })
})