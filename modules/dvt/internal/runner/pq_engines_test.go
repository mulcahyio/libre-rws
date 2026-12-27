//go:build engines

// Post-quantum probe positive controls with the real worker and the real
// openssl tool against peers that record the group they chose themselves:
// LibreDVT's Go test peer (crypto/tls ConnectionState().CurveID) and
// OpenSSL 3.5 s_server (-trace, the group of its ServerHello key share).
// Runs in the LibreDVT test image only (DVT-SRS-165…-170).

package runner

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// goName maps Go's CurveID names to OpenSSL's group names.
var goName = map[tls.CurveID]string{
	tls.X25519MLKEM768: "X25519MLKEM768", tls.SecP256r1MLKEM768: "SecP256r1MLKEM768", tls.SecP384r1MLKEM1024: "SecP384r1MLKEM1024",
	tls.X25519: "x25519", tls.CurveP256: "secp256r1", tls.CurveP384: "secp384r1", tls.CurveP521: "secp521r1",
}

// curveLog records the group of every handshake the Go peer completed.
type curveLog struct {
	mu     sync.Mutex
	groups []string
}

func (l *curveLog) add(cs tls.ConnectionState) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, ok := goName[cs.CurveID]
	if !ok {
		n = "unknown:" + cs.CurveID.String()
	}
	l.groups = append(l.groups, n)
	return nil
}

func (l *curveLog) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.groups...)
}

type pqPKI struct {
	pki   *fakepeer.PKI
	leafs map[string]*fakepeer.Leaf
}

