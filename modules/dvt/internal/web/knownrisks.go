package web

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/mulcahyio/libre-rws/modules/dvt"
)

const riskCookie = "libredvt_known_risks"

// webCSS is for the web interface only, so reports stay as they are.
const webCSS = `
.overlay { position: fixed; inset: 0; z-index: 10; display: grid; place-items: center; padding: 1rem; background: rgba(0, 0, 0, .55); }
.dialog { background: var(--surface-200); border-top: 4px solid var(--warn); border-radius: 8px; padding: 1.2rem 1.5rem; max-width: 560px; max-height: 100%; overflow: auto; }
.dialog form { display: flex; flex-wrap: wrap; gap: .6rem; margin: 1rem 0; }
button.plain { background: transparent; color: var(--ink); border: 1px solid var(--line-strong); }
[inert] { user-select: none; }
`

// riskMark identifies this version and this text. An acceptance of another
// version or of an older text does not match it (DVT-SRS-282).
func riskMark(version string) string {
	h := sha256.Sum256([]byte(version + "\n" + dvt.KnownRisksText))
	return hex.EncodeToString(h[:16])
}

// risksPending reports whether the page has to show the popup: the user is
// logged in, has not answered in this session and has not accepted this
// version in this browser.
func (s *Server) risksPending(r *http.Request) bool {
	ses, ok := r.Context().Value(ctxKey{}).(*session)
	if !ok || ses.risksAnswered.Load() {
		return false
	}
	c, err := r.Cookie(riskCookie)
	return err != nil || c.Value != s.riskMark
}

func (s *Server) risksPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "known-risks", page{Title: "Known risks", Nav: "known-risks", Data: s.risks})
}

func (s *Server) risksPost(w http.ResponseWriter, r *http.Request) {
	answer := r.FormValue("answer")
	switch answer {
	case "accept":
		// #nosec G124 -- Secure as for the session cookie (auth.setCookie); holds no secret
		http.SetCookie(w, &http.Cookie{Name: riskCookie, Value: s.riskMark, Path: "/", HttpOnly: true,
			Secure: s.o.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: 365 * 24 * 3600})
	case "close":
	default:
		http.Error(w, "answer must be accept or close", http.StatusBadRequest)
		return
	}
	if ses, ok := r.Context().Value(ctxKey{}).(*session); ok {
		ses.risksAnswered.Store(true)
	}
	s.o.Log.Info("known risks", "answer", answer, "version", s.o.Version, "ip", clientIP(r))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
