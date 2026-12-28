// Package dvt holds the known-risks document of LibreDVT. The document is
// compiled into the program, so the two can never be of different versions
// (DVT-SRS-280, -281).
package dvt

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"
)

// KnownRisksText is modules/dvt/KNOWN-RISKS.md.
//
//go:embed KNOWN-RISKS.md
var KnownRisksText string

// Risk is one row of the document.
type Risk struct{ ID, Level, Description, Mitigation string }

// Span is a piece of text: plain, bold, or a link when URL is set.
type Span struct {
	Text, URL string
	Bold      bool
}

// Block is a heading, a paragraph, a list or a risk table; one field is set.
type Block struct {
	Heading   string
	Paragraph []Span
	List      [][]Span
	Risks     []Risk
}

// KnownRisks is the parsed document.
type KnownRisks struct {
	Title, Version string
	Blocks         []Block
}

var (
	riskHeader = "| ID | Risk level | Description | Possible future mitigation |"
	riskID     = regexp.MustCompile(`^KR-\d{2}$`)
	inline     = regexp.MustCompile(`\*\*([^*]+)\*\*|\[([^\]]+)\]\((https://[^)\s]+)\)`)
	release    = regexp.MustCompile(`^(\d+\.\d+\.\d+)(-rc\.\d+)?$`)
	docVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

func spans(s string) []Span {
	s = strings.ReplaceAll(s, "`", "")
	var out []Span
	at := 0
	for _, m := range inline.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > at {
			out = append(out, Span{Text: s[at:m[0]]})
		}
		if m[2] >= 0 {
			out = append(out, Span{Text: s[m[2]:m[3]], Bold: true})
		} else {
			out = append(out, Span{Text: s[m[4]:m[5]], URL: s[m[6]:m[7]]})
		}
		at = m[1]
	}
	if at < len(s) {
		out = append(out, Span{Text: s[at:]})
	}
	return out
}

// ParseKnownRisks reads the document. It accepts only the few Markdown forms
// the document uses and refuses an incomplete risk, so a faulty document stops
// the build and the start instead of showing a user half a list.
func ParseKnownRisks(text string) (*KnownRisks, error) {
	d := &KnownRisks{}
	seen := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	bad := func(i int, why string) error { return fmt.Errorf("KNOWN-RISKS.md line %d: %s", i+1, why) }
	for i := 0; i < len(lines); {
		l := strings.TrimSpace(lines[i])
		switch {
		case l == "":
			i++
		case strings.HasPrefix(l, "# "):
			if d.Title != "" {
				return nil, bad(i, "second title")
			}
			d.Title = l[2:]
			i++
		case strings.HasPrefix(l, "Applies to: LibreDVT "):
			d.Version = strings.TrimPrefix(l, "Applies to: LibreDVT ")
			i++
		case strings.HasPrefix(l, "## "):
			d.Blocks = append(d.Blocks, Block{Heading: l[3:]})
			i++
		case strings.HasPrefix(l, "- "):
			var b Block
			for ; i < len(lines) && strings.HasPrefix(lines[i], "- "); i++ {
				b.List = append(b.List, spans(strings.TrimSpace(lines[i][2:])))
			}
			d.Blocks = append(d.Blocks, b)
		case strings.HasPrefix(l, "|"):
			if l != riskHeader || i+1 >= len(lines) || strings.Trim(lines[i+1], "|- ") != "" {
				return nil, bad(i, "a table must start with "+riskHeader)
			}
			var b Block
			for i += 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				c := strings.Split(strings.Trim(strings.TrimSpace(lines[i]), "|"), "|")
				if len(c) != 4 {
					return nil, bad(i, "a risk needs 4 columns")
				}
				for j := range c {
					c[j] = strings.TrimSpace(strings.ReplaceAll(c[j], "`", ""))
					if c[j] == "" {
						return nil, bad(i, "empty column")
					}
				}
				if !riskID.MatchString(c[0]) || seen[c[0]] {
					return nil, bad(i, "ID "+c[0]+" is not of the form KR-01 or is used twice")
				}
				if c[1] != "High" && c[1] != "Medium" && c[1] != "Low" {
					return nil, bad(i, "risk level must be High, Medium or Low")
				}
				seen[c[0]] = true
				b.Risks = append(b.Risks, Risk{c[0], c[1], c[2], c[3]})
			}
			d.Blocks = append(d.Blocks, b)
		default:
			var p []string
			for ; i < len(lines) && strings.TrimSpace(lines[i]) != ""; i++ {
				p = append(p, strings.TrimSpace(lines[i]))
			}
			d.Blocks = append(d.Blocks, Block{Paragraph: spans(strings.Join(p, " "))})
		}
	}
	switch {
	case d.Title == "":
		return nil, fmt.Errorf("KNOWN-RISKS.md: no title")
	case !docVersion.MatchString(d.Version):
		return nil, fmt.Errorf("KNOWN-RISKS.md: no line %q", "Applies to: LibreDVT x.y.z")
	case len(seen) == 0:
		return nil, fmt.Errorf("KNOWN-RISKS.md: no risk listed")
	}
	return d, nil
}

// CheckRelease reports an error when version is a release or a release
// candidate and the document was written for another one (DVT-SRS-283).
// Development versions are not checked.
func (d *KnownRisks) CheckRelease(version string) error {
	if m := release.FindStringSubmatch(version); m != nil && m[1] != d.Version {
		return fmt.Errorf("KNOWN-RISKS.md applies to LibreDVT %s, not to %s: review it for this release", d.Version, version)
	}
	return nil
}
