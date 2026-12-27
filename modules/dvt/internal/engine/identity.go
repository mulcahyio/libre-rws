package engine

import (
	"fmt"
	"regexp"
	"strconv"
)

// LibreDVT's DICOM identification under the Libre Systems UID root
// (docs/qms/uid-registry.md): product arc 1.3.6.1.4.1.67686.1.3, Implementation
// Class UID 1.3.6.1.4.1.67686.1.3.1.<major>.<minor>, Implementation Version
// Name LIBREDVT_<major>_<minor> for a release and LIBREDVT_DEV for a
// development build (DVT-SRS-158; decision 2 of 2026-12-01 in
// docs/dhf/libredvt/decision-log.md). This is LibreDVT's own copy of the
// rule: it must not share code with LibreDCM (DVT-SRS-080).
const implementationArc = "1.3.6.1.4.1.67686.1.3.1"

// devVersionName is the Implementation Version Name of a build without a
// release version.
const devVersionName = "LIBREDVT_DEV"

// dvtVersionRE matches the version of a release tag: MAJOR.MINOR[.PATCH],
// with a numbered alpha, beta or rc suffix if any (docs/qms/uid-registry.md §4).
var dvtVersionRE = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)(?:-(?:alpha|beta|rc)\.(?:0|[1-9][0-9]*))?)?$`)

// Implementation returns the Implementation Class UID and Version Name for a
// LibreDVT build version. A version that is not that of a release tag ("dev",
// "ci", "0.4.0-dev", "0.4.0-3-gabc123", a local build), has a part above 999 (the Version Name must
// fit VR SH, 16 characters) or is 0.0 (never released) is a development
// build: Class UID …1.3.1.0.0 and Version Name LIBREDVT_DEV, so it can never
// be mistaken for a release.
func Implementation(version string) (classUID, versionName string) {
	if m := dvtVersionRE.FindStringSubmatch(version); m != nil {
		a, err1 := strconv.Atoi(m[1])
		b, err2 := strconv.Atoi(m[2])
		if err1 == nil && err2 == nil && a <= 999 && b <= 999 && (a != 0 || b != 0) {
			return fmt.Sprintf("%s.%d.%d", implementationArc, a, b), fmt.Sprintf("LIBREDVT_%d_%d", a, b)
		}
	}
	return implementationArc + ".0.0", devVersionName
}

// peerArgs is the worker argument vector for a network command: the peer
// and LibreDVT's own identification, which the worker sends in every
// association and writes in every Part 10 file it receives.
func (c Config) peerArgs(p Peer, cmd string) []string {
	uid, name := Implementation(c.Version)
	return append(append(p.args(cmd), "--impl-uid", uid, "--impl-version", name), p.TLS.args()...)
}