func newPQPKI(t *testing.T) *pqPKI {
	t.Helper()
	p, err := fakepeer.NewPKI(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	k := &pqPKI{pki: p, leafs: map[string]*fakepeer.Leaf{}}
	lo := []net.IP{net.ParseIP("127.0.0.1")}
	p256CA, err := p.NewCA("p256-inter", p.Root, fakepeer.KeyP256)
	if err != nil {
		t.Fatal(err)
	}
	for name, o := range map[string]fakepeer.LeafOpts{
		"p384":         {Issuer: p.Root, CN: "peer", IPs: lo},
		"rsa3072":      {Issuer: p.Root, CN: "peer", IPs: lo, KeyAlg: fakepeer.KeyRSA3072},
		"p256":         {Issuer: p.Root, CN: "peer", IPs: lo, KeyAlg: fakepeer.KeyP256},
		"rsa2048":      {Issuer: p.Root, CN: "peer", IPs: lo, KeyAlg: fakepeer.KeyRSA2048},
		"ed25519":      {Issuer: p.Root, CN: "peer", IPs: lo, KeyAlg: fakepeer.KeyEd25519},
		"p256-inter":   {Issuer: p256CA, CN: "peer", IPs: lo, WithIssuer: true},
		"client":       {Issuer: p.Root, CN: "libredvt", Client: true},
		"other-client": {Issuer: p.OtherCA, CN: "libredvt", Client: true},
	} {
		l, err := p.Issue(name, o)
		if err != nil {
			t.Fatal(err)
		}
		k.leafs[name] = l
	}
	return k
}

// goPeer is a Go TLS DICOM peer with the given groups (nil = Go's
// default) that logs the group of every handshake.
func (k *pqPKI) goPeer(t *testing.T, leaf string, groups []tls.CurveID, mutual bool) (*fakepeer.Peer, *curveLog) {
	t.Helper()
	log := &curveLog{}
	cfg := &tls.Config{Certificates: []tls.Certificate{k.leafs[leaf].TLS}, MinVersion: tls.VersionTLS12, CurvePreferences: groups,
		VerifyConnection: log.add}
	if mutual {
		cfg.ClientAuth, cfg.ClientCAs = tls.RequireAndVerifyClientCert, fakepeer.Pool(k.pki.Root)
	}
	return startPeer(t, cfg, goodScript()), log
}

func (k *pqPKI) target(_ int, mutual bool) *store.TLS {
	// Revocation off: these tests compare every handshake the peer logged
	// with the probes one to one; the revocation probe is tested in
	// revocation_engines_test.go.
	tl := &store.TLS{MinVersion: "1.2", CAFile: k.pki.Root.File, MoveClientCert: "required", Revocation: store.RevOff}
	if mutual {
		tl.ClientCertFile, tl.ClientKeyFile = k.leafs["client"].CertFile, k.leafs["client"].KeyFile
	}
	return tl
}

func runPQReal(t *testing.T, level, certs string, tg *store.Target) *result.Run {
	t.Helper()
	src := "name: pq\ntarget: " + tg.Name + "\nsteps:\n  - id: pq\n    type: tls_pq\n    level: " + level + "\n"
	if certs != "" {
		src += "    certificates: " + certs + "\n"
	}
	e := realEngines(t)
	rn := &Runner{Engines: e, WorkDir: t.TempDir(), Version: "0.3.0-dev"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r := rn.Run(ctx, "id", setup(t, src), tg, nil)
	for _, s := range r.Steps {
		t.Logf("  %-8s %s", s.Verdict, strings.Join(s.Messages, " | "))
	}
	return r
}

// probedGroups lists the group of every completed probe, in order.
func probedGroups(s result.Step) []string {
	var out []string
	for _, x := range s.Evidence.Exchanges {
		if x.Probe != nil && x.Probe.Outcome == engine.ProbeCompleted {
			out = append(out, x.Probe.Group)
		}
	}
	return out
}

func probeOutcomes(s result.Step) string {
	var out []string
	for _, x := range s.Evidence.Exchanges {
		if x.Probe != nil {
			out = append(out, x.Probe.Offer+"="+x.Probe.Outcome+":"+x.Probe.Group)
		}
	}
	return strings.Join(out, " ")
}

// Every probe's recorded group equals the group the Go peer logged for that
// connection, and the peer received nothing after the handshake.
//
// Verifies: DVT-SRS-165, DVT-SRS-168, DVT-SRS-189
func TestPQProbeGoPeers(t *testing.T) {
	k := newPQPKI(t)
	hybrid := []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024}
	for _, tc := range []struct {
		name   string
		groups []tls.CurveID
		level  string
		pass   bool
	}{
		{"hybrid-only", hybrid, "pq-required", true},
		{"classical-only", []tls.CurveID{tls.X25519, tls.CurveP384}, "pq-preferred", false},
		{"classical-only", []tls.CurveID{tls.X25519, tls.CurveP384}, "compatible", true},
		{"Go default", nil, "pq-preferred", true},
		{"Go default accepts classical", nil, "pq-required", false},
		{"SecP384r1MLKEM1024 only", []tls.CurveID{tls.SecP384r1MLKEM1024}, "cnsa", true},
	} {
		t.Run(tc.name+"/"+tc.level, func(t *testing.T) {
			p, log := k.goPeer(t, "p384", tc.groups, false)
			tg := peerTarget(p, k.target(p.Port, false))
			r := runPQReal(t, tc.level, "", tg)
			s := r.Steps[0]
			if s.Verdict.Passed() != tc.pass {
				t.Fatalf("verdict %s: %v (%s)", s.Verdict, failedAssertions(s), probeOutcomes(s))
			}
			got, want := probedGroups(s), log.list()
			// The identity probe (DVT-SRS-170) is the last handshake the peer
			// saw; a peer that refuses the default offer gives "not determined".
			switch {
			case r.IdentityProbe == nil:
				t.Fatal("no identity probe")
			case r.IdentityProbe.Probe != nil:
				got = append(got, r.IdentityProbe.Probe.Group)
			case !strings.HasPrefix(r.IdentityProbe.NotDetermined, "refused"):
				t.Fatalf("identity probe: %+v", r.IdentityProbe)
			}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("probe groups %v, peer logged %v", got, want)
			}
			t.Logf("probe groups %v = Go peer CurveID log %v", got, want)
			for i, c := range p.Conns() {
				if c.RQ != nil || len(c.PDUs) > 0 || c.PData > 0 {
					t.Errorf("connection %d: the peer received data after the handshake: %+v", i, c)
				}
			}
		})
	}
}

