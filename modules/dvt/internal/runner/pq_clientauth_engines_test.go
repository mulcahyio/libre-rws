//go:build engines

// Client-certificate rejection in tls_pq with the real worker and openssl
// tool (issue #104): before the fix the same server passed or failed by
// timing, so every case runs several times and must always agree.

package runner

import (
	"context"
	"crypto/tls"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// clientAuthRepeats is how often each case is probed; the evidence run
// sets LIBRE_DVT_CLIENT_AUTH_REPEATS=50 (issue #104).
func clientAuthRepeats(t *testing.T) int {
	v := os.Getenv("LIBRE_DVT_CLIENT_AUTH_REPEATS")
	if v == "" {
		return 10
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		t.Fatalf("LIBRE_DVT_CLIENT_AUTH_REPEATS=%q", v)
	}
	return n
}

// Verifies: DVT-SRS-171
func TestPQClientAuthRepeated(t *testing.T) {
	k := newPQPKI(t)
	e := realEngines(t)
	goPort := func(t *testing.T) int {
		p, _ := k.goPeer(t, "p384", nil, true)
		return p.Port
	}
	sslPort := func(t *testing.T) int {
		return startSServer(t, k.leafs["p384"], "-CAfile", k.pki.Root.File, "-Verify", "1", "-verify_return_error").port
	}
	for _, peer := range []struct {
		name string
		port func(*testing.T) int
	}{{"go", goPort}, {"openssl", sslPort}} {
		for _, tc := range []struct{ name, cert, want string }{
			{"trusted", "client", engine.ClientAuthAccepted},
			{"untrusted", "other-client", engine.ClientAuthRejected},
			{"missing", "", engine.ClientAuthRejected},
		} {
			for _, offer := range []string{engine.OfferDefault, engine.OfferTLS12} {
				t.Run(peer.name+"/"+tc.name+"/"+offer, func(t *testing.T) {
					// Every peer starts before the parallel probes: their
					// connections could take the port chosen for s_server.
					port := peer.port(t)
					t.Parallel()
					pt := engine.PQTarget{Host: "127.0.0.1", Port: port, TLS: &engine.TLS{CAFile: k.pki.Root.File}}
					if tc.cert != "" {
						pt.TLS.ClientCert, pt.TLS.ClientKey = k.leafs[tc.cert].CertFile, k.leafs[tc.cert].KeyFile
					}
					got := map[string]int{}
					n := clientAuthRepeats(t)
					for range n {
						r, _, err := e.PQProbe(context.Background(), pt, offer)
						if err != nil {
							t.Fatal(err)
						}
						o, err := engine.ParseSClient(r)
						if err != nil {
							t.Fatal(err)
						}
						if offer == engine.OfferDefault && o.Group != "X25519MLKEM768" {
							t.Fatalf("group %q", o.Group)
						}
						got[o.ClientAuth+" ("+o.ClientAuthDetail+")"]++
					}
					t.Logf("%d probes: %v", n, got)
					if len(got) != 1 {
						t.Fatalf("answers differ: %v", got)
					}
					for a := range got {
						if !strings.HasPrefix(a, tc.want+" (") {
							t.Fatalf("answer %s, want %s", a, tc.want)
						}
					}
				})
			}
		}
	}
}

// The whole step, for a DIMSE and a DICOMweb target: a rejected client
// fails, a trusted one passes, and one the target only invites passes.
//
// Verifies: DVT-SRS-171, DVT-SRS-172
func TestPQClientAuthStep(t *testing.T) {
	k := newPQPKI(t)
	base := func(auth tls.ClientAuthType, noTickets bool) *tls.Config {
		return &tls.Config{Certificates: []tls.Certificate{k.leafs["p384"].TLS}, MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
			ClientAuth: auth, ClientCAs: fakepeer.Pool(k.pki.Root), SessionTicketsDisabled: noTickets}
	}
	// hangUp closes the TCP connection when it has seen the client's
	// certificate, so no alert reaches the client.
	hangUp := base(tls.RequireAnyClientCert, false)
	hangUp.GetConfigForClient = func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		c := base(tls.RequireAnyClientCert, false)
		c.VerifyConnection = func(tls.ConnectionState) error { _ = h.Conn.Close(); return errors.New("test peer hangs up") }
		return c, nil
	}
	for _, tc := range []struct {
		name, cert string
		cfg        *tls.Config
		auth       string // the default probe's client_auth
		pass       bool
	}{
		{"trusted", "client", base(tls.RequireAndVerifyClientCert, false), "accepted", true},
		{"trusted, no session tickets", "client", base(tls.RequireAndVerifyClientCert, true), "not rejected", true},
		{"untrusted", "other-client", base(tls.RequireAndVerifyClientCert, false), "rejected", false},
		{"untrusted, no session tickets", "other-client", base(tls.RequireAndVerifyClientCert, true), "rejected", false},
		{"missing", "", base(tls.RequireAndVerifyClientCert, false), "rejected", false},
		{"closed without an alert", "client", hangUp, "rejected", false},
		{"optional and missing", "", base(tls.VerifyClientCertIfGiven, false), "accepted", true},
		{"not asked for", "client", base(tls.NoClientCert, false), "", true},
	} {
		tl := func() *store.TLS {
			s := k.target(0, false)
			if tc.cert != "" {
				s.ClientCertFile, s.ClientKeyFile = k.leafs[tc.cert].CertFile, k.leafs[tc.cert].KeyFile
			}
			return s
		}
		check := func(t *testing.T, tg *store.Target) {
			t.Helper()
			s := runPQReal(t, "pq-required", "", tg).Steps[0]
			if s.Verdict.Passed() != tc.pass {
				t.Fatalf("verdict %s: %v", s.Verdict, failedAssertions(s))
			}
			p := probeByOffer(s, engine.OfferDefault)
			if p.ClientAuth != tc.auth || p.Group != "X25519MLKEM768" || (p.ClientCertificate != nil) != (tc.cert != "") {
				t.Fatalf("default probe: %+v", p)
			}
			for _, f := range failedAssertions(s) {
				if !strings.HasPrefix(f, "tls_pq.client_certificate: rejected") {
					t.Errorf("another assertion failed: %s", f)
				}
			}
		}
		t.Run("dimse/"+tc.name, func(t *testing.T) {
			t.Parallel()
			p := startPeer(t, tc.cfg.Clone(), goodScript())
			check(t, peerTarget(p, tl()))
			for _, c := range p.Conns() {
				if c.RQ != nil || len(c.PDUs) > 0 {
					t.Errorf("the peer received data after the handshake: %+v", c)
				}
			}
		})
		t.Run("dicomweb/"+tc.name, func(t *testing.T) {
			t.Parallel()
			ws := tl()
			ws.MoveClientCert = "" // DIMSE only
			w := startWeb(t, tc.cfg.Clone(), fakepeer.WebScript{})
			check(t, webTargetFor(t, w.URL, "secret-token-for-the-pq-probe", ws))
			if n := len(w.Requests()); n != 0 {
				t.Errorf("%d HTTP request(s) from probes", n)
			}
		})
	}
}
