// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Patrick Mulcahy, Mulcahy.io (LibreKey client)

package license

// Composite ML-DSA signatures (draft-ietf-lamps-pq-composite-sigs-19) for
// licence format v2: ML-DSA and ECDSA P-384 over the same message
// representative; both must verify. Standard library only (Go 1.27).

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
)

// Key algorithms. AlgEd25519 names v1 keys, which only verify v1 files until
// the v1 cut-off; new licences are signed with a composite algorithm.
const (
	AlgEd25519     = "ed25519"
	AlgMLDSA65P384 = "mldsa65-p384" // id-MLDSA65-ECDSA-P384-SHA512, 1.3.6.1.5.5.7.6.46
	AlgMLDSA87P384 = "mldsa87-p384" // id-MLDSA87-ECDSA-P384-SHA512, 1.3.6.1.5.5.7.6.49 (CNSA build)
)

// signContext is the application context (ctx) bound into every licence
// signature, so a LibreKey signature cannot be replayed in another protocol.
const signContext = "LibreKey licence"

const (
	compositePrefix = "CompositeAlgorithmSignatures2025" // draft §2.2
	p384PointSize   = 97                                 // uncompressed X9.62 point
	maxP384SigDER   = 104                                // SEQUENCE of two 49-byte INTEGERs
	mldsaSeedSize   = mldsa.PrivateKeySize
)

type compositeAlg struct {
	label  string
	params mldsa.Parameters
}

var compositeAlgs = map[string]compositeAlg{
	AlgMLDSA65P384: {"COMPSIG-MLDSA65-ECDSA-P384-SHA512", mldsa.MLDSA65()},
	AlgMLDSA87P384: {"COMPSIG-MLDSA87-ECDSA-P384-SHA512", mldsa.MLDSA87()},
}

const (
	pemPublic  = "LIBREKEY PUBLIC KEY"
	pemPrivate = "LIBREKEY PRIVATE KEY"
	pemAlgHdr  = "Algorithm"
)

var oidP384 = asn1.ObjectIdentifier{1, 3, 132, 0, 34}

// PublicKey is a licence verification key: a v1 Ed25519 key or a v2
// composite (ML-DSA + ECDSA P-384) key.
type PublicKey struct {
	Alg string
	raw []byte // Ed25519 key, or ML-DSA public key || uncompressed P-384 point
	ed  ed25519.PublicKey
	ml  *mldsa.PublicKey
	ec  *ecdsa.PublicKey
}

// ID is the key id written into licence files: the first 8 bytes of
// SHA-256 over the serialized public key, hex.
func (p *PublicKey) ID() string {
	h := sha256.Sum256(p.raw)
	return hex.EncodeToString(h[:8])
}

// Bytes returns the serialized public key (draft §4.1 for composite keys).
func (p *PublicKey) Bytes() []byte { return bytes.Clone(p.raw) }

// Equal reports whether two keys are the same algorithm and key.
func (p *PublicKey) Equal(q *PublicKey) bool {
	return q != nil && p.Alg == q.Alg && bytes.Equal(p.raw, q.raw)
}

// NewEd25519PublicKey wraps a v1 key so it can verify v1 files.
func NewEd25519PublicKey(k ed25519.PublicKey) (*PublicKey, error) {
	if len(k) != ed25519.PublicKeySize {
		return nil, errors.New("license: bad Ed25519 public key")
	}
	return &PublicKey{Alg: AlgEd25519, raw: bytes.Clone(k), ed: bytes.Clone(k)}, nil
}

// NewPublicKey decodes a serialized composite public key (draft §4.1).
func NewPublicKey(alg string, raw []byte) (*PublicKey, error) {
	a, ok := compositeAlgs[alg]
	if !ok {
		return nil, fmt.Errorf("license: unsupported key algorithm %q", alg)
	}
	n := a.params.PublicKeySize()
	if len(raw) != n+p384PointSize {
		return nil, fmt.Errorf("license: %s public key must be %d bytes", alg, n+p384PointSize)
	}
	ml, err := mldsa.NewPublicKey(a.params, raw[:n])
	if err != nil {
		return nil, fmt.Errorf("license: ML-DSA public key: %w", err)
	}
	ec, err := ecdsa.ParseUncompressedPublicKey(elliptic.P384(), raw[n:])
	if err != nil {
		return nil, fmt.Errorf("license: P-384 public key: %w", err)
	}
	return &PublicKey{Alg: alg, raw: bytes.Clone(raw), ml: ml, ec: ec}, nil
}