// Certificate algorithms are recorded and flagged ones marked, for leaves
// and a P-256 intermediate (DVT-SRS-167); `no-flagged` fails on them and
// `cnsa` needs P-384/RSA-3072+ with SHA-384 signatures (DVT-SRS-168).
//
// Verifies: DVT-SRS-167, DVT-SRS-168
func TestPQCertificatesGoPeers(t *testing.T) {
	k := newPQPKI(t)
	hybrid := []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024}
	for _, tc := range []struct {
		leaf, key, certs string
		pass             bool
		flagged          []string // keys of flagged certificates
	}{
		{"p384", "EC P-384", "no-flagged", true, nil},
		{"rsa3072", "RSA 3072", "no-flagged", true, nil},
		{"p256", "EC P-256", "no-flagged", false, []string{"EC P-256"}},
		{"rsa2048", "RSA 2048", "no-flagged", false, []string{"RSA 2048"}},
		{"ed25519", "Ed25519", "no-flagged", false, []string{"Ed25519"}},
		{"p256-inter", "EC P-384", "no-flagged", false, []string{"EC P-256"}},
		{"p256", "EC P-256", "any", true, []string{"EC P-256"}},
		{"p384", "EC P-384", "cnsa", true, nil},
		{"p256-inter", "EC P-384", "cnsa", false, []string{"EC P-256"}},
	} {
		t.Run(tc.leaf+"/"+tc.certs, func(t *testing.T) {
			p, _ := k.goPeer(t, tc.leaf, hybrid, false)
			r := runPQReal(t, "pq-required", tc.certs, peerTarget(p, k.target(p.Port, false)))
			s := r.Steps[0]
			if s.Verdict.Passed() != tc.pass {
				t.Fatalf("verdict %s: %v", s.Verdict, failedAssertions(s))
			}
			def := s.Evidence.Exchanges[0].Probe
			if def == nil || len(def.Certificates) == 0 || def.Certificates[0].Key != tc.key {
				t.Fatalf("default probe certificates: %+v", def)
			}
			var flagged []string
			for _, c := range def.Certificates {
				if c.Status == engine.AlgFlagged {
					flagged = append(flagged, c.Key)
				}
			}
			if strings.Join(flagged, ",") != strings.Join(tc.flagged, ",") {
				t.Fatalf("flagged %v, want %v (%+v)", flagged, tc.flagged, def.Certificates)
			}
			if tc.leaf == "p256-inter" && len(def.Certificates) != 2 {
				t.Fatalf("chain of %d, want leaf and intermediate", len(def.Certificates))
			}
			if def.SignatureType == "" || def.SignatureTypeStatus == "" {
				t.Fatalf("no handshake signature type: %+v", def)
			}
		})
	}
}

// A target that asks for a client certificate gets the configured one in
// the probe; the probe still sends no data (DVT-SRS-165).
//
// Verifies: DVT-SRS-165
func TestPQProbeMutualTLS(t *testing.T) {
	k := newPQPKI(t)
	p, log := k.goPeer(t, "p384", []tls.CurveID{tls.X25519MLKEM768}, true)
	r := runPQReal(t, "pq-preferred", "", peerTarget(p, k.target(p.Port, true)))
	s := r.Steps[0]
	if !s.Verdict.Passed() || len(log.list()) == 0 {
		t.Fatalf("verdict %s: %v, peer logged %v", s.Verdict, failedAssertions(s), log.list())
	}
	for _, x := range s.Evidence.Exchanges {
		if x.Probe != nil && !x.Probe.ClientCertSent {
			t.Errorf("probe %s did not present the configured client certificate", x.Probe.Offer)
		}
	}
	n := 0
	for _, c := range p.Conns() {
		if c.Handshake == "" {
			n++
			if !c.ClientCert || c.RQ != nil || len(c.PDUs) > 0 {
				t.Errorf("connection: %+v", c)
			}
		}
	}
	if n == 0 {
		t.Fatal("no completed handshake recorded by the peer")
	}
}

// sServer is an OpenSSL 3.5 s_server peer with -trace, so the group it
// put in each ServerHello can be read from its own output.
type sServer struct {
	port int
	cmd  *exec.Cmd
	in   io.WriteCloser
	mu   sync.Mutex
	out  strings.Builder
}

func startSServer(t *testing.T, leaf *fakepeer.Leaf, extra ...string) *sServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	args := append([]string{"s_server", "-accept", "127.0.0.1:" + strconv.Itoa(port), "-cert", leaf.CertFile, "-key", leaf.KeyFile, "-trace"}, extra...)
	s := &sServer{port: port, cmd: exec.Command("/usr/bin/openssl", args...)} // #nosec G204 -- test peer, fixed arguments
	if s.in, err = s.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	pr, pw := io.Pipe()
	s.cmd.Stdout, s.cmd.Stderr = pw, pw
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		once := sync.Once{}
		for sc.Scan() {
			s.mu.Lock()
			s.out.WriteString(sc.Text() + "\n")
			s.mu.Unlock()
			if sc.Text() == "ACCEPT" {
				once.Do(func() { close(ready) })
			}
		}
	}()
	t.Cleanup(func() { _ = s.in.Close(); _ = s.cmd.Process.Kill(); _ = s.cmd.Wait(); _ = pw.Close() })
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("s_server did not start")
	}
	return s
}

