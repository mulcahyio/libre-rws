// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Patrick Mulcahy, Mulcahy.io (LibreKey client)

// Package license defines the LibreKey license file: a JSON document signed
// with a composite ML-DSA + ECDSA P-384 signature (format v2), wrapped in a
// text armor so it can be emailed, pasted or saved. Format v1 files (Ed25519)
// still verify while a build embeds a v1 key; no new v1 files are issued.
//
// LibreKey - licensing for Libre Systems modules
// Developed by Patrick Mulcahy, Mulcahy.io - dev@mulcahy.io
package license

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Version of the license document format written by Signer.
const Version = 2

// Terms.
const (
	TermAnnual    = "annual"
	TermPerpetual = "perpetual"
)

const (
	armorBegin = "-----BEGIN LIBREKEY LICENSE-----"
	armorEnd   = "-----END LIBREKEY LICENSE-----"
)

// License is the signed content of a license file.
type License struct {
	Version      int        `json:"v"`
	ID           string     `json:"id"`          // license id (UUID)
	Key          string     `json:"key"`         // human license key, e.g. LK-ABCD-...
	Product      string     `json:"product"`     // product code, e.g. "libredcm"
	Customer     string     `json:"customer"`    // organisation name
	CustomerID   string     `json:"customer_id"` // server customer id
	Site         string     `json:"site,omitempty"`
	Plan         string     `json:"plan"` // plan code
	Term         string     `json:"term"` // annual | perpetual
	SupportTier  string     `json:"support,omitempty"`
	Issued       time.Time  `json:"issued"`
	Expires      *time.Time `json:"expires,omitempty"`       // nil = never (perpetual)
	UpdatesUntil *time.Time `json:"updates_until,omitempty"` // builds released after this date are not covered
	GraceDays    int        `json:"grace_days"`
	MachineID    string     `json:"machine_id,omitempty"` // server machine id
	Fingerprint  string     `json:"fingerprint"`          // machine fingerprint the file is locked to
	Server       string     `json:"server,omitempty"`     // LibreKey server URL for renewals
}

// envelope is the outer, armored structure. v1: Ed25519 over the payload
// bytes, no alg. v2: composite signature, alg names the algorithm.
type envelope struct {
	Version int    `json:"v"`
	Alg     string `json:"alg,omitempty"`
	KeyID   string `json:"kid"`
	Payload string `json:"payload"` // base64url(JSON(License))
	Sig     string `json:"sig"`     // base64url(signature)
}

// Errors returned by Verify.
var (
	ErrFormat              = errors.New("license: not a LibreKey license file")
	ErrUnknownKey          = errors.New("license: signed with an unknown key")
	ErrBadSignature        = errors.New("license: signature is not valid")
	ErrUnsupportedVersion  = errors.New("license: file format version is not supported by this program")
	ErrUnsupportedAlg      = errors.New("license: signature algorithm is not supported")
	ErrAlgorithmNotAllowed = errors.New("license: signature algorithm is not accepted by this build")
	ErrWrongKeyAlgorithm   = errors.New("license: key id names a key of another algorithm")
	ErrVersionMismatch     = errors.New("license: payload version does not match the file format")
)

// Validate checks the fields a signer must fill in.
func (l *License) Validate() error {
	switch {
	case l.ID == "" || l.Key == "" || l.Product == "" || l.Customer == "":
		return errors.New("license: id, key, product and customer are required")
	case l.Fingerprint == "":
		return errors.New("license: fingerprint is required (licenses are machine-locked)")
	case l.Term != TermAnnual && l.Term != TermPerpetual:
		return fmt.Errorf("license: term must be %q or %q", TermAnnual, TermPerpetual)
	case l.Term == TermAnnual && l.Expires == nil:
		return errors.New("license: an annual license needs an expiry date")
	case l.Term == TermPerpetual && l.Expires != nil:
		return errors.New("license: a perpetual license has no expiry date")
	case l.GraceDays < 0:
		return errors.New("license: grace_days cannot be negative")
	}
	return nil
}

// Payload returns the exact bytes a v2 signature covers: l with Version set
// to 2, validated and JSON-encoded. The offline signer signs these bytes.
func Payload(l License) ([]byte, error) {
	l.Version = Version
	if err := l.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(l)
}

// Signer holds a composite private key and its id. It runs only on the
// offline signing machine.
type Signer struct {
	KeyID string
	key   *PrivateKey
}

// NewSigner wraps a composite private key.
func NewSigner(priv *PrivateKey) *Signer {
	return &Signer{KeyID: priv.Public().ID(), key: priv}
}

// Public returns the signer's public key.
func (s *Signer) Public() *PublicKey { return s.key.Public() }

// Sign validates and signs l, returning the armored v2 license file.
func (s *Signer) Sign(l License) (string, error) {
	payload, err := Payload(l)
	if err != nil {
		return "", err
	}
	return s.SignPayload(payload)
}

