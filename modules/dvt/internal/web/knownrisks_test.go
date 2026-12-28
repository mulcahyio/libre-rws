package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/report"
)

const popup = `role="alertdialog"`

func fetch(t *testing.T, ts *httptest.Server, path string, cookies ...*http.Cookie) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", ts.URL+path, nil)
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(c)
		}
	}
	resp, err := noRedirect().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func shown(t *testing.T, ts *httptest.Server, cookies ...*http.Cookie) bool {
	t.Helper()
	status, body := fetch(t, ts, "/", cookies...)
	if status != http.StatusOK {
		t.Fatalf("home: %d", status)
	}
	if n := strings.Count(body, " inert>"); strings.Contains(body, popup) != (n == 3) {
		t.Fatalf("popup shown: %v, but %d of 3 page parts are blocked", strings.Contains(body, popup), n)
	}
	return strings.Contains(body, popup)
}

func riskCookieOf(resp *http.Response) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == riskCookie {
			return c
		}
	}
	return nil
}

// Verifies: DVT-SRS-282
func TestKnownRisksPopup(t *testing.T) {
	s, _, ts := newTest(t)
	if _, body := fetch(t, ts, "/login"); strings.Contains(body, popup) {
		t.Error("popup before login")
	}
	c, csrf := login(t, ts)
	if !shown(t, ts, c) {
		t.Fatal("no popup after login")
	}
	_, body := fetch(t, ts, "/targets", c)
	for _, want := range []string{popup, ">Known Risks</h1>", ">Accept</button>", ">Read Risk Document</a>", ">Close</button>",
		`href="/known-risks" target="_blank"`} {
		if !strings.Contains(body, want) {
			t.Errorf("popup lacks %s", want)
		}
	}

	// Reading the document is not an answer.
	if status, body := fetch(t, ts, "/known-risks", c); status != http.StatusOK || strings.Contains(body, popup) {
		t.Errorf("document: status %d, popup on it %v", status, strings.Contains(body, popup))
	}
	if !shown(t, ts, c) {
		t.Error("popup gone after opening the document")
	}

	// Neither is a request without the CSRF token or with another answer.
	if r := post(t, ts, c, "/known-risks", url.Values{"answer": {"accept"}}); r.StatusCode != http.StatusForbidden {
		t.Errorf("without CSRF token: %d", r.StatusCode)
	}
	if r := post(t, ts, c, "/known-risks", url.Values{"csrf": {csrf}, "answer": {"maybe"}}); r.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown answer: %d", r.StatusCode)
	}
	if !shown(t, ts, c) {
		t.Error("popup gone without a valid answer")
	}

	// Close: gone for this session, back at the next login.
	r := post(t, ts, c, "/known-risks", url.Values{"csrf": {csrf}, "answer": {"close"}})
	if r.StatusCode != http.StatusSeeOther || riskCookieOf(r) != nil {
		t.Errorf("close: status %d, cookie %v", r.StatusCode, riskCookieOf(r))
	}
	if shown(t, ts, c) {
		t.Error("popup still there after Close")
	}
	c, csrf = login(t, ts)
	if !shown(t, ts, c) {
		t.Error("popup not back at the next login after Close")
	}

	// Accept: gone in this browser, also after the next login.
	r = post(t, ts, c, "/known-risks", url.Values{"csrf": {csrf}, "answer": {"accept"}})
	ok := riskCookieOf(r)
	if ok == nil || !ok.HttpOnly || ok.SameSite != http.SameSiteStrictMode || ok.MaxAge <= 0 {
		t.Fatalf("acceptance cookie: %+v", ok)
	}
	if shown(t, ts, c) {
		t.Error("popup still there after Accept")
	}
	c, _ = login(t, ts)
	if shown(t, ts, c, ok) {
		t.Error("popup back after Accept")
	}
	if !shown(t, ts, c) {
		t.Error("another browser: no popup")
	}

	// Another version, or a changed document, asks again.
	if riskMark("other") == s.riskMark {
		t.Error("the mark does not depend on the version")
	}
	old := dvt.KnownRisksText
	dvt.KnownRisksText += "x"
	changed := riskMark(s.o.Version)
	dvt.KnownRisksText = old
	if changed == s.riskMark {
		t.Error("the mark does not depend on the document")
	}
	s.riskMark = changed
	if !shown(t, ts, c, ok) {
		t.Error("popup not back after a change")
	}
}

// Verifies: DVT-SRS-281
func TestKnownRisksPage(t *testing.T) {
	s, _, ts := newTest(t)
	if status, _ := fetch(t, ts, "/known-risks"); status != http.StatusSeeOther {
		t.Errorf("without login: %d", status)
	}
	c, _ := login(t, ts)
	_, body := fetch(t, ts, "/known-risks", c)
	n := 0
	for _, b := range s.risks.Blocks {
		for _, k := range b.Risks {
			n++
			for _, v := range []string{k.ID, k.Level, k.Description, k.Mitigation} {
				if !strings.Contains(strings.NewReplacer("&#34;", `"`, "&#39;", "'", "&#43;", "+").Replace(body), v) {
					t.Errorf("%s: page lacks %q", k.ID, v)
				}
			}
		}
	}
	if n == 0 || !strings.Contains(body, "Applies to: LibreDVT "+s.risks.Version) {
		t.Errorf("%d risks, version line missing or empty", n)
	}
	if _, home := fetch(t, ts, "/", c); !strings.Contains(home, `<a href="/known-risks">Known risks</a></footer>`) {
		t.Error("no link to the document in the footer")
	}
	if strings.Contains(report.CSS, ".overlay") {
		t.Error("popup styles belong to the web interface, not to reports")
	}
}