var reServerHelloGroup = regexp.MustCompile(`(?m)^\s+NamedGroup: .*\((\d+)\)$`)

// codePoints are the TLS group code points (IANA) s_server -trace prints.
var codePoints = map[string]string{"514": "MLKEM1024", "4588": "X25519MLKEM768", "4587": "SecP256r1MLKEM768", "4589": "SecP384r1MLKEM1024",
	"29": "x25519", "23": "secp256r1", "24": "secp384r1", "25": "secp521r1", "30": "x448", "256": "ffdhe2048", "257": "ffdhe3072",
	"26": "brainpoolP256r1", "31": "brainpoolP256r1", "32": "brainpoolP384r1", "33": "brainpoolP512r1"}

// groups returns the group of the last ServerHello of every connection
// the server finished, in order.
func (s *sServer) groups() []string {
	time.Sleep(300 * time.Millisecond)
	s.mu.Lock()
	text := s.out.String()
	s.mu.Unlock()
	var out []string
	for _, conn := range strings.Split(text, "CONNECTION CLOSED") {
		i := strings.LastIndex(conn, "ServerHello")
		if i < 0 {
			continue
		}
		rest := conn[i:]
		if j := strings.Index(rest, "Sent TLS Record"); j > 0 {
			rest = rest[:j]
		}
		if m := reServerHelloGroup.FindStringSubmatch(rest); m != nil {
			out = append(out, codePoints[m[1]])
		} else if m := reServerKeyExchangeCurve.FindStringSubmatch(conn[strings.Index(conn, "ServerHello,"):]); m != nil {
			// TLS 1.2: the group is in the ServerKeyExchange, after the
			// ServerHello and before the ServerHelloDone that LastIndex found
			out = append(out, codePoints[m[1]])
		}
	}
	return out
}

// reServerKeyExchangeCurve is the TLS 1.2 ECDHE group s_server -trace
// prints in its ServerKeyExchange ("named_curve: ecdh_x25519 (29)").
var reServerKeyExchangeCurve = regexp.MustCompile(`(?m)^\s+named_curve: .*\((\d+)\)$`)

