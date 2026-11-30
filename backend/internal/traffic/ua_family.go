package traffic

import "strings"

// The families of page_view_events.ua_family (000149) besides a declared bot's own token.
const (
	UAFamilyHeadless = "headless"
	UAFamilyChrome   = "chrome"
	UAFamilySafari   = "safari"
	UAFamilyFirefox  = "firefox"
	UAFamilyEdge     = "edge"
	UAFamilyOpera    = "opera"
	UAFamilySamsung  = "samsung"
	UAFamilyOther    = "other"
	UAFamilyClient   = "client"
)

// browserFamilies are the browser families in the order they are told apart: a browser built on
// Chromium names Chrome and Safari as well, and Chrome names Safari, so each is looked for
// before the families its user agent also names.
var browserFamilies = []struct {
	family string
	tokens []string
}{
	{UAFamilySamsung, []string{"samsungbrowser/"}},
	{UAFamilyEdge, []string{"edg/", "edga/", "edgios/", "edge/"}},
	{UAFamilyOpera, []string{"opr/", "opios/", "opera"}},
	{UAFamilyFirefox, []string{"firefox/", "fxios/"}},
	{UAFamilyChrome, []string{"chrome/", "crios/", "chromium/"}},
	{UAFamilySafari, []string{"safari/"}},
}

// referrerHostMax is the longest referring host stored, in characters (a DNS name's limit).
const referrerHostMax = 255

// ReferrerHost is the referring host of a page view as stored (SPEC.md 27.6): the reported host
// lowercased when it is a hostname of at most 255 characters of [a-z0-9.-], else "" (stored
// NULL). The web server reports a host, never a URL; a URL, a port or a path is not a host.
func ReferrerHost(reported string) string {
	host := strings.ToLower(strings.TrimSpace(reported))
	if host == "" || len(host) > referrerHostMax {
		return ""
	}
	for _, c := range host {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '-' {
			return ""
		}
	}
	return host
}

// UAFamily names the family of a page view's user agent (SPEC.md 27.6), derived here and never
// taken from the client: the BotTokens token a declared bot names, as the list spells it; else
// "headless" for a headless marker; else the browser's family (chrome, safari, firefox, edge,
// opera, samsung, or other); else "client" (an agent's HTTP client, or no user agent at all).
func UAFamily(userAgent string) string {
	lower := strings.ToLower(userAgent)
	for i, needle := range botNeedles {
		if strings.Contains(lower, needle) {
			return BotTokens[i]
		}
	}
	if hasHeadlessMarker(userAgent) {
		return UAFamilyHeadless
	}
	if !isBrowser(userAgent) {
		return UAFamilyClient
	}
	for _, b := range browserFamilies {
		for _, token := range b.tokens {
			if strings.Contains(lower, token) {
				return b.family
			}
		}
	}
	return UAFamilyOther
}