// PrivateKey is a composite signing key. It exists only on the offline
// signing machine (custody: docs/licence-v2-design.md section 7).
type PrivateKey struct {
	Alg string
	ml  *mldsa.PrivateKey
	ec  *ecdsa.PrivateKey
}

// GenerateKey creates a fresh composite key pair; neither component is
// shared with any other key (draft §3.1).
func GenerateKey(alg string) (*PrivateKey, error) {
	a, ok := compositeAlgs[alg]
	if !ok {
		return nil, fmt.Errorf("license: unsupported key algorithm %q", alg)
	}
	ml, err := mldsa.GenerateKey(a.params)
	if err != nil {
		return nil, err
	}
	ec, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &PrivateKey{Alg: alg, ml: ml, ec: ec}, nil
}

// Public returns the matching public key.
func (k *PrivateKey) Public() *PublicKey {
	ecRaw, _ := k.ec.PublicKey.Bytes()
	p, err := NewPublicKey(k.Alg, append(k.ml.PublicKey().Bytes(), ecRaw...))
	if err != nil {
		panic(err) // a valid private key always has a valid public key
	}
	return p
}

// ecPrivateKey is RFC 5915 ECPrivateKey without the publicKey field (draft §4).
type ecPrivateKey struct {
	Version       int
	PrivateKey    []byte
	NamedCurveOID asn1.ObjectIdentifier `asn1:"optional,explicit,tag:0"`
}

// Bytes serializes the key as ML-DSA seed || ECPrivateKey (draft §4.2).
func (k *PrivateKey) Bytes() ([]byte, error) {
	d, err := k.ec.Bytes()
	if err != nil {
		return nil, err
	}
	der, err := asn1.Marshal(ecPrivateKey{Version: 1, PrivateKey: d, NamedCurveOID: oidP384})
	if err != nil {
		return nil, err
	}
	return append(k.ml.Bytes(), der...), nil
}

// NewPrivateKey decodes a serialized composite private key (draft §4.2).
func NewPrivateKey(alg string, raw []byte) (*PrivateKey, error) {
	a, ok := compositeAlgs[alg]
	if !ok {
		return nil, fmt.Errorf("license: unsupported key algorithm %q", alg)
	}
	if len(raw) <= mldsaSeedSize {
		return nil, errors.New("license: private key too short")
	}
	ml, err := mldsa.NewPrivateKey(a.params, raw[:mldsaSeedSize])
	if err != nil {
		return nil, fmt.Errorf("license: ML-DSA private key: %w", err)
	}
	var e ecPrivateKey
	rest, err := asn1.Unmarshal(raw[mldsaSeedSize:], &e)
	if err != nil || len(rest) != 0 || e.Version != 1 || !e.NamedCurveOID.Equal(oidP384) {
		return nil, errors.New("license: P-384 private key is not a valid ECPrivateKey")
	}
	ec, err := ecdsa.ParseRawPrivateKey(elliptic.P384(), e.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("license: P-384 private key: %w", err)
	}
	return &PrivateKey{Alg: alg, ml: ml, ec: ec}, nil
}

// messageRepresentative builds M' = Prefix || Label || len(ctx) || ctx || SHA-512(M).
func messageRepresentative(a compositeAlg, m, ctx []byte) ([]byte, error) {
	if len(ctx) > 255 {
		return nil, errors.New("license: context longer than 255 bytes")
	}
	h := sha512.Sum512(m)
	var b bytes.Buffer
	b.WriteString(compositePrefix)
	b.WriteString(a.label)
	b.WriteByte(byte(len(ctx))) // #nosec G115 -- len(ctx) <= 255, checked above
	b.Write(ctx)
	b.Write(h[:])
	return b.Bytes(), nil
}

