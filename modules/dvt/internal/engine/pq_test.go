package engine

import (
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// fixture loads a recorded real s_client run (testdata/sclient/README.md).
func fixture(t *testing.T, name string) PQProbeResult {
	t.Helper()
	read := func(ext string) string {
		b, err := os.ReadFile(filepath.Join("testdata", "sclient", name+ext))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	code, err := strconv.Atoi(strings.TrimSpace(read(".exit")))
	if err != nil {
		t.Fatal(err)
	}
	r := PQProbeResult{Stdout: read(".out"), Stderr: read(".err"), Exit: &code}
	// The client-certificate cases also hold what ended the connection.
	if b, err := os.ReadFile(filepath.Join("testdata", "sclient", name+".end")); err == nil {
		if err := json.Unmarshal(b, &r); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// Verifies: DVT-SRS-166
func TestParseSClientRecordedOutput(t *testing.T) {
	for _, tc := range []struct {
		name, outcome, group, class, source, version, kind string
		alert                                              int
	}{
		{"hybrid-default", ProbeCompleted, "X25519MLKEM768", ClassPQHybrid, "Negotiated TLS1.3 group", "TLSv1.3", "", 0},
		{"hybrid-pq-offer", ProbeCompleted, "X25519MLKEM768", ClassPQHybrid, "Negotiated TLS1.3 group", "TLSv1.3", "", 0},
		{"noninteractive-hybrid", ProbeCompleted, "X25519MLKEM768", ClassPQHybrid, "Negotiated TLS1.3 group", "TLSv1.3", "", 0},
		{"cnsa-with-tickets", ProbeCompleted, "SecP384r1MLKEM1024", ClassPQHybrid, "Negotiated TLS1.3 group", "TLSv1.3", "", 0},
		{"classical-x25519-tls13", ProbeCompleted, "x25519", ClassClassical, "Peer Temp Key", "TLSv1.3", "", 0},
		{"classical-x25519-tls12", ProbeCompleted, "x25519", ClassClassical, "Peer Temp Key", "TLSv1.2", "", 0},
		{"classical-p384", ProbeCompleted, "secp384r1", ClassClassical, "Peer Temp Key", "TLSv1.3", "", 0},
		{"classical-ffdhe2048", ProbeCompleted, "ffdhe2048", ClassClassical, "Peer Temp Key", "TLSv1.3", "", 0},
		{"refused-alert40", ProbeRefused, "", "", "", "TLSv1.3", "", 40},
		{"noninteractive-refused", ProbeRefused, "", "", "", "TLSv1.3", "", 40},
		{"cnsa-refused-by-default-server", ProbeRefused, "", "", "", "TLSv1.3", "", 40},
		// The `New,` line names the cipher's version; the protocol line counts.
		{"classical-x25519-tls12-cbc", ProbeCompleted, "x25519", ClassClassical, "Peer Temp Key", "TLSv1.2", "", 0},
		{"classical-rsa-key-transport-tls12", ProbeCompleted, "RSA", ClassClassical, "cipher suite (RSA key transport, no ephemeral key)", "TLSv1.2", "", 0},
		// Verification failed: s_client still prints a group, which must not be used.
		{"verify-failed-group-shown", ProbeProblem, "", "", "", "TLSv1.3", result.ProblemTLS, 0},
		{"hostname-mismatch", ProbeProblem, "", "", "", "TLSv1.3", result.ProblemTLS, 0},
		{"connect-refused", ProbeProblem, "", "", "", "", result.ProblemConnectionClosed, 0},
	} {
		o, err := ParseSClient(fixture(t, tc.name))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if o.Outcome != tc.outcome || o.Group != tc.group || o.GroupClass != tc.class || o.GroupSource != tc.source ||
			o.Version != tc.version || o.ProblemKind != tc.kind || o.Alert != tc.alert {
			t.Errorf("%s: got outcome %q group %q class %q source %q version %q kind %q alert %d", tc.name,
				o.Outcome, o.Group, o.GroupClass, o.GroupSource, o.Version, o.ProblemKind, o.Alert)
		}
		if tc.outcome == ProbeCompleted && (len(o.Chain) != 1 || (o.PeerSigType == "" && o.Group != "RSA")) {
			t.Errorf("%s: chain %d, signature type %q", tc.name, len(o.Chain), o.PeerSigType)
		}
	}
}

// Anything that is not a known format, is missing, or contradicts itself
// is an engine error, never a pass (DVT-SRS-166).
//
// Verifies: DVT-SRS-166
func TestParseSClientEngineErrors(t *testing.T) {
	ok := fixture(t, "hybrid-default")
	edit := func(old, new string) PQProbeResult {
		r := ok
		if !strings.Contains(r.Stdout, old) {
			t.Fatalf("fixture lacks %q", old)
		}
		r.Stdout = strings.Replace(r.Stdout, old, new, 1)
		return r
	}
	add := func(line string) PQProbeResult { r := ok; r.Stdout += line + "\n"; return r }
	one := 1
	for name, r := range map[string]PQProbeResult{
		"unknown group name":        edit("group: X25519MLKEM768", "group: X25519MLKEM2048"),
		"group name by substring":   edit("group: X25519MLKEM768", "group: X25519MLKEM768x"),
		"unknown group line format": edit("Negotiated TLS1.3 group: X25519MLKEM768", "Negotiated TLS 1.3 group: X25519MLKEM768"),
		"unknown group line next to a temp key": func() PQProbeResult {
			r := fixture(t, "classical-x25519-tls13")
			r.Stdout += "Negotiated TLS1.3 group : X25519MLKEM768\n"
			return r
		}(),
		"missing group line":        edit("Negotiated TLS1.3 group: X25519MLKEM768\n", ""),
		"contradicting group lines": add("Negotiated TLS1.3 group: x25519"),
		"group and temp key":        add("Peer Temp Key: X25519, 253 bits"),
		"OpenSSL 3.0 temp key line": edit("Negotiated TLS1.3 group: X25519MLKEM768", "Server Temp Key: X25519, 253 bits"),
		"temp key with wrong bits":  edit("Negotiated TLS1.3 group: X25519MLKEM768", "Peer Temp Key: X25519, 256 bits"),
		"temp key unknown curve":    edit("Negotiated TLS1.3 group: X25519MLKEM768", "Peer Temp Key: ECDH, secp192r1, 192 bits"),
		"temp key wrong curve bits": edit("Negotiated TLS1.3 group: X25519MLKEM768", "Peer Temp Key: ECDH, sect283k1, 283 bits"),
		"NULL group with exit 0":    edit("group: X25519MLKEM768", "group: <NULL>"),
		"contradicting session":     add("New, TLSv1.2, Cipher is ECDHE-ECDSA-AES256-GCM-SHA384"),
		"session line format":       edit("New, TLSv1.3, Cipher is", "New, TLSv1.3, cipher is"),
		"no session":                edit("New, TLSv1.3, Cipher is TLS_AES_256_GCM_SHA384\n", ""),
		"no protocol line":          edit("Protocol: TLSv1.3\n", ""),
		"contradicting protocol":    add("Protocol: TLSv1.2"),
		"TLS 1.1 session":           edit("Protocol: TLSv1.3", "Protocol: TLSv1.1"),
		"TLS 1.3 without a group": func() PQProbeResult {
			r := fixture(t, "classical-rsa-key-transport-tls12")
			r.Stdout = strings.Replace(r.Stdout, "Protocol: TLSv1.2", "Protocol: TLSv1.3", 1)
			return r
		}(),
		"TLS 1.2 ECDHE suite without a temp key": func() PQProbeResult {
			r := fixture(t, "classical-x25519-tls12-cbc")
			r.Stdout = strings.Replace(r.Stdout, "Peer Temp Key: X25519, 253 bits\n", "", 1)
			return r
		}(),
		"exit 0 verify not ok":       edit("Verify return code: 0 (ok)", "Verify return code: 18 (self-signed certificate)"),
		"exit 0 no verify line":      edit("Verify return code: 0 (ok)\n", ""),
		"exit 0 without certificate": edit("-----BEGIN CERTIFICATE-----", "-----BEGIN NOTHING-----"),
		"truncated":                  func() PQProbeResult { r := ok; r.Truncated = true; return r }(),
		"did not run":                func() PQProbeResult { r := ok; r.Exit = nil; return r }(),
		"exit 1 nothing recognised":  {Stdout: "", Stderr: "something else\n", Exit: &one},
		"two alerts": func() PQProbeResult {
			r := fixture(t, "refused-alert40")
			r.Stderr += "x:SSL alert number 70\n"
			return r
		}(),
	} {
		if o, err := ParseSClient(r); err == nil {
			t.Errorf("%s: accepted as %+v", name, o.Outcome)
		}
	}
	// A timeout is a problem, not an engine error and not a refusal.
	r := ok
	r.TimedOut = true
	if o, err := ParseSClient(r); err != nil || o.Outcome != ProbeProblem || o.ProblemKind != result.ProblemTimeout {
		t.Errorf("timeout: %+v, %v", o, err)
	}
	// Another alert than 40 is a TLS problem, never a refusal.
	r = fixture(t, "refused-alert40")
	r.Stderr = strings.Replace(r.Stderr, "SSL alert number 40", "SSL alert number 116", 1)
	if o, err := ParseSClient(r); err != nil || o.Outcome != ProbeProblem || o.Alert != 116 {
		t.Errorf("alert 116: %+v, %v", o, err)
	}
}

// The class table is exact (DVT-SRS-166): classical names are never
// post-quantum and unknown names have no class.
//
// Verifies: DVT-SRS-166, DVT-SRS-186
func TestGroupClassTable(t *testing.T) {
	for g, want := range map[string]string{
		"X25519MLKEM768": ClassPQHybrid, "SecP256r1MLKEM768": ClassPQHybrid, "SecP384r1MLKEM1024": ClassPQHybrid,
		"MLKEM512": ClassPQ, "MLKEM768": ClassPQ, "MLKEM1024": ClassPQ,
		"x25519": ClassClassical, "secp256r1": ClassClassical, "secp384r1": ClassClassical, "ffdhe2048": ClassClassical,
	} {
		if c, ok := GroupClass(g); !ok || c != want {
			t.Errorf("%s: %q %v, want %q", g, c, ok, want)
		}
	}
	for _, g := range []string{"X25519", "X25519MLKEM", "MLKEM", "x25519mlkem768", "P-256", "", "<NULL>"} {
		if c, ok := GroupClass(g); ok {
			t.Errorf("%q has class %q", g, c)
		}
	}
	// Every group an offer sends is in the table, and the offers hold only
	// the groups their definition names (SRS §12).
	want := map[string]string{OfferClassical: ClassClassical, OfferClassicalKeys: ClassClassical, OfferClassicalKeys2: ClassClassical, OfferClassicalKeys3: ClassClassical, OfferClassicalKeys4: ClassClassical, OfferTLS12: ClassClassical, OfferPQ: ClassPQHybrid}
	for off, spec := range OfferGroups {
		for _, g := range strings.FieldsFunc(spec, func(r rune) bool { return r == ':' || r == '/' }) {
			c, ok := GroupClass(strings.TrimPrefix(g, "*"))
			if !ok {
				t.Errorf("offer %s: group %s not in the table", off, g)
			}
			if w, ok := want[off]; ok && c != w {
				t.Errorf("offer %s: group %s is %s", off, g, c)
			}
		}
	}
	// `cnsa` holds exactly the CNSA 2.0 groups, hybrid first (DVT-SRS-186).
	if OfferGroups[OfferCNSA] != "SecP384r1MLKEM1024:MLKEM1024" || !CNSAGroup("SecP384r1MLKEM1024") || !CNSAGroup("MLKEM1024") ||
		CNSAGroup("X25519MLKEM768") || CNSAGroup("MLKEM768") || CNSAGroup("secp384r1") {
		t.Errorf("cnsa offer %q or CNSA group table wrong", OfferGroups[OfferCNSA])
	}
	if OfferCiphersuites[OfferCNSA] != "TLS_AES_256_GCM_SHA384" || len(OfferCiphersuites) != 1 {
		t.Errorf("offer cipher suites %v", OfferCiphersuites)
	}
	if !strings.HasPrefix(OfferGroups[OfferDefault], "*X25519MLKEM768/") {
		t.Error("default offer does not start with the hybrid group")
	}
}

// Verifies: DVT-SRS-160
func TestCheckOpenSSL(t *testing.T) {
	groups := "secp256r1:secp384r1:secp521r1:x25519:x448:brainpoolP256r1tls13:brainpoolP384r1tls13:brainpoolP512r1tls13:ffdhe2048:ffdhe3072:ffdhe4096:ffdhe6144:ffdhe8192:MLKEM512:MLKEM768:MLKEM1024:SecP256r1MLKEM768:X25519MLKEM768:SecP384r1MLKEM1024"
	groups12 := "sect163k1:sect233k1:sect233r1:sect239k1:sect283k1:sect283r1:sect409k1:sect409r1:sect571k1:sect571r1:secp224k1:secp224r1:secp256k1:secp256r1:secp384r1:secp521r1:brainpoolP256r1:brainpoolP384r1:brainpoolP512r1:x25519:x448"
	good := map[string]string{
		"openssl-library":      "OpenSSL 3.5.10 1 Dec 2026",
		"openssl-tool":         "OpenSSL 3.5.10 1 Dec 2026 (Library: OpenSSL 3.5.10 1 Dec 2026)",
		"openssl-tls-groups":   groups,
		"openssl-tls12-groups": groups12,
	}
	if err := CheckOpenSSL(good, append(ConfirmOffers, Offers...)...); err != nil {
		t.Fatalf("0.3 image versions refused: %v", err)
	}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range good {
			m[a] = b
		}
		m[k] = v
		return m
	}
	for name, v := range map[string]map[string]string{
		"OpenSSL 3.0.22 (0.2.0 image)": {"openssl-library": "OpenSSL 3.0.22 1 Jul 2026", "openssl-tool": "OpenSSL 3.0.22 1 Jul 2026 (Library: OpenSSL 3.0.22 1 Jul 2026)", "openssl-tls-groups": groups, "openssl-tls12-groups": groups12},
		"library differs from tool":    with("openssl-library", "OpenSSL 3.5.9 1 Oct 2026"),
		"tool's library differs":       with("openssl-tool", "OpenSSL 3.5.10 1 Dec 2026 (Library: OpenSSL 3.5.9 1 Oct 2026)"),
		"tool unavailable":             with("openssl-tool", "unavailable: FileNotFoundError"),
		"group missing":                with("openssl-tls-groups", strings.Replace(groups, ":SecP384r1MLKEM1024", "", 1)),
		"TLS 1.2 curve missing":        with("openssl-tls12-groups", strings.Replace(groups12, ":brainpoolP384r1", "", 1)),
		"TLS 1.2 list missing":         with("openssl-tls12-groups", ""),
		"groups unavailable":           with("openssl-tls-groups", "unavailable: exit 1"),
		"no versions":                  {},
	} {
		if err := CheckOpenSSL(v, Offers...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Verifies: DVT-SRS-167
func TestCertAlgorithms(t *testing.T) {
	p, err := fakepeer.NewPKI(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p256CA, err := p.NewCA("p256-intermediate", p.Root, fakepeer.KeyP256)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		alg, key, status string
		cnsa             bool
	}{
		{fakepeer.KeyP384, "EC P-384", AlgOK, true},
		{fakepeer.KeyRSA3072, "RSA 3072", AlgOK, true},
		{fakepeer.KeyP256, "EC P-256", AlgFlagged, false},
		{fakepeer.KeyRSA2048, "RSA 2048", AlgFlagged, false},
		{fakepeer.KeyEd25519, "Ed25519", AlgFlagged, false},
	} {
		l, err := p.Issue("leaf-"+tc.alg, fakepeer.LeafOpts{Issuer: p.Root, CN: "x", DNS: []string{"x.test"}, KeyAlg: tc.alg})
		if err != nil {
			t.Fatal(err)
		}
		c, _ := x509.ParseCertificate(l.DER)
		a := CertAlgorithms([]*x509.Certificate{c})[0]
		if a.Key != tc.key || a.Status != tc.status {
			t.Errorf("%s: key %q status %q (%v); want %q %q", tc.alg, a.Key, a.Status, a.Reasons, tc.key, tc.status)
		}
		if a.Status == AlgFlagged && len(a.Reasons) == 0 {
			t.Errorf("%s: flagged without a reason", tc.alg)
		}
		if a.Signature != "ECDSA-SHA384" {
			t.Errorf("%s: signature %q, want ECDSA-SHA384 (P-384 root)", tc.alg, a.Signature)
		}
		if a.CNSA != tc.cnsa {
			t.Errorf("%s: CNSA %v", tc.alg, a.CNSA)
		}
		if a.AuthClass != AuthClassical {
			t.Errorf("%s: authentication class %q, want classical (DVT-SRS-188)", tc.alg, a.AuthClass)
		}
	}
	// A P-384 leaf under a P-256 intermediate: the leaf is fine, the
	// intermediate is flagged, and so is any chain that contains it.
	l, err := p.Issue("under-p256", fakepeer.LeafOpts{Issuer: p256CA, CN: "x", DNS: []string{"x.test"}})
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(l.DER)
	got := CertAlgorithms([]*x509.Certificate{leaf, p256CA.Cert})
	if got[0].Status != AlgOK || got[0].Signature != "ECDSA-SHA256" || got[0].CNSA {
		t.Errorf("leaf under P-256 CA: %+v", got[0])
	}
	if got[1].Key != "EC P-256" || got[1].Status != AlgFlagged {
		t.Errorf("P-256 intermediate: %+v", got[1])
	}
	// An RSA-3072 key signed with SHA-384 meets CNSA; with SHA-256 it does not.
	rsaCA, err := p.NewCA("rsa-ca", nil, fakepeer.KeyRSA3072)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := p.Issue("rsa-leaf", fakepeer.LeafOpts{Issuer: rsaCA, CN: "x", DNS: []string{"x.test"}, KeyAlg: fakepeer.KeyRSA3072})
	rc, _ := x509.ParseCertificate(r.DER)
	if a := CertAlgorithms([]*x509.Certificate{rc})[0]; a.Status != AlgOK || a.CNSA || a.Signature != "SHA256-RSA" {
		t.Errorf("RSA-3072 leaf signed SHA256-RSA: %+v", a)
	}
}

// ML-DSA certificates made by the image's OpenSSL 3.5 (testdata/mldsa,
// evidence/v0.3-pq-fix/scripts/make-mldsa-fixtures.sh): LibreDVT names them
// by OID whether or not Go's crypto/x509 knows them (Go 1.27 does, Go 1.26
// did not); SLH-DSA stays unrecognised (LS-DVT-PQC-GAP-001 G3, G4).
//
// Verifies: DVT-SRS-167, DVT-SRS-187, DVT-SRS-188
func TestCertAlgorithmsMLDSA(t *testing.T) {
	for _, tc := range []struct {
		file, key, sig, status, auth string
		cnsa                         bool
	}{
		{"ca-mldsa65", "ML-DSA-65", "ML-DSA-65", AlgOK, AuthPQ, false},
		{"ca-mldsa87", "ML-DSA-87", "ML-DSA-87", AlgOK, AuthPQ, true},
		{"leaf-mldsa87-by-mldsa87", "ML-DSA-87", "ML-DSA-87", AlgOK, AuthPQ, true},
		{"leaf-mldsa87-by-mldsa65", "ML-DSA-87", "ML-DSA-65", AlgOK, AuthPQ, false},
		{"leaf-mldsa44-by-mldsa87", "ML-DSA-44", "ML-DSA-87", AlgOK, AuthPQ, false},
		{"leaf-p384-by-mldsa87", "EC P-384", "ML-DSA-87", AlgOK, AuthClassical, true},
		{"ca-slhdsa", "", "", AlgUnrecognised, "", false},
	} {
		b, err := os.ReadFile(filepath.Join("testdata", "mldsa", tc.file+".pem"))
		if err != nil {
			t.Fatal(err)
		}
		blk, _ := pem.Decode(b)
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		if tc.file == "ca-slhdsa" && c.PublicKeyAlgorithm != x509.UnknownPublicKeyAlgorithm {
			t.Fatalf("%s: Go now knows the SLH-DSA key algorithm (%v): revisit DVT-SRS-187", tc.file, c.PublicKeyAlgorithm)
		}
		a := CertAlgorithms([]*x509.Certificate{c})[0]
		if a.Status != tc.status || a.AuthClass != tc.auth || a.CNSA != tc.cnsa {
			t.Errorf("%s: %+v; want status %s, auth %q, CNSA %v", tc.file, a, tc.status, tc.auth, tc.cnsa)
		}
		if tc.key != "" && (a.Key != tc.key || a.Signature != tc.sig) {
			t.Errorf("%s: key %q signature %q, want %q %q", tc.file, a.Key, a.Signature, tc.key, tc.sig)
		}
		if tc.status == AlgUnrecognised && len(a.Reasons) == 0 {
			t.Errorf("%s: unrecognised without a reason", tc.file)
		}
	}
	// RFC 9881: the parameters must be absent; with any parameters, or
	// another OID, the algorithm is not ML-DSA.
	oid87 := asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 3, 19}
	if n, ok := mldsaName(pkix.AlgorithmIdentifier{Algorithm: oid87}); !ok || n != "ML-DSA-87" {
		t.Errorf("ML-DSA-87 OID: %q %v", n, ok)
	}
	if _, ok := mldsaName(pkix.AlgorithmIdentifier{Algorithm: oid87, Parameters: asn1.NullRawValue}); ok {
		t.Error("ML-DSA-87 OID with NULL parameters accepted")
	}
	if _, ok := mldsaName(pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 3, 20}}); ok {
		t.Error("unknown OID accepted as ML-DSA")
	}
}

// Verifies: DVT-SRS-188
func TestAuthSummary(t *testing.T) {
	for _, tc := range []struct {
		sig   string
		certs []string
		want  string
	}{
		{AuthPQ, []string{AuthPQ, AuthPQ}, AuthPQ},
		{AuthPQ, []string{AuthPQ, AuthClassical}, AuthClassical},
		{AuthClassical, []string{AuthPQ}, AuthClassical},
		{"", []string{AuthPQ}, ""},         // TLS 1.2: no handshake signature type
		{AuthPQ, []string{AuthPQ, ""}, ""}, // an unrecognised certificate
		{AuthPQ, nil, ""},                  // no certificate seen
		{"", []string{"", AuthClassical}, AuthClassical},
	} {
		if got := AuthSummary(tc.sig, tc.certs); got != tc.want {
			t.Errorf("AuthSummary(%q, %v) = %q, want %q", tc.sig, tc.certs, got, tc.want)
		}
	}
	for name, want := range map[string]string{"mldsa44": AuthPQ, "mldsa87": AuthPQ, "ecdsa_secp384r1_sha384": AuthClassical,
		"rsa_pss_rsae_sha256": AuthClassical, "ed25519": AuthClassical, "mldsa87x": "", "": ""} {
		if got := SigTypeClass(name); got != want {
			t.Errorf("SigTypeClass(%q) = %q, want %q", name, got, want)
		}
	}
}

// Verifies: DVT-SRS-167
func TestSigTypeStatus(t *testing.T) {
	for _, tc := range []struct {
		name, version, status string
		cnsa                  bool
	}{
		{"ecdsa_secp384r1_sha384", "TLSv1.3", AlgOK, true},
		{"ecdsa_secp256r1_sha256", "TLSv1.3", AlgFlagged, false},
		{"ecdsa_secp256r1_sha256", "TLSv1.2", AlgOK, false}, // hash-only naming in TLS 1.2
		{"rsa_pss_rsae_sha256", "TLSv1.3", AlgOK, false},
		{"rsa_pss_rsae_sha384", "TLSv1.3", AlgOK, true},
		{"ed25519", "TLSv1.3", AlgFlagged, false},
		{"mldsa87", "TLSv1.3", AlgOK, true},
		{"mldsa87x", "TLSv1.3", AlgUnrecognised, false},
		{"", "TLSv1.3", AlgUnrecognised, false},
	} {
		if s, c := SigTypeStatus(tc.name, tc.version); s != tc.status || c != tc.cnsa {
			t.Errorf("%s/%s: %s %v", tc.name, tc.version, s, c)
		}
	}
}

// PQProbe passes the offer, trust settings and client certificate as
// paths, and refuses worker output that does not belong to the request or
// still holds session state (DVT-SRS-152, -153, -165).
//
// Verifies: DVT-SRS-165, DVT-SRS-186, DVT-SRS-189
func TestPQProbeWorkerContract(t *testing.T) {
	good := `{"offer":"pq","groups":"X25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024","endpoint":"h:2762","started":"2026-12-12T23:00:00.000Z",
"duration_ms":5,"exit":0,"timed_out":false,"stdout":"x","stderr":"","truncated":false,"client_cert_sent":true,"ended_by":"probe","waited_ms":0,"ticket":true,"argv":["s_client"]}`
	tl := &TLS{CAFile: "/pki/ca.pem", ServerName: "pacs.test", ClientCert: "/pki/c.pem", ClientKey: "/pki/c.key", MinVersion: "1.3"}
	target := PQTarget{Host: "h", Port: 2762, TLS: tl, Timeout: 3 * time.Second}
	c, dir := jsonWorker(t, good)
	r, _, err := c.PQProbe(context.Background(), target, OfferPQ)
	if err != nil || r.Offer != OfferPQ {
		t.Fatalf("good output refused: %v", err)
	}
	argv, _ := os.ReadFile(filepath.Join(dir, "argv"))
	want := "pq-probe\n--host\nh\n--port\n2762\n--timeout\n3\n--offer\npq\n--groups\nX25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024\n--client-auth-wait\n5\n" +
		"--tls-min\n1.3\n--ca-file\n/pki/ca.pem\n--server-name\npacs.test\n--client-cert\n/pki/c.pem\n--client-key\n/pki/c.key\n"
	if string(argv) != want {
		t.Errorf("argv:\n%s\nwant:\n%s", argv, want)
	}
	for name, out := range map[string]string{
		"other offer":        strings.Replace(good, `"offer":"pq"`, `"offer":"cnsa"`, 1),
		"other groups":       strings.Replace(good, `SecP256r1MLKEM768:`, ``, 1),
		"other endpoint":     strings.Replace(good, `"h:2762"`, `"h:104"`, 1),
		"client cert unsent": strings.Replace(good, `"client_cert_sent":true`, `"client_cert_sent":false`, 1),
		"master key":         strings.Replace(good, `"stdout":"x"`, `"stdout":"    Master-Key: 00AA"`, 1),
		"resumption secret":  strings.Replace(good, `"stdout":"x"`, `"stdout":"    Resumption PSK: 00AA"`, 1),
		"unknown field":      strings.Replace(good, `"argv"`, `"extra":1,"argv"`, 1),
	} {
		c, _ := jsonWorker(t, out)
		if _, _, err := c.PQProbe(context.Background(), target, OfferPQ); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, _, err := c.PQProbe(context.Background(), target, "everything"); err == nil {
		t.Error("unknown offer accepted")
	}
	// The cnsa offer limits the TLS 1.3 suites, and the worker must echo
	// exactly those suites (DVT-SRS-186).
	cnsa := strings.NewReplacer(`"offer":"pq"`, `"offer":"cnsa"`,
		`"groups":"X25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024"`,
		`"groups":"SecP384r1MLKEM1024:MLKEM1024","ciphersuites":"TLS_AES_256_GCM_SHA384"`).Replace(good)
	c, dir = jsonWorker(t, cnsa)
	if _, _, err := c.PQProbe(context.Background(), target, OfferCNSA); err != nil {
		t.Fatalf("good cnsa output refused: %v", err)
	}
	argv, _ = os.ReadFile(filepath.Join(dir, "argv"))
	if !strings.Contains(string(argv), "--groups\nSecP384r1MLKEM1024:MLKEM1024\n--client-auth-wait\n5\n--ciphersuites\nTLS_AES_256_GCM_SHA384\n") {
		t.Errorf("cnsa argv lacks the cipher suites:\n%s", argv)
	}
	for name, out := range map[string]string{
		"cnsa suites not echoed": strings.Replace(cnsa, `"ciphersuites":"TLS_AES_256_GCM_SHA384"`, `"ciphersuites":""`, 1),
		"cnsa other suites":      strings.Replace(cnsa, `TLS_AES_256_GCM_SHA384`, `TLS_AES_128_GCM_SHA256`, 1),
	} {
		c, _ := jsonWorker(t, out)
		if _, _, err := c.PQProbe(context.Background(), target, OfferCNSA); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c, _ = jsonWorker(t, strings.Replace(good, `"argv"`, `"ciphersuites":"TLS_AES_256_GCM_SHA384","argv"`, 1))
	if _, _, err := c.PQProbe(context.Background(), target, OfferPQ); err == nil {
		t.Error("pq offer with echoed suites it did not ask for: accepted")
	}
	// The tls12 offer passes --tls-max 1.2 and the worker must echo it
	// (DVT-SRS-189); no other offer may come back limited.
	t12 := strings.NewReplacer(`"offer":"pq"`, `"offer":"tls12"`,
		`"groups":"X25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024"`,
		`"groups":"`+OfferGroups[OfferTLS12]+`","tls_max":"1.2"`).Replace(good)
	c, dir = jsonWorker(t, t12)
	if _, _, err := c.PQProbe(context.Background(), target, OfferTLS12); err != nil {
		t.Fatalf("good tls12 output refused: %v", err)
	}
	argv, _ = os.ReadFile(filepath.Join(dir, "argv"))
	if !strings.Contains(string(argv), "--groups\n"+OfferGroups[OfferTLS12]+"\n--client-auth-wait\n5\n--tls-max\n1.2\n") {
		t.Errorf("tls12 argv lacks --tls-max 1.2:\n%s", argv)
	}
	c, _ = jsonWorker(t, strings.Replace(t12, `"tls_max":"1.2"`, `"tls_max":""`, 1))
	if _, _, err := c.PQProbe(context.Background(), target, OfferTLS12); err == nil {
		t.Error("tls12 limit not echoed: accepted")
	}
	c, _ = jsonWorker(t, strings.Replace(good, `"argv"`, `"tls_max":"1.2","argv"`, 1))
	if _, _, err := c.PQProbe(context.Background(), target, OfferPQ); err == nil {
		t.Error("pq offer echoed as TLS 1.2 only: accepted")
	}
}

// The tls12 offer (TLS 1.2 only): recorded real outputs of OpenSSL 3.5
// servers. A TLS 1.3-only server's protocol_version alert (70) is a
// refusal of that offer only; for any other offer it stays a problem.
//
// Verifies: DVT-SRS-189
func TestParseSClientTLS12Offer(t *testing.T) {
	for _, tc := range []struct {
		name, tlsMax, outcome, group, version, kind string
		alert                                       int
	}{
		{"tls12-x25519-default35", "1.2", ProbeCompleted, "x25519", "TLSv1.2", "", 0},
		{"tls12-p384", "1.2", ProbeCompleted, "secp384r1", "TLSv1.2", "", 0},
		{"tls12-refused-hybrid-only", "1.2", ProbeRefused, "", "TLSv1.2", "", 40},
		{"tls12-refused-tls13-only", "1.2", ProbeRefused, "", "TLSv1.2", "", 70},
		{"tls12-refused-tls13-only", "", ProbeProblem, "", "TLSv1.2", result.ProblemTLS, 70},
	} {
		r := fixture(t, tc.name)
		r.TLSMax = tc.tlsMax
		o, err := ParseSClient(r)
		if err != nil {
			t.Errorf("%s (max %q): %v", tc.name, tc.tlsMax, err)
			continue
		}
		if o.Outcome != tc.outcome || o.Group != tc.group || o.Version != tc.version || o.ProblemKind != tc.kind || o.Alert != tc.alert {
			t.Errorf("%s (max %q): got outcome %q group %q version %q kind %q alert %d", tc.name, tc.tlsMax, o.Outcome, o.Group, o.Version, o.ProblemKind, o.Alert)
		}
		if tc.outcome == ProbeCompleted && (o.GroupClass != ClassClassical || len(o.Chain) != 1) {
			t.Errorf("%s: class %q chain %d", tc.name, o.GroupClass, len(o.Chain))
		}
	}
	// alert 70 after a peer certificate or a group line is not a refusal
	r := fixture(t, "tls12-refused-tls13-only")
	r.TLSMax = "1.2"
	r.Stdout = strings.Replace(r.Stdout, "Protocol: TLSv1.2", "Peer Temp Key: X25519, 253 bits\nProtocol: TLSv1.2", 1)
	if o, err := ParseSClient(r); err == nil && o.Outcome == ProbeRefused {
		t.Error("alert 70 with a temporary key counted as a refusal")
	}
}

// A Java 21 server (dcm4che) that knows none of the offered groups answers
// the ClientHello with unexpected_message (10) where RFC 8446 asks for
// handshake_failure (40). That refuses a post-quantum-only offer. For any
// other offer, or once the target has sent more than the alert, it stays a
// problem: a refused classical or tls12 offer can earn a pass, so it must
// never rest on this alert.
//
// Verifies: DVT-SRS-173
func TestParseSClientJavaRefusal(t *testing.T) {
	const name = "pq-refused-java-alert10"
	for offer, want := range map[string]string{
		OfferPQ: ProbeRefused, OfferCNSA: ProbeRefused,
		OfferDefault: ProbeRefused, OfferClassical: ProbeRefused, OfferClassicalKeys: ProbeRefused,
		OfferTLS12: ProbeProblem, // Java answers that one with alert 40 or 70
	} {
		r := fixture(t, name)
		r.Offer, r.TLSMax = offer, OfferMaxVersion[offer]
		o, err := ParseSClient(r)
		if err != nil || o.Outcome != want || o.Alert != 10 || o.Group != "" {
			t.Errorf("offer %q: %+v, %v; want %s", offer, o, err, want)
		}
	}
	const read = "SSL handshake has read 7 bytes"
	for label, edit := range map[string]func(r *PQProbeResult){
		"more than the alert was read": func(r *PQProbeResult) {
			r.Stdout = strings.Replace(r.Stdout, read, "SSL handshake has read 106 bytes", 1)
		},
		"no byte count": func(r *PQProbeResult) { r.Stdout = strings.Replace(r.Stdout, read, "", 1) },
		"another alert": func(r *PQProbeResult) {
			r.Stderr = strings.Replace(r.Stderr, "SSL alert number 10", "SSL alert number 80", 1)
		},
		"a group line": func(r *PQProbeResult) {
			r.Stdout = strings.Replace(r.Stdout, "group: <NULL>", "group: X25519MLKEM768", 1)
		},
		"a temporary key": func(r *PQProbeResult) {
			r.Stdout = strings.Replace(r.Stdout, "Protocol: TLSv1.3", "Peer Temp Key: X25519, 253 bits\nProtocol: TLSv1.3", 1)
		},
		"a session": func(r *PQProbeResult) {
			r.Stdout = strings.Replace(r.Stdout, "New, (NONE), Cipher is (NONE)", "New, TLSv1.3, Cipher is TLS_AES_256_GCM_SHA384", 1)
		},
		"a certificate": func(r *PQProbeResult) {
			r.Stdout = strings.Replace(r.Stdout, "no peer certificate available", "", 1)
		},
		"not connected": func(r *PQProbeResult) { r.Stdout = strings.Replace(r.Stdout, "CONNECTED(", "x(", 1) },
	} {
		r := fixture(t, name)
		r.Offer = OfferPQ
		before := r.Stdout + r.Stderr
		edit(&r)
		if r.Stdout+r.Stderr == before {
			t.Fatalf("%s: the edit changed nothing", label)
		}
		if o, err := ParseSClient(r); err == nil && o.Outcome != ProbeProblem {
			t.Errorf("%s: counted as %s", label, o.Outcome)
		}
	}
}

// Recorded answers to the `classical` and `classical-keys` offers: refusals of
// a real Java 27 server (alert 10) and of made-up servers (40, 71), and the
// two sessions that show a refusal of `classical` was no refusal of classical
// key exchange.
//
// Verifies: DVT-SRS-166, DVT-SRS-173, DVT-SRS-174
func TestParseSClientClassicalRefusal(t *testing.T) {
	for name, want := range map[string]struct {
		offer, outcome, group string
		alert                 int
	}{
		"classical-refused-java-alert10":   {OfferClassical, ProbeRefused, "", 10},
		"keys-refused-java-alert10":        {OfferClassicalKeys, ProbeRefused, "", 10},
		"classical-refused-faulty-alert40": {OfferClassical, ProbeRefused, "", 40},
		"keys-refused-alert40":             {OfferClassicalKeys, ProbeRefused, "", 40},
		"classical-refused-alert71":        {OfferClassical, ProbeRefused, "", 71},
		"keys-accepted-faulty-p256":        {OfferClassicalKeys, ProbeCompleted, "secp256r1", 0},
		"keys-accepted-x448":               {OfferClassicalKeys, ProbeCompleted, "x448", 0},
	} {
		r := fixture(t, name)
		r.Offer = want.offer
		o, err := ParseSClient(r)
		if err != nil || o.Outcome != want.outcome || o.Alert != want.alert || o.Group != want.group {
			t.Errorf("%s: %+v, %v", name, o, err)
		}
	}
	// The key shares are the point of the classical-keys offers: together
	// they send one for every classical TLS 1.3 group OpenSSL 3.5 knows, at
	// most four each (OpenSSL's limit).
	sent := map[string]bool{}
	for _, off := range ConfirmOffers {
		n := 0
		for _, g := range strings.Split(OfferGroups[off], ":") {
			if name, ok := strings.CutPrefix(g, "*"); ok {
				sent[name] = true
				n++
			}
		}
		if n < 1 || n > 4 {
			t.Errorf("%s sends %d key shares", off, n)
		}
	}
	for _, g := range []string{"x25519", "secp256r1", "secp384r1", "secp521r1", "x448", "ffdhe2048", "ffdhe3072", "ffdhe4096", "ffdhe6144", "ffdhe8192",
		"brainpoolP256r1tls13", "brainpoolP384r1tls13", "brainpoolP512r1tls13"} {
		if !sent[g] {
			t.Errorf("no classical-keys offer sends a key share for %s", g)
		}
	}
	// The first one lists every classical group of RFC 8446, also those that
	// get their key share only in a later offer: a server can then still ask
	// for it (HelloRetryRequest).
	if got, want := strings.ReplaceAll(OfferGroups[OfferClassicalKeys], "*", ""), "x25519:secp256r1:secp384r1:secp521r1:x448:ffdhe2048:ffdhe3072:ffdhe4096:ffdhe6144:ffdhe8192"; got != want {
		t.Errorf("classical-keys lists %s, want %s", got, want)
	}
	// `tls12` names every curve of 224 bits or more.
	for _, g := range []string{"x25519", "secp256r1", "secp384r1", "secp521r1", "x448", "brainpoolP256r1", "brainpoolP384r1", "brainpoolP512r1", "secp256k1", "secp224r1", "secp224k1",
		"sect233k1", "sect233r1", "sect239k1", "sect283k1", "sect283r1", "sect409k1", "sect409r1", "sect571k1", "sect571r1"} {
		if !strings.Contains(":"+OfferGroups[OfferTLS12]+":", ":"+g+":") {
			t.Errorf("tls12 does not name %s", g)
		}
	}
}
