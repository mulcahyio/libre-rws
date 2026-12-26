package runner

import (
	"crypto/rand"
	"math/big"
	"strings"
)

const (
	// runtimeArc is the UID arc of everything LibreDVT creates while it runs
	// (docs/qms/uid-registry.md, decision-log entry 58, DVT-SRS-193).
	runtimeArc = "1.3.6.1.4.1.67686.9.3.1000"
	// testMarker is the family name of every synthetic patient.
	testMarker = "LIBREDVT"
)

// randomDigits is a random number of the given bits, in decimal.
func randomDigits(bits uint) string {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), bits))
	if err != nil {
		panic("no random numbers: " + err.Error()) // crypto/rand never returns an error on a supported system
	}
	return n.String()
}

// newUID makes a UID that is unique within and across runs: 120 random bits
// under the arc, at most 64 characters (DVT-SRS-193).
func newUID() string { return runtimeArc + "." + randomDigits(120) }

// hasMarker reports whether a Patient's Name has the test marker.
func hasMarker(name string) bool {
	family, _, _ := strings.Cut(strings.SplitN(name, "=", 2)[0], "^")
	return strings.EqualFold(strings.TrimSpace(family), testMarker)
}
