// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Patrick Mulcahy, Mulcahy.io (LibreKey client)

package license

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha512"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"
)

func testLicense() License {
	exp := time.Date(2027, 11, 7, 0, 0, 0, 0, time.UTC)
	return License{ID: "a1", Key: NewKey(), Product: "libredcm", Customer: "Test Clinic", Plan: "standard",
		Term: TermAnnual, Issued: time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC), Expires: &exp, GraceDays: 30,
		Fingerprint: "fp1-aaaaaaaaaaaa-bbbbbbbbbbbb-cccccccccccc"}
}

// One key per algorithm for the whole test binary (ML-DSA keygen is cheap,
// but reusing keys keeps the mutation run fast).
var testKeys = map[string]*PrivateKey{}

func key(t testing.TB, alg string) *PrivateKey {
	t.Helper()
	if k, ok := testKeys[alg]; ok {
		return k
	}
	k, err := GenerateKey(alg)
	if err != nil {
		t.Fatal(err)
	}
	testKeys[alg] = k
	return k
}

func sign(t testing.TB, alg string, l License) string {
	t.Helper()
	text, err := NewSigner(key(t, alg)).Sign(l)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func openEnv(t testing.TB, text string) envelope {
	t.Helper()
	raw, err := dearmor(text)
	if err != nil {
		t.Fatal(err)
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	return env
}

func closeEnv(env envelope) string {
	b, _ := json.Marshal(env)
	return armor(b)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func unb64(t testing.TB, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// signV1 makes a format-v1 file the way LibreKey v0.1 did (Ed25519 over the
// payload bytes), for the v1 transition tests.
func signV1(t testing.TB, priv ed25519.PrivateKey, l License) string {
	t.Helper()
	payload, _ := json.Marshal(l)
	pub, _ := NewEd25519PublicKey(priv.Public().(ed25519.PublicKey))
	return closeEnv(envelope{Version: 1, KeyID: pub.ID(), Payload: b64(payload), Sig: b64(ed25519.Sign(priv, payload))})
}

// Happy path for both algorithms (design section 4.3).
//
// Verifies: DCM-SRS-109
func TestSignVerifyV2(t *testing.T) {
	for _, alg := range []string{AlgMLDSA65P384, AlgMLDSA87P384} {
		k := key(t, alg)
		text := sign(t, alg, testLicense())
		if !strings.HasPrefix(text, armorBegin) {
			t.Fatal("no armor")
		}
		ring := NewKeyring(k.Public())
		l, err := ring.Verify(text)
		if err != nil {
			t.Fatalf("%s: %v", alg, err)
		}
		if l.Customer != "Test Clinic" || l.Expires == nil || l.GraceDays != 30 || l.Version != 2 {
			t.Fatalf("%s: round trip lost data: %+v", alg, l)
		}
		env := openEnv(t, text)
		if env.Version != 2 || env.Alg != alg || env.KeyID != k.Public().ID() {
			t.Fatalf("%s: envelope %+v", alg, env)
		}
		// Survives re-wrapping (email clients, copy/paste with CRLF).
		if _, err := ring.Verify(strings.ReplaceAll("note\r\n"+text, "\n", "\r\n  ")); err != nil {
			t.Fatalf("%s: rewrapped: %v", alg, err)
		}
		// File size stays mail- and paste-friendly (design section 4.4, measured).
		t.Logf("%s: armoured licence file %d bytes", alg, len(text))
		if max := map[string]int{AlgMLDSA65P384: 7500, AlgMLDSA87P384: 9800}[alg]; len(text) > max {
			t.Fatalf("%s: licence file %d bytes, over %d", alg, len(text), max)
		}
	}
}

// Rejections from the design's test plan (section 9), each with its error.
//
// Verifies: DCM-SRS-109
func TestVerifyRejectsV2(t *testing.T) {
	k65, k87 := key(t, AlgMLDSA65P384), key(t, AlgMLDSA87P384)
	ring := NewKeyring(k65.Public(), k87.Public())
	good := sign(t, AlgMLDSA65P384, testLicense())
	env := openEnv(t, good)
	sig := unb64(t, env.Sig)
	n := compositeAlgs[AlgMLDSA65P384].params.SignatureSize()
	l2 := testLicense()
	l2.Customer = "Other Clinic"
	other := openEnv(t, sign(t, AlgMLDSA65P384, l2))
	otherSig := unb64(t, other.Sig)

	edPub, edPriv, _ := ed25519.GenerateKey(rand.Reader)
	edKey, _ := NewEd25519PublicKey(edPub)

	mod := func(f func(e *envelope)) string { e := env; f(&e); return closeEnv(e) }
	flip := func(b []byte, i int) []byte { c := bytes.Clone(b); c[i] ^= 1; return c }

	// A valid-DER ECDSA signature over a different message.
	h := sha512.Sum384([]byte("something else"))
	wrongEC, _ := ecdsa.SignASN1(rand.Reader, k65.ec, h[:])

	// Signed with a different application context (label/context binding).
	payload := unb64(t, env.Payload)
	otherCtx, _ := k65.sign(payload, []byte("LibreKey licencf"))
	// Signed as if it were the 87 algorithm's label (label binding).
	relabelled := &PrivateKey{Alg: AlgMLDSA65P384, ml: k65.ml, ec: k65.ec}
	a := compositeAlgs[AlgMLDSA65P384]
	a.label = compositeAlgs[AlgMLDSA87P384].label
	mp, _ := messageRepresentative(a, payload, []byte(signContext))
	mlRel, _ := relabelled.ml.Sign(nil, mp, &mldsa.Options{Context: a.label})
	hr := sha512.Sum384(mp)
	ecRel, _ := ecdsa.SignASN1(rand.Reader, k65.ec, hr[:])

	// v1 payload inside a v2 envelope, correctly signed.
	v1Payload := testLicense()
	v1Payload.Version = 1
	pb, _ := json.Marshal(v1Payload)
	v1in2, _ := k65.sign(pb, []byte(signContext))

	cases := []struct {
		name string
		text string
		ring Keyring
		want error
	}{
		{"tampered payload", mod(func(e *envelope) {
			p := bytes.Replace(payload, []byte("Test Clinic"), []byte("Free Clinic"), 1)
			e.Payload = b64(p)
		}), ring, ErrBadSignature},
		{"ML-DSA half wrong", mod(func(e *envelope) { e.Sig = b64(flip(sig, 10)) }), ring, ErrBadSignature},
		{"ECDSA half wrong", mod(func(e *envelope) { e.Sig = b64(append(bytes.Clone(sig[:n]), wrongEC...)) }), ring, ErrBadSignature},
		{"halves swapped between licences", mod(func(e *envelope) { e.Sig = b64(append(bytes.Clone(sig[:n]), otherSig[n:]...)) }), ring, ErrBadSignature},
		{"truncated sig", mod(func(e *envelope) { e.Sig = b64(sig[:len(sig)-1]) }), ring, ErrFormat},
		{"padded sig", mod(func(e *envelope) { e.Sig = b64(append(bytes.Clone(sig), 0)) }), ring, ErrFormat},
		{"ML-DSA half only", mod(func(e *envelope) { e.Sig = b64(sig[:n]) }), ring, ErrFormat},
		{"alg not in allow-list (CNSA build)", good, ring.WithAlgorithms(AlgMLDSA87P384), ErrAlgorithmNotAllowed},
		{"kid of a key with another algorithm", mod(func(e *envelope) { e.Alg = AlgMLDSA87P384 }), ring, ErrWrongKeyAlgorithm},
		{"unknown alg", mod(func(e *envelope) { e.Alg = "mldsa44-p256" }), ring, ErrUnsupportedAlg},
		{"no alg in v2", mod(func(e *envelope) { e.Alg = "" }), ring, ErrUnsupportedAlg},
		{"alg in a v1 envelope", mod(func(e *envelope) { e.Version = 1 }), ring, ErrFormat},
		{"unknown envelope version", mod(func(e *envelope) { e.Version = 3 }), ring, ErrUnsupportedVersion},
		{"unknown key", good, NewKeyring(k87.Public()), ErrUnknownKey},
		{"context changed", mod(func(e *envelope) { e.Sig = b64(otherCtx) }), ring, ErrBadSignature},
		{"label changed", mod(func(e *envelope) { e.Sig = b64(append(mlRel, ecRel...)) }), ring, ErrBadSignature},
		{"v1 payload in v2 envelope", mod(func(e *envelope) { e.Payload = b64(pb); e.Sig = b64(v1in2) }), ring, ErrVersionMismatch},
		{"v2 payload in v1 envelope", func() string {
			e := envelope{Version: 1, KeyID: edKey.ID(), Payload: env.Payload, Sig: b64(ed25519.Sign(edPriv, payload))}
			return closeEnv(e)
		}(), NewKeyring(edKey), ErrVersionMismatch},
		{"sig base64 with padding", mod(func(e *envelope) { e.Sig += "=" }), ring, ErrFormat},
		{"extra envelope field", func() string {
			raw, _ := dearmor(good)
			return armor(append(raw[:len(raw)-1], []byte(`,"x":1}`)...))
		}(), ring, ErrFormat},
		{"not a licence", "hello", ring, ErrFormat},
	}
	for _, c := range cases {
		_, err := c.ring.Verify(c.text)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: want %v, got %v", c.name, c.want, err)
		}
	}
	if _, err := ring.Verify(good); err != nil {
		t.Fatalf("control: %v", err)
	}
}

// v1 files verify only while the build embeds a v1 key (design section 5).
//
// Verifies: DCM-SRS-109, DCM-SRS-110
func TestV1Transition(t *testing.T) {
	edPub, edPriv, _ := ed25519.GenerateKey(rand.Reader)
	v1Key, _ := NewEd25519PublicKey(edPub)
	l := testLicense()
	l.Version = 1
	v1 := signV1(t, edPriv, l)
	k := key(t, AlgMLDSA65P384)

	got, err := NewKeyring(v1Key, k.Public()).Verify(v1)
	if err != nil || got.Version != 1 {
		t.Fatalf("pre-cut-off build: v1 must verify, got %v %+v", err, got)
	}
	if _, err := NewKeyring(k.Public()).Verify(v1); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("post-cut-off build (no v1 keys): want ErrUnknownKey, got %v", err)
	}
	if _, err := NewKeyring(v1Key, k.Public()).WithAlgorithms(AlgMLDSA65P384).Verify(v1); !errors.Is(err, ErrAlgorithmNotAllowed) {
		t.Fatalf("v2-only allow-list: want ErrAlgorithmNotAllowed, got %v", err)
	}
	// A v1 signature from another key under this key's id.
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	e := openEnv(t, v1)
	e.Sig = b64(ed25519.Sign(otherPriv, unb64(t, e.Payload)))
	if _, err := NewKeyring(v1Key).Verify(closeEnv(e)); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("forged v1: want ErrBadSignature, got %v", err)
	}
	// The v2 kid of a v1 key is not confused with a composite key.
	e = openEnv(t, sign(t, AlgMLDSA65P384, testLicense()))
	e.KeyID = v1Key.ID()
	if _, err := NewKeyring(v1Key, k.Public()).Verify(closeEnv(e)); !errors.Is(err, ErrWrongKeyAlgorithm) {
		t.Fatalf("v2 file naming a v1 key: want ErrWrongKeyAlgorithm, got %v", err)
	}
}

type kat struct {
	Alg, TcID           string
	PK, SK, S, SWithCtx []byte
}

func loadKATs(t *testing.T) (m, ctx []byte, out []kat) {
	t.Helper()
	b, err := os.ReadFile("testdata/composite-sigs-19.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		M, Ctx []byte
		Tests  []struct {
			Alg          string `json:"alg"`
			TcID         string `json:"tcId"`
			PK           []byte `json:"pk"`
			SK           []byte `json:"sk"`
			S            []byte `json:"s"`
			SWithContext []byte `json:"sWithContext"`
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	for _, x := range f.Tests {
		out = append(out, kat{x.Alg, x.TcID, x.PK, x.SK, x.S, x.SWithContext})
	}
	if len(out) != 2 {
		t.Fatalf("want 2 test vectors, got %d", len(out))
	}
	return f.M, f.Ctx, out
}

// Known-answer tests from draft-ietf-lamps-pq-composite-sigs-19 Appendix E:
// verify the published signatures, load the published private key, check it
// matches the public key, and sign a new message that the public key verifies.
//
// Verifies: DCM-SRS-109
func TestCompositeKAT(t *testing.T) {
	m, ctx, kats := loadKATs(t)
	for _, v := range kats {
		pk, err := NewPublicKey(v.Alg, v.PK)
		if err != nil {
			t.Fatalf("%s: pk: %v", v.TcID, err)
		}
		if err := pk.verify(m, nil, v.S); err != nil {
			t.Fatalf("%s: published s (empty ctx): %v", v.TcID, err)
		}
		if err := pk.verify(m, ctx, v.SWithCtx); err != nil {
			t.Fatalf("%s: published sWithContext: %v", v.TcID, err)
		}
		if err := pk.verify(m, ctx, v.S); !errors.Is(err, ErrBadSignature) {
			t.Fatalf("%s: s under the wrong ctx: want ErrBadSignature, got %v", v.TcID, err)
		}
		sk, err := NewPrivateKey(v.Alg, v.SK)
		if err != nil {
			t.Fatalf("%s: sk: %v", v.TcID, err)
		}
		if !sk.Public().Equal(pk) {
			t.Fatalf("%s: private key does not match public key", v.TcID)
		}
		raw, _ := sk.Bytes()
		if !bytes.Equal(raw, v.SK) {
			t.Fatalf("%s: private key serialization differs from the draft", v.TcID)
		}
		s, err := sk.sign(m, ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := pk.verify(m, ctx, s); err != nil {
			t.Fatalf("%s: own signature: %v", v.TcID, err)
		}
	}
}

// Verifies: DCM-SRS-109
func TestStrictECDSASig(t *testing.T) {
	// Valid DER (two 63-byte integers, 133 bytes in all): only the size cap refuses it.
	n63 := append([]byte{0x02, 63}, bytes.Repeat([]byte{0x01}, 63)...)
	oversize := append(append([]byte{0x30, 0x81, 130}, n63...), n63...)
	if _, err := asn1.Unmarshal(oversize, &struct{ R, S *big.Int }{}); err != nil {
		t.Fatalf("size-cap fixture is not valid DER: %v", err)
	}
	for name, c := range map[string]struct {
		der  []byte
		want bool
	}{
		"canonical":              {[]byte{0x30, 0x06, 0x02, 0x01, 0x05, 0x02, 0x01, 0x07}, true},
		"leading zero in R":      {[]byte{0x30, 0x07, 0x02, 0x02, 0x00, 0x05, 0x02, 0x01, 0x07}, false},
		"long-form short length": {[]byte{0x30, 0x81, 0x06, 0x02, 0x01, 0x05, 0x02, 0x01, 0x07}, false},
		"indefinite length":      {[]byte{0x30, 0x80, 0x02, 0x01, 0x05, 0x02, 0x01, 0x07, 0x00, 0x00}, false},
		"negative R":             {[]byte{0x30, 0x06, 0x02, 0x01, 0xfb, 0x02, 0x01, 0x07}, false},
		"zero S":                 {[]byte{0x30, 0x06, 0x02, 0x01, 0x05, 0x02, 0x01, 0x00}, false},
		"trailing byte":          {[]byte{0x30, 0x06, 0x02, 0x01, 0x05, 0x02, 0x01, 0x07, 0x00}, false},
		"over 104 bytes":         {oversize, false},
	} {
		if got := strictECDSASig(c.der); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

func TestValidate(t *testing.T) {
	s := NewSigner(key(t, AlgMLDSA65P384))
	l := testLicense()
	l.Term = TermPerpetual // with expiry: invalid
	if _, err := s.Sign(l); err == nil {
		t.Fatal("perpetual with expiry accepted")
	}
	l.Expires = nil
	if _, err := s.Sign(l); err != nil {
		t.Fatal(err)
	}
	l = testLicense()
	l.Expires = nil
	if _, err := s.Sign(l); err == nil {
		t.Fatal("annual without expiry accepted")
	}
	l = testLicense()
	l.Fingerprint = ""
	if _, err := s.Sign(l); err == nil {
		t.Fatal("license without machine accepted")
	}
}

func TestKeyRotation(t *testing.T) {
	cur, _ := GenerateKey(AlgMLDSA65P384)
	next, _ := GenerateKey(AlgMLDSA65P384)
	ring := NewKeyring(cur.Public(), next.Public())
	for _, k := range []*PrivateKey{cur, next} {
		text, _ := NewSigner(k).Sign(testLicense())
		if _, err := ring.Verify(text); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPEMRoundTrip(t *testing.T) {
	for _, alg := range []string{AlgMLDSA65P384, AlgMLDSA87P384} {
		k := key(t, alg)
		pp, err := MarshalPrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		k2, err := ParsePrivateKey(pp)
		if err != nil || !k2.Public().Equal(k.Public()) || k2.Alg != alg {
			t.Fatalf("%s: private key round trip: %v", alg, err)
		}
		edPub, _, _ := ed25519.GenerateKey(rand.Reader)
		v1, _ := NewEd25519PublicKey(edPub)
		pubs, err := ParsePublicKeys(append(MarshalPublicKey(k.Public()), MarshalPublicKey(v1)...))
		if err != nil || len(pubs) != 2 || !pubs[0].Equal(k.Public()) || !pubs[1].Equal(v1) {
			t.Fatalf("%s: public key round trip: %v", alg, err)
		}
	}
	if _, err := ParsePrivateKey([]byte("-----BEGIN PRIVATE KEY-----\nAA==\n-----END PRIVATE KEY-----\n")); err == nil {
		t.Fatal("a non-LibreKey private key was accepted")
	}
	if _, err := ParsePrivateKey(bytes.Replace(mustPEM(t), []byte(AlgMLDSA65P384), []byte("ed25519"), 1)); err == nil {
		t.Fatal("a private key with a non-composite algorithm header was accepted")
	}
}

func mustPEM(t *testing.T) []byte {
	pp, err := MarshalPrivateKey(key(t, AlgMLDSA65P384))
	if err != nil {
		t.Fatal(err)
	}
	return pp
}

func TestKeys(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		k := NewKey()
		if len(k) != 2+4+20 || seen[k] {
			t.Fatalf("bad or duplicate key %q", k)
		}
		seen[k] = true
		if NormalizeKey(strings.ToLower(k)) != k {
			t.Fatalf("normalize changed %q to %q", k, NormalizeKey(strings.ToLower(k)))
		}
	}
	if got := NormalizeKey(" lk-7q2mf-k9xwd-3htr8-vn4cO "); got != "LK-7Q2MF-K9XWD-3HTR8-VN4C0" {
		t.Fatalf("normalize: %q", got)
	}
}

// Verify never panics and returns only its defined errors or a validation error.
func FuzzVerify(f *testing.F) {
	k := key(f, AlgMLDSA65P384)
	good := sign(f, AlgMLDSA65P384, testLicense())
	f.Add(good)
	f.Add("hello")
	raw, _ := dearmor(good)
	f.Add(string(raw))
	ring := NewKeyring(k.Public())
	f.Fuzz(func(t *testing.T, s string) {
		l, err := ring.Verify(s)
		if err == nil && l == nil {
			t.Fatal("nil licence without error")
		}
	})
}