// OpenSSL 3.5 s_server peers: default, hybrid-only, SecP384r1MLKEM1024
// only, and one that refuses every offer.
//
// Verifies: DVT-SRS-165, DVT-SRS-168, DVT-SRS-174, DVT-SRS-189
func TestPQProbeOpenSSLPeers(t *testing.T) {
	k := newPQPKI(t)
	for _, tc := range []struct {
		name  string
		args  []string
		level string
		pass  bool
		want  string // probe outcomes
	}{
		{"default 3.5", nil, "pq-required", false, "default=completed:X25519MLKEM768 classical=completed:x25519 pq=completed:X25519MLKEM768 cnsa=refused: tls12=completed:x25519"},
		{"default 3.5", nil, "pq-preferred", true, ""},
		{"hybrid-only", []string{"-groups", "X25519MLKEM768:SecP384r1MLKEM1024"}, "pq-required", true,
			"default=completed:X25519MLKEM768 classical=refused: pq=completed:X25519MLKEM768 cnsa=completed:SecP384r1MLKEM1024 tls12=refused: classical-keys=refused: classical-keys-2=refused: classical-keys-3=refused: classical-keys-4=refused: pq=completed:X25519MLKEM768"},
		// accepts a classical group that the classical offer does not name
		{"hybrid and x448", []string{"-groups", "X25519MLKEM768:SecP384r1MLKEM1024:X448"}, "pq-required", false,
			"default=completed:X25519MLKEM768 classical=refused: pq=completed:X25519MLKEM768 cnsa=completed:SecP384r1MLKEM1024 tls12=completed:x448 classical-keys=completed:x448 pq=completed:X25519MLKEM768"},
		{"hybrid and x448", []string{"-groups", "X25519MLKEM768:SecP384r1MLKEM1024:X448"}, "cnsa", false, ""},
		{"hybrid and ffdhe3072", []string{"-groups", "X25519MLKEM768:SecP384r1MLKEM1024:ffdhe3072"}, "pq-required", false, ""},
		// brainpool, outside RFC 8446 (RFC 8734), on TLS 1.3 only
		{"hybrid and brainpoolP256r1", []string{"-tls1_3", "-groups", "X25519MLKEM768:SecP384r1MLKEM1024:brainpoolP256r1tls13"}, "pq-required", false,
			"default=completed:X25519MLKEM768 classical=refused: pq=completed:X25519MLKEM768 cnsa=completed:SecP384r1MLKEM1024 tls12=refused: classical-keys=refused: classical-keys-2=refused: classical-keys-3=completed:brainpoolP256r1 pq=completed:X25519MLKEM768"},
		{"hybrid and brainpoolP384r1", []string{"-tls1_3", "-groups", "X25519MLKEM768:SecP384r1MLKEM1024:brainpoolP384r1tls13"}, "cnsa", false, ""},
		{"hybrid and brainpoolP512r1", []string{"-tls1_3", "-groups", "X25519MLKEM768:SecP384r1MLKEM1024:brainpoolP512r1tls13"}, "pq-required", false, ""},
		// brainpool on TLS 1.2 only
		{"hybrid, brainpoolP256r1 on TLS 1.2", []string{"-groups", "X25519MLKEM768:SecP384r1MLKEM1024:brainpoolP256r1"}, "pq-required", false,
			"default=completed:X25519MLKEM768 classical=refused: pq=completed:X25519MLKEM768 cnsa=completed:SecP384r1MLKEM1024 tls12=completed:brainpoolP256r1 classical-keys=refused: classical-keys-2=refused: classical-keys-3=refused: classical-keys-4=refused: pq=completed:X25519MLKEM768"},
		{"cnsa", []string{"-groups", "SecP384r1MLKEM1024"}, "cnsa", true,
			"default=refused: classical=refused: pq=completed:SecP384r1MLKEM1024 cnsa=completed:SecP384r1MLKEM1024 tls12=refused: classical-keys=refused: classical-keys-2=refused: classical-keys-3=refused: classical-keys-4=refused: pq=completed:SecP384r1MLKEM1024"},
		{"refuses everything", []string{"-groups", "ffdhe8192"}, "pq-required", false,
			"default=refused: classical=refused: pq=refused: cnsa=refused: tls12=refused:"},
	} {
		t.Run(tc.name+"/"+tc.level, func(t *testing.T) {
			s := startSServer(t, k.leafs["p384"], tc.args...)
			tg := &store.Target{Name: "t", Class: store.Lab, Host: "127.0.0.1", Port: s.port, CalledAET: "SSERVER", CallingAET: "LIBREDVT",
				TLS: k.target(s.port, false)}
			if err := tg.Normalize(); err != nil {
				t.Fatal(err)
			}
			r := runPQReal(t, tc.level, "", tg)
			st := r.Steps[0]
			if st.Verdict.Passed() != tc.pass {
				t.Fatalf("verdict %s: %v (%s)", st.Verdict, failedAssertions(st), probeOutcomes(st))
			}
			if tc.want != "" && probeOutcomes(st) != tc.want {
				t.Fatalf("probes %s, want %s", probeOutcomes(st), tc.want)
			}
			got := probedGroups(st)
			if r.IdentityProbe != nil && r.IdentityProbe.Probe != nil {
				got = append(got, r.IdentityProbe.Probe.Group)
			}
			logged := s.groups()
			if strings.Join(got, ",") != strings.Join(logged, ",") {
				t.Fatalf("probe groups %v, s_server logged %v", got, logged)
			}
			t.Logf("probe groups %v = s_server ServerHello log %v", got, logged)
			if tc.name == "refuses everything" {
				if !strings.Contains(strings.Join(failedAssertions(st), "\n"), "refused, not credited") {
					t.Fatalf("refusal credited without a completed pq probe: %v", failedAssertions(st))
				}
			}
		})
	}
}

// Every curve of the `tls12` offer is recognised in a real session.
//
// Verifies: DVT-SRS-166, DVT-SRS-189
func TestPQProbeTLS12Curves(t *testing.T) {
	k := newPQPKI(t)
	for _, g := range strings.Split(engine.OfferGroups[engine.OfferTLS12], ":") {
		s := startSServer(t, k.leafs["p384"], "-tls1_2", "-groups", g)
		tg := &store.Target{Name: "t", Class: store.Lab, Host: "127.0.0.1", Port: s.port, CalledAET: "SSERVER", CallingAET: "LIBREDVT", TLS: k.target(s.port, false)}
		if err := tg.Normalize(); err != nil {
			t.Fatal(err)
		}
		if got := probeOutcomes(runPQReal(t, plan.LevelCompatible, "", tg).Steps[0]); !strings.HasSuffix(got, " tls12=completed:"+g) {
			t.Errorf("%s: %s", g, got)
		}
	}
}

