package ui

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Valar-D0haeris/alveole/internal/app"
)

func serve(t *testing.T, link string) (*Server, *http.Client) {
	s := New(app.New(t.TempDir(), "alveole"), link)
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.handler().ServeHTTP(w, r) }))
	t.Cleanup(h.Close)
	s.host = strings.TrimPrefix(h.URL, "http://")
	jar, _ := cookiejar.New(nil)
	return s, &http.Client{Jar: jar}
}

func do(t *testing.T, c *http.Client, method, url, body string, headers ...string) (int, string) {
	t.Helper()
	r, _ := http.NewRequest(method, url, strings.NewReader(body))
	for i := 0; i < len(headers); i += 2 {
		if headers[i] == "Host" {
			r.Host = headers[i+1]
		}
		r.Header.Set(headers[i], headers[i+1])
	}
	resp, err := c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestOnlyOurPageGetsIn(t *testing.T) {
	s, c := serve(t, "")
	base := "http://" + s.host
	for _, p := range []string{"/", "/?ticket=x", "/api/texts", "/api/state", "/icon/a"} {
		if code, _ := do(t, c, "GET", base+p, ""); code != 403 {
			t.Errorf("%s without a ticket: %d", p, code)
		}
	}
	if code, _ := do(t, c, "POST", base+"/ticket", "", "X-Alveole-Secret", "x"); code != 403 {
		t.Error("ticket given without the secret")
	}
	ticket := s.ticket()
	if code, body := do(t, c, "GET", ticket, ""); code != 200 || !strings.Contains(body, "Alvéole") {
		t.Fatal(code)
	}
	if code, _ := do(t, &http.Client{}, "GET", ticket, ""); code != 403 {
		t.Error("a ticket was used twice")
	}
	if code, _ := do(t, c, "GET", base+"/api/texts", ""); code != 200 {
		t.Error(code)
	}
	if code, _ := do(t, c, "GET", base+"/api/texts", "", "Host", "evil.example"); code != 403 {
		t.Error("another host name was accepted")
	}
	for origin, want := range map[string]int{"": 403, "https://evil.example": 403, "null": 403, base: 200} {
		if code, _ := do(t, c, "POST", base+"/api/ping", "{}", "Origin", origin); code != want {
			t.Errorf("origin %q: %d", origin, code)
		}
	}
	if code, _ := do(t, c, "GET", base+"/icon/..%2f..%2fx", ""); code != 404 {
		t.Error("an icon outside the profiles was read")
	}
	if code, body := do(t, c, "POST", base+"/api/save", `{"name":"","color":"#000000"}`, "Origin", base); code != 400 || !strings.Contains(body, "err.name") {
		t.Error(code, body)
	}
}

func TestLinkStaysSecret(t *testing.T) {
	s, c := serve(t, "claude://login?code=SECRET")
	base := "http://" + s.host
	do(t, c, "GET", s.ticket(), "")
	code, body := do(t, c, "GET", base+"/api/state", "")
	if code != 200 && code != 400 || strings.Contains(body, "SECRET") {
		t.Fatal(code, body)
	}
	for _, p := range []string{"save", "delete", "sync"} {
		if code, _ := do(t, c, "POST", base+"/api/"+p, "{}", "Origin", base); code != 404 {
			t.Errorf("%s is available while choosing a link: %d", p, code)
		}
	}
	if code, _ := do(t, c, "POST", base+"/ticket", "", "X-Alveole-Secret", s.secret); code != 403 {
		t.Error(code)
	}
}
