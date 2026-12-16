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
	// Count is the number of cookie entries.
	Count int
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

	if looksLikeNetscape(raw) {
		count := 0
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if len(strings.Split(line, "\t")) >= 7 {
				count++
			}
		}

		if !strings.HasSuffix(raw, "\n") {
			raw += "\n"
		}

		// make sure the magic header is present, otherwise the cookiejar
		// rejects the whole file
		if !strings.HasPrefix(raw, "# Netscape HTTP Cookie File") {
			raw = netscapeHeader + raw
		}

		return CookiesResult{Netscape: raw, Count: count}, nil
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
		expiry   = "0"
	)

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		// tolerate a "Cookie:" prefix copied from DevTools
		part = strings.TrimPrefix(part, "Cookie:")
		part = strings.TrimSpace(part)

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
			domain = strings.TrimPrefix(value, ".")
			domain = "." + domain
		case lower == "path":
			if value != "" {
				path = value
			}
		case lower == "secure":
			secure = true
		case lower == "httponly":
			// not represented in the Netscape format; kept as a plain cookie
			httpOnly = true
		case lower == "max-age":
			// keep it as a session cookie: an explicit expiry copied from
			// DevTools is often already in the past
		case cookieAttributeNames[lower]:
			// ignore the remaining attributes
		default:
			if name == "" || value == "" {
				continue
			}
			cookies = append(cookies, cookiePair{name, value})
		}
	}

	if len(cookies) == 0 {
		return CookiesResult{}, fmt.Errorf("no cookie found in the pasted text (expected `name=value; name2=value2` or a Netscape cookies.txt file)")
	}

	if domain == "" {
		domain = inferCookieDomain(raw, cookies)
	}

	if domain == "" {
		return CookiesResult{}, fmt.Errorf("could not determine the cookie domain: add `domain=.example.com` to the text, or paste the full Netscape cookies.txt file")
	}

	var sb strings.Builder

	sb.WriteString(netscapeHeader)

	secureField := "FALSE"
	if secure {
		secureField = "TRUE"
	}

	// python's cookiejar understands the #HttpOnly_ prefix on the domain column
	domainField := domain
	if httpOnly {
		domainField = "#HttpOnly_" + domain
	}

	for _, c := range cookies {
		fmt.Fprintf(&sb, "%s\tTRUE\t%s\t%s\t%s\t%s\t%s\n", domainField, path, secureField, expiry, c.name, c.value)
	}

	return CookiesResult{
		Netscape: sb.String(),
		Domain:   domain,
		Count:    len(cookies),
	}, nil
}

// cookiePair is a single name=value entry.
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
