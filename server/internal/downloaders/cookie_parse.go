package downloaders

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Cookie formats accepted by the UI.
//
// yt-dlp / python's http.cookiejar only understand the Netscape "cookies.txt"
// format, but what people actually copy out of Chrome DevTools (Application →
// Cookies, or the Cookie request header) is a single `name=value; name=value`
// string. ParseCookieInput normalizes both into Netscape format.

// cookieAttributeNames are the fields of a Set-Cookie header that are not
// cookies themselves.
var cookieAttributeNames = map[string]bool{
	"path":        true,
	"domain":      true,
	"expires":     true,
	"max-age":     true,
	"secure":      true,
	"httponly":    true,
	"samesite":    true,
	"priority":    true,
	"partitioned": true,
	"comment":     true,
	"version":     true,
}

// cookieDomainHints maps well known cookie names to the domain they belong to.
// Ordered: the first entry with a matching name wins, so put the most specific
// ones first.
var cookieDomainHints = []struct {
	domain string
	names  []string
}{
	{".instagram.com", []string{"ig_did", "ds_user_id", "ig_nrcb", "mid", "csrftoken", "sessionid"}},
	{".facebook.com", []string{"c_user", "xs", "fr", "sb", "datr"}},
	{".youtube.com", []string{"LOGIN_INFO", "VISITOR_INFO1_LIVE", "VISITOR_PRIVACY_METADATA", "__Secure-3PSID", "SAPISID", "HSID", "SSID", "APISID", "SID"}},
	{".google.com", []string{"__Secure-1PSID", "__Secure-3PAPISID", "NID"}},
	{".x.com", []string{"auth_token", "ct0", "twid", "guest_id"}},
	{".twitter.com", []string{"kdt", "personalization_id"}},
	{".tiktok.com", []string{"tt_webid", "tt_webid_v2", "msToken", "ttwid", "s_v_web_id"}},
	{".bilibili.com", []string{"SESSDATA", "bili_jct", "DedeUserID", "DedeUserID__ckMd5"}},
	{".reddit.com", []string{"reddit_session", "token_v2"}},
	{".pinterest.com", []string{"_pinterest_sess", "csrftoken"}},
	{".twitch.tv", []string{"auth-token", "unique_id"}},
	{".telegram.org", []string{"stel_ssid", "stel_token", "stel_dt"}},
}

// cookieURLRe finds an absolute url in the pasted text, used to infer the
// cookie domain when the input mentions it.
var cookieURLRe = regexp.MustCompile(`(?i)https?://[^\s;]+`)

// cookieDomainRe matches a bare domain on its own line (e.g. ".instagram.com").
var cookieDomainRe = regexp.MustCompile(`^\.?[a-z0-9][a-z0-9.\-]*\.[a-z]{2,}$`)

// CookiesResult describes what was stored.
type CookiesResult struct {
	// Netscape is the normalized cookies.txt body.
	Netscape string
	// Domain is the domain the cookies were attributed to (empty when the
	// input was already in Netscape format with multiple domains).
	Domain string
	// Count is the number of cookie entries in the incoming payload.
	Count int
	// Added / Updated describe an incremental merge against the cookies
	// already stored on the server.
	Added   int
	Updated int
	// Total is the number of entries in the resulting file.
	Total int
}

// cookieEntry is a single parsed cookie, independent of the input format.
type cookieEntry struct {
	Domain            string // with a leading dot, without the #HttpOnly_ prefix
	IncludeSubdomains bool
	Path              string
	Secure            bool
	Expires           string
	Name              string
	Value             string
	HttpOnly          bool
}

