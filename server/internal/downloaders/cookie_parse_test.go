package downloaders

import (
	"strings"
	"testing"
)

// the shape people copy out of Chrome DevTools, with obviously fake values
const devtoolsHeader = "ig_did=TEST-IG-DID-0000-0000-000000000000; datr=TESTDATRvalue0000000000; mid=TESTMIDvalue000000000000; ds_user_id=1234567890; ps_l=1; ps_n=1; sessionid=123456%3Aabcdef%3A28; wd=360x800; rur=TESTRUR%2C1798608196%3Adeadbeefdeadbeef"

func TestParseCookieInputFromDevToolsHeader(t *testing.T) {
	res, err := ParseCookieInput(devtoolsHeader)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Domain != ".instagram.com" {
		t.Fatalf("domain = %q, want .instagram.com", res.Domain)
	}

	if res.Count != 9 {
		t.Fatalf("count = %d, want 9", res.Count)
	}

	if !strings.Contains(res.Netscape, ".instagram.com\tTRUE\t/\tFALSE\t0\tsessionid\t123456%3Aabcdef") {
		t.Fatalf("netscape output missing the sessionid line:\n%s", res.Netscape)
	}

	// the mandatory magic header must come first: python's cookiejar refuses a
	// file without it ("does not look like a Netscape format cookies file")
	if !strings.HasPrefix(res.Netscape, "# Netscape HTTP Cookie File\n") {
		t.Fatalf("missing Netscape header:\n%s", res.Netscape)
	}

	// every non comment line must have the 7 netscape fields
	for _, line := range strings.Split(strings.TrimSpace(res.Netscape), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		if fields := strings.Split(line, "\t"); len(fields) != 7 {
			t.Fatalf("line %q has %d fields, want 7", line, len(fields))
		}
	}
}