// keyShareGroups are the groups a TLS 1.3 ClientHello record sends a key
// share for.
func keyShareGroups(h []byte) map[uint16]bool {
	u16 := func(p int) int { return int(binary.BigEndian.Uint16(h[p:])) }
	p := 5 + 4 + 2 + 32
	p += 1 + int(h[p])
	p += 2 + u16(p)
	p += 1 + int(h[p])
	out := map[uint16]bool{}
	for p += 2; p+4 <= len(h); p += 4 + u16(p+2) {
		if u16(p) != 51 {
			continue
		}
		for q := p + 6; q < p+4+u16(p+2); q += 4 + u16(q+2) {
			out[uint16(u16(q))] = true
		}
	}
	return out
}

// keyShareFront is a made-up faulty server: it answers a ClientHello without
// a key share for the hybrid or the classical group with alert 40, where a
// correct server asks for one, and passes every other on to port.
func keyShareFront(t *testing.T, port int, group uint16) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				h := make([]byte, 5)
				if _, err := io.ReadFull(c, h); err != nil {
					return
				}
				h = append(h, make([]byte, binary.BigEndian.Uint16(h[3:]))...)
				if _, err := io.ReadFull(c, h[5:]); err != nil {
					return
				}
				if g := keyShareGroups(h); !g[0x11EC] && !g[group] {
					_, _ = c.Write([]byte{21, 3, 3, 0, 2, 2, 40})
					return
				}
				u, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port))
				if err != nil {
					return
				}
				defer u.Close()
				_, _ = u.Write(h)
				go func() { _, _ = io.Copy(u, c); _ = u.(*net.TCPConn).CloseWrite() }()
				_, _ = io.Copy(c, u)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// A server that accepts a classical group only when the client starts with
// its key share fails, whichever group it is.
//
// Verifies: DVT-SRS-174
func TestPQProbeNeedsKeyShare(t *testing.T) {
	k := newPQPKI(t)
	for name, group := range map[string]uint16{"secp256r1": 23, "secp384r1": 24, "secp521r1": 25, "x448": 30,
		"ffdhe2048": 256, "ffdhe3072": 257, "ffdhe4096": 258, "ffdhe6144": 259, "ffdhe8192": 260,
		"brainpoolP256r1": 31, "brainpoolP384r1": 32, "brainpoolP512r1": 33} {
		arg := name
		if strings.HasPrefix(name, "brainpool") {
			arg += "tls13"
		}
		s := startSServer(t, k.leafs["p384"], "-tls1_3", "-groups", "X25519MLKEM768:"+arg)
		port := keyShareFront(t, s.port, group)
		tg := &store.Target{Name: "t", Class: store.Lab, Host: "127.0.0.1", Port: port, CalledAET: "FAULTY", CallingAET: "LIBREDVT", TLS: k.target(port, false)}
		if err := tg.Normalize(); err != nil {
			t.Fatal(err)
		}
		st := runPQReal(t, plan.LevelPQRequired, "", tg).Steps[0]
		if got := probeOutcomes(st); st.Verdict.Passed() || !strings.Contains(got, "=completed:"+name+" pq=completed:X25519MLKEM768") || !strings.Contains(strings.Join(failedAssertions(st), "\n"), "offer was accepted: TLSv1.3, group "+name) {
			t.Errorf("%s: %s, %s, %v", name, st.Verdict, got, failedAssertions(st))
		}
	}
}

// A DICOMweb target is probed at its https port with no HTTP request and
// no Authorization header (DVT-SRS-165).
//
// Verifies: DVT-SRS-165
func TestPQProbeDICOMweb(t *testing.T) {
	k := newPQPKI(t)
	log := &curveLog{}
	cfg := &tls.Config{Certificates: []tls.Certificate{k.leafs["p384"].TLS}, MinVersion: tls.VersionTLS12,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}, VerifyConnection: log.add}
	w := startWeb(t, cfg, fakepeer.WebScript{})
	tg := webTargetFor(t, w.URL, "secret-token-for-the-pq-probe", &store.TLS{CAFile: k.pki.Root.File, Revocation: store.RevOff})
	r := runPQReal(t, "pq-required", "no-flagged", tg)
	s := r.Steps[0]
	if !s.Verdict.Passed() {
		t.Fatalf("verdict %s: %v (%s)", s.Verdict, failedAssertions(s), probeOutcomes(s))
	}
	got := append(probedGroups(s), r.IdentityProbe.Probe.Group)
	if strings.Join(got, ",") != strings.Join(log.list(), ",") {
		t.Fatalf("probe groups %v, peer logged %v", got, log.list())
	}
	t.Logf("probe groups %v = Go DICOMweb peer CurveID log %v; HTTP requests received: %d", got, log.list(), len(w.Requests()))
	if n := len(w.Requests()); n != 0 {
		t.Fatalf("the DICOMweb peer received %d HTTP request(s) from probes: %+v", n, w.Requests())
	}
	if strings.Contains(fmt.Sprint(s.Details), "secret-token-for-the-pq-probe") {
		t.Fatal("the token reached the probe's worker output")
	}
}

