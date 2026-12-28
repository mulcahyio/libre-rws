package main

import (
	"fmt"
	"io"

	"github.com/mulcahyio/libre-rws/modules/dvt"
)

// risksCmd prints the known-risks document. With -check it only checks that
// the document is complete and belongs to this version (DVT-SRS-283).
func risksCmd(args []string, stdout, stderr io.Writer) int {
	check := len(args) == 1 && args[0] == "-check"
	if len(args) > 0 && !check {
		fmt.Fprintln(stderr, "usage: libredvt risks [-check]")
		return 2
	}
	d, err := dvt.ParseKnownRisks(dvt.KnownRisksText)
	if err == nil && check {
		err = d.CheckRelease(version)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if check {
		fmt.Fprintf(stdout, "known risks: LibreDVT %s, checked for %s\n", d.Version, version)
		return 0
	}
	fmt.Fprint(stdout, dvt.KnownRisksText)
	return 0
}
