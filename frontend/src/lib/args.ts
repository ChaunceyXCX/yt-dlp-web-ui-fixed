/**
 * Helpers to turn the free form CLI arguments string typed in the UI into an
 * argv-safe list of tokens.
 *
 * The previous implementation used a regular expression that returned the whole
 * match, quotes included: a `-o "template"` argument therefore leaked a literal
 * `""` token that yt-dlp interpreted as an extra (invalid) URL, failing the
 * whole download with `ERROR: [generic] '""' is not a valid URL`.
 */

/** Quotes recognized by the tokenizer. */
const QUOTES = new Set(['"', "'"])

/**
 * Splits a command line string into tokens honouring single and double quotes.
 * Quotes are removed from the resulting tokens, escapes are kept verbatim
 * except inside double quotes, where `\"` is unescaped.
 *
 * `""` produces an empty token which callers can drop with `stripEmptyTokens`.
 */
export const tokenizeArgs = (args: string | undefined | null): string[] => {
  const input = args ?? ''

  const tokens: string[] = []

  let current = ''
  let quote: string | null = null
  let started = false

  for (let i = 0; i < input.length; i++) {
    const char = input[i]

    if (quote !== null) {
      if (char === '\\' && quote === '"' && i + 1 < input.length) {
        current += input[i + 1]
        started = true
        i++
        continue
      }

      if (char === quote) {
        quote = null
        continue
      }

      current += char
      started = true
      continue
    }

    if (QUOTES.has(char)) {
      quote = char
      // an opening quote always starts a token, so `""` yields an empty one
      started = true
      continue
    }

    if (/\s/.test(char)) {
      if (started) {
        tokens.push(current)
        current = ''
        started = false
      }
      continue
    }

    current += char
    started = true
  }

  if (started) {
    tokens.push(current)
  }

  return tokens
}

/** Drops the empty tokens produced by stray quotes. */
export const stripEmptyTokens = (tokens: string[]): string[] =>
  tokens.filter((token) => token.trim() !== '')

/** Output template flags understood by yt-dlp. */
const OUTPUT_FLAGS = new Set(['-o', '--output'])
const OUTPUT_PREFIXES = ['--output=']

export type ExtractedArgs = {
  params: string[]
  rename: string
}

/**
 * Pulls the output template (`-o` / `--output`) out of the token list.
 *
 * The backend rebuilds the output path itself (it has to prepend the configured
 * download directory and to validate the result), so the flag is removed from
 * the forwarded parameters and returned separately.
 *
 * The check is done on whole tokens: a naive `args.includes('-o')` also matches
 * inside `--output` or inside any value that happens to contain `-o`.  The
 * template is extracted only from the exact flag, so `-o "a b/c"` keeps its
 * spaces instead of being truncated at the first whitespace.
 */
export const extractOutputTemplate = (tokens: string[]): ExtractedArgs => {
  const params: string[] = []

  let rename = ''

  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i]

    if (OUTPUT_FLAGS.has(token)) {
      const value = tokens[i + 1]
      if (value !== undefined) {
        rename = value
        i++
      }
      continue
    }

    const prefix = OUTPUT_PREFIXES.find((p) => token.startsWith(p))
    if (prefix !== undefined) {
      rename ||= token.slice(prefix.length)
      continue
    }

    params.push(token)
  }

  return { params, rename }
}

/** Convenience helper: sanitized parameters plus the extracted output template. */
export const sanitizeDownloadArgs = (args: string | undefined | null): ExtractedArgs => {
  const { params, rename } = extractOutputTemplate(tokenizeArgs(args))

  return {
    params: stripEmptyTokens(params),
    rename: rename.trim(),
  }
}