// probeByOffer returns the probe of one offer in a tls_pq step.
func probeByOffer(s result.Step, offer string) *result.ProbeInfo {
	for _, x := range s.Evidence.Exchanges {
		if x.Probe != nil && x.Probe.Offer == offer {
			return x.Probe
		}
	}
	return nil
}

// The `cnsa` level against real peers (LS-DVT-PQC-GAP-001 G1, G7): a Go
// peer, which picks AES-128 when the client offers it, is held to AES-256
// by the offer; a peer that allows only AES-128 fails; a peer that allows
// only ML-KEM-1024 passes. Groups equal the peers' own logs.
//
// Verifies: DVT-SRS-168, DVT-SRS-186
func TestPQCNSAPeers(t *testing.T) {
	k := newPQPKI(t)
	t.Run("Go SecP384r1MLKEM1024 peer", func(t *testing.T) {
		p, log := k.goPeer(t, "p384", []tls.CurveID{tls.SecP384r1MLKEM1024}, false)
		r := runPQReal(t, "cnsa", "cnsa", peerTarget(p, k.target(p.Port, false)))
		s := r.Steps[0]
		c := probeByOffer(s, engine.OfferCNSA)
		if !s.Verdict.Passed() || c == nil || c.Cipher != engine.CNSACipher || c.Ciphersuites != engine.CNSACipher {
			t.Fatalf("verdict %s %v; cnsa probe %+v", s.Verdict, failedAssertions(s), c)
		}
		if g := strings.Join(probedGroups(s), ","); !strings.Contains(strings.Join(log.list(), ","), g) {
			t.Fatalf("probe groups %s not in the Go peer log %v", g, log.list())
		}
		t.Logf("cnsa probe: %s, %s (Go peer log %v)", c.Group, c.Cipher, log.list())
	})
	for _, tc := range []struct {
		name  string
		args  []string
		pass  bool
		group string // of the cnsa probe
		why   string
	}{
		{"AES-128 only", []string{"-groups", "SecP384r1MLKEM1024", "-ciphersuites", "TLS_AES_128_GCM_SHA256"}, false, "", "tls_pq.cnsa_group: refused"},
		{"ML-KEM-1024 only", []string{"-groups", "MLKEM1024"}, true, "MLKEM1024", ""},
		{"ML-KEM-768 only", []string{"-groups", "MLKEM768"}, false, "", "tls_pq.cnsa_group: refused"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := startSServer(t, k.leafs["p384"], tc.args...)
			tg := &store.Target{Name: "t", Class: store.Lab, Host: "127.0.0.1", Port: srv.port, CalledAET: "SSERVER", CallingAET: "LIBREDVT",
				TLS: k.target(srv.port, false)}
			if err := tg.Normalize(); err != nil {
				t.Fatal(err)
			}
			r := runPQReal(t, "cnsa", "", tg)
			s := r.Steps[0]
			if s.Verdict.Passed() != tc.pass {
				t.Fatalf("verdict %s: %v (%s)", s.Verdict, failedAssertions(s), probeOutcomes(s))
			}
			if tc.why != "" && !strings.Contains(strings.Join(failedAssertions(s), "\n"), tc.why) {
				t.Fatalf("want %q in %v", tc.why, failedAssertions(s))
			}
			if c := probeByOffer(s, engine.OfferCNSA); tc.group != "" && (c == nil || c.Group != tc.group || c.Cipher != engine.CNSACipher) {
				t.Fatalf("cnsa probe %+v, want %s with %s", c, tc.group, engine.CNSACipher)
			}
			got := probedGroups(s)
			if r.IdentityProbe != nil && r.IdentityProbe.Probe != nil {
				got = append(got, r.IdentityProbe.Probe.Group)
			}
			if logged := srv.groups(); strings.Join(got, ",") != strings.Join(logged, ",") {
				t.Fatalf("probe groups %v, s_server logged %v", got, logged)
			}
			t.Logf("probes %s", probeOutcomes(s))
		})
	}
}