// parseCookieEntries parses either format into entries.
//
// The second return value is the domain inferred for a `k=v; k=v` payload
// (empty for Netscape input, which carries per-entry domains).
func parseCookieEntries(raw string) ([]cookieEntry, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", nil
	}

	if looksLikeNetscape(raw) {
		var entries []cookieEntry

		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimRight(line, "\r")
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#HttpOnly_") {
				continue
			}

			httpOnly := false
			if strings.HasPrefix(line, "#HttpOnly_") {
				httpOnly = true
				line = strings.TrimPrefix(line, "#HttpOnly_")
			}

			fields := strings.Split(line, "\t")
			if len(fields) < 7 {
				continue
			}

			entries = append(entries, cookieEntry{
				Domain:            fields[0],
				IncludeSubdomains: strings.EqualFold(fields[1], "TRUE"),
				Path:              fields[2],
				Secure:            strings.EqualFold(fields[3], "TRUE"),
				Expires:           fields[4],
				Name:              fields[5],
				Value:             fields[6],
				HttpOnly:          httpOnly,
			})
		}

		return entries, "", nil
	}

	// `name=value` pairs separated by ';' or newlines
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == '\n' || r == '\r'
	})

	var (
		cookies  []cookiePair
		domain   string
		path     = "/"
		secure   bool
		httpOnly bool
	)

	for _, part := range parts {
		part = strings.TrimSpace(strings.TrimSpace(part))
		if part == "" {
			continue
		}

		part = strings.TrimSpace(strings.TrimPrefix(part, "Cookie:"))
		if part == "" {
			continue
		}

		name, value, found := strings.Cut(part, "=")
		if !found {
			// bare Set-Cookie flags ("Secure", "HttpOnly", "Partitioned")
			switch strings.ToLower(strings.TrimSpace(part)) {
			case "secure":
				secure = true
			case "httponly":
				httpOnly = true
			}
			continue
		}

		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		lower := strings.ToLower(name)

		switch {
		case lower == "domain":
			domain = "." + strings.TrimPrefix(value, ".")
		case lower == "path":
			if value != "" {
				path = value
			}
		case lower == "secure":
			secure = true
		case lower == "httponly":
			httpOnly = true
		case lower == "max-age":
			// keep it as a session cookie
		case cookieAttributeNames[lower]:
			// ignore
		default:
			if name == "" || value == "" {
				continue
			}
			cookies = append(cookies, cookiePair{name, value})
		}
	}

	if len(cookies) == 0 {
		return nil, "", fmt.Errorf("no cookie found in the pasted text (expected `name=value; name2=value2` or a Netscape cookies.txt file)")
	}

	if domain == "" {
		domain = inferCookieDomain(raw, cookies)
	}
	if domain == "" {
		return nil, "", fmt.Errorf("could not determine the cookie domain: add `domain=.example.com` to the text, or paste the full Netscape cookies.txt file")
	}

	entries := make([]cookieEntry, 0, len(cookies))
	for _, c := range cookies {
		entries = append(entries, cookieEntry{
			Domain:            domain,
			IncludeSubdomains: true,
			Path:              path,
			Secure:            secure,
			Expires:           "0",
			Name:              c.name,
			Value:             c.value,
			HttpOnly:          httpOnly,
		})
	}

	// keep the leading dot: it marks "include subdomains" and is what the
	// Netscape format stores in the domain column
	return entries, domain, nil
}

// formatCookieEntries renders entries as a Netscape cookies.txt body.
func formatCookieEntries(entries []cookieEntry) string {
	var sb strings.Builder

	sb.WriteString(netscapeHeader)

	for _, e := range entries {
		domainField := e.Domain
		if e.HttpOnly {
			domainField = "#HttpOnly_" + domainField
		}

		inc := "FALSE"
		if e.IncludeSubdomains {
			inc = "TRUE"
		}
		sec := "FALSE"
		if e.Secure {
			sec = "TRUE"
		}

		path := e.Path
		if path == "" {
			path = "/"
		}
		expires := e.Expires
		if expires == "" {
			expires = "0"
		}

		fmt.Fprintf(&sb, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			domainField, inc, path, sec, expires, e.Name, e.Value)
	}

	return sb.String()
}

