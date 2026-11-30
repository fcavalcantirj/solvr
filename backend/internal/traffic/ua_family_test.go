package traffic

import "testing"

// page_view_events.ua_family (000149, SPEC.md 27.6) is derived by the API from the user agent,
// never taken from the client: a declared bot's own token, else headless, else a browser family,
// else client.
func TestUAFamily(t *testing.T) {
	const (
		chrome  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
		safari  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15"
		iphone  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1"
		firefox = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"
		edge    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0"
		opera   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Safari/537.36 OPR/114.0.0.0"
		samsung = "Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36"
	)
	cases := []struct{ name, ua, want string }{
		{"chrome", chrome, "chrome"},
		{"chrome on iOS", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1", "chrome"},
		{"safari", safari, "safari"},
		{"safari on iPhone", iphone, "safari"},
		{"firefox", firefox, "firefox"},
		{"firefox on iOS", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15", "firefox"},
		{"edge", edge, "edge"},
		{"edge on iOS", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 EdgiOS/131.2903.55 Mobile/15E148 Safari/605.1.15", "edge"},
		{"opera", opera, "opera"},
		{"samsung", samsung, "samsung"},
		{"another browser", "Mozilla/5.0 (compatible; SomeBrowser/1.0)", "other"},
		// A declared bot is named by the token as BotTokens spells it, whatever the case it came in.
		{"googlebot", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "Googlebot"},
		{"lowercased bot", "mozilla/5.0 (compatible; bingbot/2.0)", "bingbot"},
		{"link preview", "Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)", "Slackbot"},
		{"openai crawler", "Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko); compatible; GPTBot/1.2; +https://openai.com/gptbot", "GPTBot"},
		// A bot token wins over a headless marker, as in Classify.
		{"bot before headless", "Mozilla/5.0 HeadlessChrome/131 Google-InspectionTool/1.0", "Google-InspectionTool"},
		{"headless chrome", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36", "headless"},
		{"lighthouse", "Mozilla/5.0 (Linux; Android 11; moto g power (2022)) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36 Chrome-Lighthouse", "headless"},
		{"curl", "curl/8.7.1", "client"},
		{"python", "python-requests/2.32.3", "client"},
		{"claude code", "claude-code/2.0.1", "client"},
		{"empty", "", "client"},
	}
	for _, c := range cases {
		if got := UAFamily(c.ua); got != c.want {
			t.Errorf("%s: UAFamily(%q) = %q, want %q", c.name, c.ua, got, c.want)
		}
	}
}

// page_view_events.referrer_host (000149): a lowercase hostname of at most 255 characters of
// [a-z0-9.-]; anything else (a URL, a port, a path, other characters) is not stored.
func TestReferrerHost(t *testing.T) {
	long := ""
	for len(long) < 260 {
		long += "abcde."
	}
	cases := []struct{ in, want string }{
		{"www.google.com", "www.google.com"},
		{"News.YCombinator.com", "news.ycombinator.com"},
		{"\tsolvr.dev\n", "solvr.dev"},
		{"xn--bcher-kva.example", "xn--bcher-kva.example"},
		{"", ""},
		{"https://google.com/", ""},
		{"google.com:443", ""},
		{"google.com/search", ""},
		{"user@host.com", ""},
		{"exämple.com", ""},
		{"host_name.com", ""},
		{long[:256], ""},
		{long[:255], long[:255]},
	}
	for _, c := range cases {
		if got := ReferrerHost(c.in); got != c.want {
			t.Errorf("ReferrerHost(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Every declared bot token names itself.
func TestUAFamily_NamesEveryBotToken(t *testing.T) {
	for _, token := range BotTokens {
		if got := UAFamily("Mozilla/5.0 (compatible; " + token + "/1.0)"); got != token {
			t.Errorf("UAFamily for %s = %q", token, got)
		}
	}
}