func TestParseCookieInputKeepsNetscapeUntouched(t *testing.T) {
	input := "# Netscape HTTP Cookie File\n.instagram.com\tTRUE\t/\tTRUE\t0\tsessionid\tabc\n"

	res, err := ParseCookieInput(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Netscape != input {
		t.Fatalf("netscape input was modified:\n%s", res.Netscape)
	}

	if res.Count != 1 {
		t.Fatalf("count = %d, want 1", res.Count)
	}
}

// a Netscape body pasted without the magic header must get one prepended
func TestParseCookieInputAddsMissingHeader(t *testing.T) {
	input := ".instagram.com\tTRUE\t/\tTRUE\t0\tsessionid\tabc\n"

	res, err := ParseCookieInput(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(res.Netscape, "# Netscape HTTP Cookie File\n") {
		t.Fatalf("header not prepended:\n%s", res.Netscape)
	}

	if res.Count != 1 {
		t.Fatalf("count = %d, want 1", res.Count)
	}
}

func TestParseCookieInputStripsSetCookieAttributes(t *testing.T) {
	input := "sessionid=abc; Path=/; Domain=.instagram.com; Secure; HttpOnly; SameSite=Lax"

	res, err := ParseCookieInput(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Count != 1 {
		t.Fatalf("count = %d, want 1 (%q)", res.Count, res.Netscape)
	}

	if strings.Contains(strings.ToLower(res.Netscape), "samesite") {
		t.Fatalf("attributes leaked into the cookies file: %q", res.Netscape)
	}

	if !strings.Contains(res.Netscape, "\t/\tTRUE\t0\t") {
		t.Fatalf("path/secure were not honoured: %q", res.Netscape)
	}

	if !strings.Contains(res.Netscape, "#HttpOnly_.instagram.com") {
		t.Fatalf("HttpOnly marker missing: %q", res.Netscape)
	}
}

func TestParseCookieInputInfersOtherDomains(t *testing.T) {
	cases := map[string]string{
		"SID=abc; HSID=def; SSID=ghi": ".youtube.com",
		"auth_token=abc; ct0=def":     ".x.com",
		"SESSDATA=abc; bili_jct=def":  ".bilibili.com",
		"c_user=123; xs=abc":          ".facebook.com",
		"tt_webid=abc; msToken=def":   ".tiktok.com",
	}

	for input, want := range cases {
		res, err := ParseCookieInput(input)
		if err != nil {
			t.Errorf("%q: unexpected error: %v", input, err)
			continue
		}

		if res.Domain != want {
			t.Errorf("%q: domain = %q, want %q", input, res.Domain, want)
		}
	}
}

func TestParseCookieInputUsesUrlOrBareDomain(t *testing.T) {
	withURL := "https://vimeo.com/channels/staffpicks\na=1; b=2"

	res, err := ParseCookieInput(withURL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Domain != ".vimeo.com" {
		t.Fatalf("domain = %q, want .vimeo.com", res.Domain)
	}

	withDomain := ".example.org\na=1; b=2"

	res, err = ParseCookieInput(withDomain)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Domain != ".example.org" {
		t.Fatalf("domain = %q, want .example.org", res.Domain)
	}
}

func TestParseCookieInputRejectsGarbage(t *testing.T) {
	if _, err := ParseCookieInput("hello world"); err == nil {
		t.Fatal("expected an error for text without any cookie")
	}

	if _, err := ParseCookieInput("a=1; b=2"); err == nil {
		t.Fatal("expected an error when the domain cannot be inferred")
	}
}

func TestParseCookieInputEmptyClears(t *testing.T) {
	res, err := ParseCookieInput("   ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Netscape != "" || res.Count != 0 {
		t.Fatalf("expected an empty result, got %+v", res)
	}
}

func TestMergeCookiesIsIncremental(t *testing.T) {
	existing := "# Netscape HTTP Cookie File\n" +
		".instagram.com\tTRUE\t/\tFALSE\t0\tcsrftoken\tOLDCSRF\n" +
		".instagram.com\tTRUE\t/\tFALSE\t0\tsessionid\tOLDSESSION\n"

	incoming := "sessionid=NEWSESSION; ds_user_id=1234567890"

	res, entries, err := MergeCookies(existing, incoming)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Added != 1 || res.Updated != 1 || res.Count != 2 || res.Total != 3 {
		t.Fatalf("counts = added %d updated %d count %d total %d", res.Added, res.Updated, res.Count, res.Total)
	}

	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(entries))
	}

	// untouched cookies survive, the updated one is refreshed, the new one added
	if !strings.Contains(res.Netscape, "\tcsrftoken\tOLDCSRF") {
		t.Fatalf("csrftoken was dropped: %s", res.Netscape)
	}
	if !strings.Contains(res.Netscape, "\tsessionid\tNEWSESSION") {
		t.Fatalf("sessionid was not updated: %s", res.Netscape)
	}
	if strings.Contains(res.Netscape, "OLDSESSION") {
		t.Fatalf("old sessionid value still present: %s", res.Netscape)
	}
	if !strings.Contains(res.Netscape, "\tds_user_id\t1234567890") {
		t.Fatalf("ds_user_id was not added: %s", res.Netscape)
	}
}

func TestMergeCookiesKeepsOtherDomains(t *testing.T) {
	existing := "# Netscape HTTP Cookie File\n" +
		".youtube.com\tTRUE\t/\tFALSE\t0\tSID\tyt\n"

	res, _, err := MergeCookies(existing, "sessionid=abc; ds_user_id=42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(res.Netscape, ".youtube.com") {
		t.Fatalf("other domains must be preserved: %s", res.Netscape)
	}
	if !strings.Contains(res.Netscape, ".instagram.com\tTRUE\t/\tFALSE\t0\tsessionid\tabc") {
		t.Fatalf("new cookies missing: %s", res.Netscape)
	}
}

func TestMergeCookiesRejectsGarbageWithoutTouchingExisting(t *testing.T) {
	existing := "# Netscape HTTP Cookie File\n.instagram.com\tTRUE\t/\tFALSE\t0\tcsrf\tkeepme\n"

	if _, _, err := MergeCookies(existing, "hello world"); err == nil {
		t.Fatal("expected an error for text without any cookie")
	}
}

func TestMergeCookiesIntoEmptyFile(t *testing.T) {
	res, _, err := MergeCookies("", "ig_did=X; ds_user_id=42; sessionid=abc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Added != 3 || res.Total != 3 || res.Updated != 0 {
		t.Fatalf("counts = %+v", res)
	}
}