// MergeCookies incrementally updates a cookies file: incoming entries add new
// cookies or refresh existing ones (keyed by domain + name), while entries that
// were already stored and are not mentioned in the new payload are kept.
//
// This lets the user paste just the cookies a site rotated (e.g. only
// `sessionid` after a re-login) instead of losing everything else.
func MergeCookies(existingRaw, incomingRaw string) (result CookiesResult, entries []cookieEntry, err error) {
	existing, _, err := parseCookieEntries(existingRaw)
	if err != nil {
		// a corrupted stored file must not block an update
		existing = nil
	}

	incoming, domain, err := parseCookieEntries(incomingRaw)
	if err != nil {
		return CookiesResult{}, nil, err
	}

	key := func(e cookieEntry) string {
		return strings.ToLower(e.Domain) + "\x00" + e.Name
	}

	index := make(map[string]int, len(existing))
	merged := make([]cookieEntry, 0, len(existing)+len(incoming))
	for _, e := range existing {
		index[key(e)] = len(merged)
		merged = append(merged, e)
	}

	added, updated := 0, 0

	for _, e := range incoming {
		if i, ok := index[key(e)]; ok {
			if merged[i].Value != e.Value {
				updated++
			}
			merged[i] = e
			continue
		}

		index[key(e)] = len(merged)
		merged = append(merged, e)
		added++
	}

	result = CookiesResult{
		Netscape: formatCookieEntries(merged),
		Domain:   domain,
		Count:    len(incoming),
		Added:    added,
		Updated:  updated,
		Total:    len(merged),
	}

	return result, merged, nil
}

// netscapeHeader is mandatory: python's http.cookiejar (used by yt-dlp) refuses
// a file that does not start with this magic line
// ("does not look like a Netscape format cookies file").
const netscapeHeader = "# Netscape HTTP Cookie File\n"

// looksLikeNetscape reports whether the input is already a Netscape cookies file.
func looksLikeNetscape(raw string) bool {
	if strings.Contains(raw, "# Netscape HTTP Cookie File") || strings.Contains(raw, "# HTTP Cookie File") {
		return true
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// domain, flag, path, secure, expiry, name, value
		if fields := strings.Split(line, "\t"); len(fields) >= 7 && strings.Contains(fields[0], ".") {
			return true
		}
	}

	return false
}

// ParseCookieInput normalizes a pasted cookie string into Netscape format.
//
// Accepted inputs:
//   - a Netscape cookies.txt file (returned as is)
//   - a `Cookie:` header / DevTools cookie string: "a=1; b=2"
//   - the same with Set-Cookie attributes ("...; domain=.instagram.com; path=/")
//
// The domain is taken from a `domain` attribute, from a url in the text, or
// inferred from well known cookie names; when none of those work the error
// explains what to add.
func ParseCookieInput(raw string) (CookiesResult, error) {
	raw = strings.TrimSpace(raw)

	if raw == "" {
		return CookiesResult{}, nil
	}

	entries, domain, err := parseCookieEntries(raw)
	if err != nil {
		return CookiesResult{}, err
	}

	if len(entries) == 0 {
		return CookiesResult{}, nil
	}

	return CookiesResult{
		Netscape: formatCookieEntries(entries),
		Domain:   domain,
		Count:    len(entries),
		Total:    len(entries),
	}, nil
}

// cookiePair is a single name=value entry parsed from a Cookie header.
type cookiePair struct {
	name  string
	value string
}

// inferCookieDomain guesses the domain from an url in the text or from well
// known cookie names.
func inferCookieDomain(raw string, cookies []cookiePair) string {
	if m := cookieURLRe.FindString(raw); m != "" {
		if u, err := url.Parse(m); err == nil && u.Hostname() != "" {
			return "." + strings.TrimPrefix(u.Hostname(), "www.")
		}
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if cookieDomainRe.MatchString(line) {
			return "." + strings.TrimPrefix(line, ".")
		}
	}

	for _, hint := range cookieDomainHints {
		for _, c := range cookies {
			for _, name := range hint.names {
				if strings.EqualFold(c.name, name) {
					return hint.domain
				}
			}
		}
	}

	return ""
}