// SignPayload signs payload bytes made by Payload (used for exported batches,
// so the signed bytes are exactly the bytes the server queued).
func (s *Signer) SignPayload(payload []byte) (string, error) {
	sig, err := s.key.sign(payload, []byte(signContext))
	if err != nil {
		return "", err
	}
	env := envelope{Version: Version, Alg: s.key.Alg, KeyID: s.KeyID,
		Payload: base64.RawURLEncoding.EncodeToString(payload),
		Sig:     base64.RawURLEncoding.EncodeToString(sig)}
	raw, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	return armor(raw), nil
}

// Keyring holds the public keys a build trusts and the algorithms it
// accepts. Builds embed the current and next keys so the signing key can be
// rotated without breaking installed licenses.
type Keyring struct {
	keys map[string]*PublicKey
	algs map[string]bool
}

// NewKeyring builds a keyring that accepts every supported algorithm of the
// keys it holds. Use WithAlgorithms to narrow it (CNSA build).
func NewKeyring(keys ...*PublicKey) Keyring {
	k := Keyring{keys: map[string]*PublicKey{}, algs: map[string]bool{
		AlgEd25519: true, AlgMLDSA65P384: true, AlgMLDSA87P384: true}}
	for _, p := range keys {
		k.keys[p.ID()] = p
	}
	return k
}

// WithAlgorithms returns a copy that accepts only the given algorithms.
func (k Keyring) WithAlgorithms(algs ...string) Keyring {
	out := Keyring{keys: k.keys, algs: map[string]bool{}}
	for _, a := range algs {
		out.algs[a] = true
	}
	return out
}

// Len is the number of keys.
func (k Keyring) Len() int { return len(k.keys) }

// Keys returns the keyring's public keys, sorted by key id.
func (k Keyring) Keys() []*PublicKey {
	out := make([]*PublicKey, 0, len(k.keys))
	for _, p := range k.keys {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out
}

// Envelope is what a licence file says about itself, before any check.
type Envelope struct {
	Version int
	Alg     string
	KeyID   string
	Payload []byte // the exact signed bytes
}

// Inspect decodes a licence file without checking its signature. Use it to
// display a file or to compare its signed bytes; trust only Verify.
func Inspect(text string) (*Envelope, *License, error) {
	raw, err := dearmor(text)
	if err != nil {
		return nil, nil, err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, nil, ErrFormat
	}
	p, err := base64.RawURLEncoding.Strict().DecodeString(env.Payload)
	if err != nil {
		return nil, nil, ErrFormat
	}
	var l License
	if err := json.Unmarshal(p, &l); err != nil {
		return nil, nil, ErrFormat
	}
	return &Envelope{Version: env.Version, Alg: env.Alg, KeyID: env.KeyID, Payload: p}, &l, nil
}

// Verify checks the signature of an armored license file and returns its
// content. It does not check dates or the machine; see client.Evaluate.
func (k Keyring) Verify(text string) (*License, error) {
	raw, err := dearmor(text)
	if err != nil {
		return nil, err
	}
	var env envelope
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&env); err != nil || env.Payload == "" || env.Sig == "" {
		return nil, ErrFormat
	}
	var alg string
	switch env.Version {
	case 1:
		if env.Alg != "" {
			return nil, ErrFormat
		}
		alg = AlgEd25519
	case 2:
		if _, ok := compositeAlgs[env.Alg]; !ok {
			return nil, ErrUnsupportedAlg
		}
		alg = env.Alg
	default:
		return nil, ErrUnsupportedVersion
	}
	if !k.algs[alg] {
		return nil, ErrAlgorithmNotAllowed
	}
	pub, ok := k.keys[env.KeyID]
	if !ok {
		return nil, ErrUnknownKey
	}
	if pub.Alg != alg {
		return nil, ErrWrongKeyAlgorithm
	}
	payload, err1 := base64.RawURLEncoding.Strict().DecodeString(env.Payload)
	sig, err2 := base64.RawURLEncoding.Strict().DecodeString(env.Sig)
	if err1 != nil || err2 != nil {
		return nil, ErrFormat
	}
	if alg == AlgEd25519 {
		if !ed25519.Verify(pub.ed, payload, sig) {
			return nil, ErrBadSignature
		}
	} else if err := pub.verify(payload, []byte(signContext), sig); err != nil {
		return nil, err
	}
	var l License
	if err := json.NewDecoder(bytes.NewReader(payload)).Decode(&l); err != nil {
		return nil, ErrFormat
	}
	if l.Version != env.Version {
		return nil, ErrVersionMismatch
	}
	if err := l.Validate(); err != nil {
		return nil, err
	}
	return &l, nil
}

func armor(raw []byte) string {
	enc := base64.StdEncoding.EncodeToString(raw)
	var b strings.Builder
	b.WriteString(armorBegin + "\n")
	for len(enc) > 64 {
		b.WriteString(enc[:64] + "\n")
		enc = enc[64:]
	}
	b.WriteString(enc + "\n" + armorEnd + "\n")
	return b.String()
}

func dearmor(text string) ([]byte, error) {
	i := strings.Index(text, armorBegin)
	j := strings.Index(text, armorEnd)
	if i < 0 || j < i {
		return nil, ErrFormat
	}
	body := strings.Join(strings.Fields(text[i+len(armorBegin):j]), "")
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, ErrFormat
	}
	return raw, nil
}
