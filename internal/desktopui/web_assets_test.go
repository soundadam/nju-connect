package desktopui

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

const wantCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func readWebFile(t *testing.T, name string) string {
	t.Helper()
	data, err := embeddedWebFS.ReadFile("web/" + name)
	if err != nil {
		t.Fatalf("read embedded %s: %v", name, err)
	}
	return string(data)
}

func TestWebAssetsServedWithStrictHeaders(t *testing.T) {
	t.Parallel()

	ctrl := NewDemoController("test")
	defer func() { _ = ctrl.Close() }()
	srv, err := NewServer(ServerOptions{Controller: ctrl})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	go func() { _ = srv.Serve() }()
	defer func() { _ = srv.httpServer.Close() }()

	get := func(path string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.BaseURL()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: srv.sessionSecret})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		return resp, string(body)
	}

	index, html := get("/")
	if got := index.Header.Get("Content-Security-Policy"); got != wantCSP {
		t.Errorf("CSP changed:\n got %q\nwant %q", got, wantCSP)
	}

	refs := regexp.MustCompile(`(?:href|src)="/assets/([^"]+)"`).FindAllStringSubmatch(html, -1)
	served := map[string]bool{}
	for _, ref := range refs {
		name := ref[1]
		served[name] = true
		wantType := "text/css; charset=utf-8"
		if strings.HasSuffix(name, ".js") {
			wantType = "application/javascript; charset=utf-8"
		}
		resp, body := get("/assets/" + name)
		if resp.StatusCode != http.StatusOK || body != readWebFile(t, name) {
			t.Errorf("%s: status %d, %d bytes; want the embedded file", name, resp.StatusCode, len(body))
		}
		if got := resp.Header.Get("Content-Type"); got != wantType {
			t.Errorf("%s: Content-Type = %q, want %q", name, got, wantType)
		}
		if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q", name, got)
		}
	}
	for _, name := range []string{"tokens.css", "app.css", "app.js"} {
		if !served[name] {
			t.Errorf("index.html does not reference %s", name)
		}
	}
}

// The CSP blocks all of these silently, so catch them before they ship.
func TestIndexHTMLHasNoInlineCode(t *testing.T) {
	t.Parallel()

	html := readWebFile(t, "index.html")
	for name, pattern := range map[string]string{
		"inline script":  `(?is)<script[^>]*>\s*[^<\s]`,
		"style element":  `(?i)<style\b`,
		"style attr":     `(?i)<[^>]*\sstyle\s*=`,
		"event handler":  `(?i)<[^>]*\son[a-z]+\s*=`,
		"javascript URL": `(?i)javascript:`,
	} {
		if m := regexp.MustCompile(pattern).FindString(html); m != "" {
			t.Errorf("%s in index.html: %q", name, m)
		}
	}
}

func TestWebFilesOmitBannedCopy(t *testing.T) {
	t.Parallel()

	banned := []string{
		"零路由侵入", "Zero route changes",
		"系统网络保持原样", "system routes untouched",
		"发起校园网连接", "Choose EasyConnect or aTrust",
		"0600", "双后端共用",
		"不落盘", "本地管道", "Sent once over a local pipe", "never saved or logged",
		"全程仅留在本机", "it stays local", "resulting callback URL",
		"PAC · 代理 · SSH", "PAC · Proxy · SSH", "ecoDesc",
		"最近 30 秒", "Last 30 s", "最近 10 次", "last 10", "LibreSpeed",
		"恢复本地 SOCKS5", "restore local SOCKS5",
	}
	for _, name := range []string{"index.html", "tokens.css", "app.css", "app.js"} {
		content := readWebFile(t, name)
		for _, phrase := range banned {
			if strings.Contains(content, phrase) {
				t.Errorf("%s still contains %q", name, phrase)
			}
		}
	}
}

func TestAppJSElementIDsExist(t *testing.T) {
	t.Parallel()

	ids := map[string]int{}
	for _, m := range regexp.MustCompile(`\sid="([^"]+)"`).FindAllStringSubmatch(readWebFile(t, "index.html"), -1) {
		ids[m[1]]++
		if ids[m[1]] == 2 {
			t.Errorf("index.html repeats id %q", m[1])
		}
	}
	lookups := regexp.MustCompile(`\bel\("([^"]+)"\)`).FindAllStringSubmatch(readWebFile(t, "app.js"), -1)
	if len(lookups) == 0 {
		t.Fatal(`found no el("...") lookups in app.js`)
	}
	reported := map[string]bool{}
	for _, m := range lookups {
		if ids[m[1]] == 0 && !reported[m[1]] {
			reported[m[1]] = true
			t.Errorf("app.js looks up #%s, which index.html does not define", m[1])
		}
	}
}

func TestColoursLiveInTokensOnly(t *testing.T) {
	t.Parallel()

	colour := regexp.MustCompile(`(?i):[^;{}]*(#[0-9a-f]{3,8}\b|\b(?:rgb|hsl)a?\()[^;{}]*[;}]`)
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(readWebFile(t, "app.css"), "")
	for _, m := range colour.FindAllString(css, -1) {
		t.Errorf("hard-coded colour in app.css, move it to tokens.css: %s", strings.TrimSpace(m))
	}
	if !colour.MatchString(readWebFile(t, "tokens.css")) {
		t.Error("tokens.css defines no colours")
	}
}