// mldsaChain makes an ML-DSA CA and leaf (for 127.0.0.1) with the image's
// OpenSSL; Go cannot make ML-DSA keys.
func mldsaChain(t *testing.T, caAlg, leafAlg string) (caFile string, leaf *fakepeer.Leaf) {
	t.Helper()
	d := t.TempDir()
	run := func(args ...string) {
		if out, err := exec.Command("/usr/bin/openssl", args...).CombinedOutput(); err != nil { // #nosec G204 -- test fixture, fixed arguments
			t.Fatalf("openssl %v: %v\n%s", args, err, out)
		}
	}
	p := func(n string) string { return d + "/" + n }
	run("req", "-x509", "-newkey", caAlg, "-keyout", p("ca.key"), "-out", p("ca.pem"), "-nodes", "-days", "2",
		"-subj", "/O=TEST LibreDVT/CN=TEST "+caAlg+" CA", "-addext", "basicConstraints=critical,CA:true", "-addext", "keyUsage=critical,keyCertSign,cRLSign")
	run("req", "-newkey", leafAlg, "-keyout", p("leaf.key"), "-out", p("leaf.csr"), "-nodes", "-subj", "/O=TEST LibreDVT/CN=peer")
	if err := os.WriteFile(p("ext"), []byte("subjectAltName=IP:127.0.0.1\nbasicConstraints=critical,CA:false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("x509", "-req", "-in", p("leaf.csr"), "-CA", p("ca.pem"), "-CAkey", p("ca.key"), "-set_serial", "7", "-days", "2", "-extfile", p("ext"), "-out", p("leaf.pem"))
	return p("ca.pem"), &fakepeer.Leaf{CertFile: p("leaf.pem"), KeyFile: p("leaf.key")}
}

// ML-DSA certificates from a real OpenSSL 3.5 peer are recognised (not
// "unrecognised"), ML-DSA-87 throughout meets `certificates: cnsa`, an
// ML-DSA-65 signature does not, and authentication is post-quantum
// (LS-DVT-PQC-GAP-001 G3, G4).
//
// Verifies: DVT-SRS-167, DVT-SRS-187, DVT-SRS-188
func TestPQMLDSAPeers(t *testing.T) {
	for _, tc := range []struct {
		caAlg, certs string
		pass         bool
		why          string
	}{
		{"mldsa87", "cnsa", true, ""},
		{"mldsa65", "no-flagged", true, ""},
		{"mldsa65", "cnsa", false, "tls_pq.certificate_cnsa"},
	} {
		t.Run(tc.caAlg+"/"+tc.certs, func(t *testing.T) {
			ca, leaf := mldsaChain(t, tc.caAlg, "mldsa87")
			srv := startSServer(t, leaf, "-groups", "SecP384r1MLKEM1024")
			tg := &store.Target{Name: "t", Class: store.Lab, Host: "127.0.0.1", Port: srv.port, CalledAET: "SSERVER", CallingAET: "LIBREDVT",
				TLS: &store.TLS{MinVersion: "1.2", CAFile: ca, MoveClientCert: "required", Revocation: store.RevOff}}
			if err := tg.Normalize(); err != nil {
				t.Fatal(err)
			}
			r := runPQReal(t, "cnsa", tc.certs, tg)
			s := r.Steps[0]
			if s.Verdict.Passed() != tc.pass {
				t.Fatalf("verdict %s: %v (%s)", s.Verdict, failedAssertions(s), probeOutcomes(s))
			}
			if tc.why != "" && !strings.Contains(strings.Join(failedAssertions(s), "\n"), tc.why) {
				t.Fatalf("want %q in %v", tc.why, failedAssertions(s))
			}
			c := probeByOffer(s, engine.OfferCNSA)
			if c == nil || len(c.Certificates) == 0 || c.SignatureType != "mldsa87" || c.Authentication != engine.AuthPQ {
				t.Fatalf("cnsa probe %+v", c)
			}
			l := c.Certificates[0]
			if l.Key != "ML-DSA-87" || l.Signature != map[string]string{"mldsa87": "ML-DSA-87", "mldsa65": "ML-DSA-65"}[tc.caAlg] ||
				l.Status != engine.AlgOK || l.AuthClass != engine.AuthPQ {
				t.Fatalf("leaf %+v", l)
			}
			t.Logf("cnsa probe: %s %s, signature type %s, leaf %s/%s, authentication %s", c.Group, c.Cipher, c.SignatureType, l.Key, l.Signature, c.Authentication)
		})
	}
}
