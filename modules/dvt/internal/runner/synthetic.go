package runner

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"
)

const (
	// runtimeArc is the default UID arc of everything LibreDVT creates while
	// it runs (docs/qms/uid-registry.md, decision-log entry 58, DVT-SRS-193).
	runtimeArc = "1.3.6.1.4.1.67686.9.3.1000"
	// testMarker is the family name of every synthetic patient.
	testMarker = "LIBREDVT"
	// maxSH is the length of Accession Number and Study ID (PS3.5 6.2, VR SH).
	maxSH = 16
	// maxArc leaves 20 digits, a 64-bit random number, of a UID's 64 characters.
	maxArc = 64 - 1 - 20
)

// TestIDs are the settings test_ids: where the identifiers of synthetic data
// come from (DVT-SRS-226, -228).
type TestIDs struct {
	Prefix string `yaml:"prefix" env:"LIBRE_DVT_TEST_ID_PREFIX"`
	First  Number `yaml:"first" env:"LIBRE_DVT_TEST_ID_FIRST"`
	Last   Number `yaml:"last" env:"LIBRE_DVT_TEST_ID_LAST"`
	UIDArc string `yaml:"uid_arc" env:"LIBRE_DVT_TEST_UID_ARC"`
}

// Number is a decimal number. YAML would read 0100 as octal 64.
type Number int64

// UnmarshalYAML reads the number as it is written.
func (n *Number) UnmarshalYAML(node *yaml.Node) error {
	v, err := strconv.ParseInt(node.Value, 10, 64)
	if err != nil {
		return fmt.Errorf("line %d: %q is not a whole number", node.Line, node.Value)
	}
	*n = Number(v)
	return nil
}

// DefaultTestIDs are the settings of an installation that sets none.
func DefaultTestIDs() TestIDs {
	return TestIDs{Prefix: "TEST-", First: 1, Last: 99999999, UIDArc: runtimeArc}
}

var (
	prefixRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	letterRE = regexp.MustCompile(`[A-Za-z]`)
	arcRE    = regexp.MustCompile(`^[0-2](\.(0|[1-9][0-9]*)){2,}$`)
	smallRE  = regexp.MustCompile(`^[01]\.[1-3]?[0-9]\.`)
)

// under reports whether uid is arc or lies below it.
func under(uid, arc string) bool { return uid == arc || strings.HasPrefix(uid, arc+".") }

// Check refuses settings that cannot give valid identifiers, or that give
// identifiers which look like production ones (DVT-SRS-226, -228).
func (c TestIDs) Check() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("test_ids: "+format, a...)) }
	if !prefixRE.MatchString(c.Prefix) || !letterRE.MatchString(c.Prefix) {
		bad("prefix %q must hold a letter, start with a letter or digit, and use only A-Z, a-z, 0-9, - and _", c.Prefix)
	}
	if c.First < 1 || c.Last < c.First {
		bad("first (%d) must be at least 1 and last (%d) not below it", c.First, c.Last)
	} else if n := len(c.format(c.Last)); n > maxSH {
		bad("prefix %q with last %d makes %d characters; Accession Number and Study ID hold %d", c.Prefix, c.Last, n, maxSH)
	}
	switch arc := c.UIDArc; {
	case !arcRE.MatchString(arc) || arc[0] != '2' && !smallRE.MatchString(arc):
		bad("uid_arc %q is not a UID arc of at least three numbers (digits and periods, no leading zeros)", arc)
	case len(arc) > maxArc:
		bad("uid_arc has %d characters; at most %d leave room for a unique number", len(arc), maxArc)
	case under(arc, "1.2.840.10008"):
		bad("uid_arc %s belongs to the DICOM standard", arc)
	case under(arc, "1.3.6.1.4.1.67686") && !under(arc, runtimeArc):
		bad("uid_arc %s belongs to Libre Systems and is not for synthetic data; use %s or an arc of your own", arc, runtimeArc)
	}
	return errors.Join(errs...)
}

// format writes a number as an identifier, with as many digits as Last.
func (c TestIDs) format(n Number) string {
	return fmt.Sprintf("%s%0*d", c.Prefix, len(strconv.FormatInt(int64(c.Last), 10)), n)
}

// newUID makes a UID that is unique within and across runs: 120 random bits
// under the arc, or 64 when the arc is too long for that (DVT-SRS-193).
func (c TestIDs) newUID() string {
	bits := uint(120)
	if len(c.UIDArc)+1+37 > 64 { // 2^120 has 37 digits
		bits = 64
	}
	return c.UIDArc + "." + randomDigits(bits)
}

// span is a range of numbers already given out, both ends included.
type span struct {
	From Number `json:"from"`
	To   Number `json:"to"`
}

// lowestFree returns the lowest number of first to last outside the used
// spans, which are sorted and do not touch.
func lowestFree(used []span, first, last Number) (Number, bool) {
	n := first
	for _, s := range used {
		if s.From <= n && n <= s.To {
			n = s.To + 1
		}
	}
	return n, n <= last
}

// markUsed adds n to the spans and joins the ones that touch.
func markUsed(used []span, n Number) []span {
	used = append(used, span{n, n})
	slices.SortFunc(used, func(a, b span) int { return cmp.Compare(a.From, b.From) })
	out := used[:1]
	for _, s := range used[1:] {
		if e := &out[len(out)-1]; s.From <= e.To+1 {
			e.To = max(e.To, s.To)
		} else {
			out = append(out, s)
		}
	}
	return out
}

// testIDFile records the numbers given out, by prefix, in the data directory.
const testIDFile = "test-ids.json"

// next gives out the lowest number not used before and records it in dir
// before it returns. It never gives a number twice: when the range is used up
// or the record cannot be read or written, it returns an error (DVT-SRS-227).
func (c TestIDs) next(dir string) (id string, err error) {
	path := filepath.Join(dir, testIDFile)
	defer func() {
		if err != nil {
			err = fmt.Errorf("no test ID: %w", err)
		}
	}()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	// The lock also keeps out another LibreDVT process with this directory.
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- fixed name in the data directory
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", err
	}
	used := map[string][]span{}
	b, err := os.ReadFile(path) // #nosec G304 -- fixed name in the data directory
	if err == nil {
		err = json.Unmarshal(b, &used)
		if err == nil && used == nil {
			err = errors.New("no record in it")
		}
		if err != nil {
			return "", fmt.Errorf("%s is damaged: %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	n, ok := lowestFree(used[c.Prefix], c.First, c.Last)
	if !ok {
		return "", fmt.Errorf("every number from %s to %s is used; set another range or prefix in test_ids", c.format(c.First), c.format(c.Last))
	}
	used[c.Prefix] = markUsed(used[c.Prefix], n)
	if b, err = json.Marshal(used); err != nil {
		return "", err
	}
	if err := replaceFile(path, b); err != nil {
		return "", err
	}
	return c.format(n), nil
}

// replaceFile writes a file so that a crash leaves the old or the new one.
func replaceFile(path string, b []byte) error {
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- fixed name in the data directory
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// randomDigits is a random number of the given bits, in decimal.
func randomDigits(bits uint) string {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), bits))
	if err != nil {
		panic("no random numbers: " + err.Error()) // crypto/rand never returns an error on a supported system
	}
	return n.String()
}

// hasMarker reports whether a Patient's Name has the test marker.
func hasMarker(name string) bool {
	family, _, _ := strings.Cut(strings.SplitN(name, "=", 2)[0], "^")
	return strings.EqualFold(strings.TrimSpace(family), testMarker)
}