// sign is Composite-ML-DSA.Sign(sk, m, ctx) (draft §3.2).
func (k *PrivateKey) sign(m, ctx []byte) ([]byte, error) {
	a := compositeAlgs[k.Alg]
	mp, err := messageRepresentative(a, m, ctx)
	if err != nil {
		return nil, err
	}
	mlSig, err := k.ml.Sign(nil, mp, &mldsa.Options{Context: a.label})
	if err != nil {
		return nil, err
	}
	h := sha512.Sum384(mp)
	ecSig, err := ecdsa.SignASN1(rand.Reader, k.ec, h[:])
	if err != nil {
		return nil, err
	}
	return append(mlSig, ecSig...), nil
}

// verify is Composite-ML-DSA.Verify(pk, m, sig, ctx) (draft §3.3). Both
// components are always checked; either failing is ErrBadSignature.
func (p *PublicKey) verify(m, ctx, sig []byte) error {
	a, ok := compositeAlgs[p.Alg]
	if !ok {
		return ErrWrongKeyAlgorithm
	}
	n := a.params.SignatureSize()
	if len(sig) <= n || !strictECDSASig(sig[n:]) {
		return ErrFormat
	}
	mp, err := messageRepresentative(a, m, ctx)
	if err != nil {
		return err
	}
	mlErr := mldsa.Verify(p.ml, mp, sig[:n], &mldsa.Options{Context: a.label})
	h := sha512.Sum384(mp)
	ecOK := ecdsa.VerifyASN1(p.ec, h[:], sig[n:])
	if mlErr != nil || !ecOK {
		return ErrBadSignature
	}
	return nil
}

// strictECDSASig accepts only a DER Ecdsa-Sig-Value with positive R and S
// and nothing after it, so a licence's signature has exactly one valid
// encoding. encoding/asn1 already refuses non-minimal integers and lengths
// and indefinite lengths (probe of 2026-12-16; TestStrictECDSASig).
func strictECDSASig(der []byte) bool {
	if len(der) > maxP384SigDER {
		return false
	}
	var v struct{ R, S *big.Int }
	rest, err := asn1.Unmarshal(der, &v)
	return err == nil && len(rest) == 0 && v.R != nil && v.S != nil && v.R.Sign() > 0 && v.S.Sign() > 0
}

// MarshalPublicKey encodes a public key as PEM: composite keys as
// "LIBREKEY PUBLIC KEY" with an Algorithm header, v1 keys as PKIX.
func MarshalPublicKey(p *PublicKey) []byte {
	if p.Alg == AlgEd25519 {
		der, _ := x509.MarshalPKIXPublicKey(p.ed)
		return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	}
	return pem.EncodeToMemory(&pem.Block{Type: pemPublic, Headers: map[string]string{pemAlgHdr: p.Alg}, Bytes: p.raw})
}

// MarshalPrivateKey encodes a composite private key as PEM.
func MarshalPrivateKey(k *PrivateKey) ([]byte, error) {
	raw, err := k.Bytes()
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: pemPrivate, Headers: map[string]string{pemAlgHdr: k.Alg}, Bytes: raw}), nil
}

// ParsePrivateKey decodes a "LIBREKEY PRIVATE KEY" PEM block.
func ParsePrivateKey(data []byte) (*PrivateKey, error) {
	b, _ := pem.Decode(data)
	if b == nil || b.Type != pemPrivate {
		return nil, errors.New("license: no LIBREKEY PRIVATE KEY block")
	}
	return NewPrivateKey(b.Headers[pemAlgHdr], b.Bytes)
}

// ParsePublicKeys decodes one or more PEM public keys: composite
// ("LIBREKEY PUBLIC KEY") and v1 Ed25519 (PKIX "PUBLIC KEY").
func ParsePublicKeys(data []byte) ([]*PublicKey, error) {
	var out []*PublicKey
	for {
		var b *pem.Block
		b, data = pem.Decode(data)
		if b == nil {
			break
		}
		var p *PublicKey
		var err error
		switch b.Type {
		case pemPublic:
			p, err = NewPublicKey(b.Headers[pemAlgHdr], b.Bytes)
		case "PUBLIC KEY":
			var k any
			if k, err = x509.ParsePKIXPublicKey(b.Bytes); err == nil {
				ed, ok := k.(ed25519.PublicKey)
				if !ok {
					return nil, errors.New("license: PKIX public key is not Ed25519")
				}
				p, err = NewEd25519PublicKey(ed)
			}
		default:
			err = fmt.Errorf("license: unexpected PEM block %q", b.Type)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, errors.New("license: no public keys found")
	}
	return out, nil
}
