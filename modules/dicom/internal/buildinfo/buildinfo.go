// Package buildinfo holds LibreDCM's build identification. It is the one
// source of truth for the version: `-version`, `/version`, the licence check,
// the control API and the DICOM Implementation Class UID and Version Name
// (DCM-SRS-057, DCM-SRS-102) all read it.
//
// Both values are set at build time:
//
//	go build -ldflags "-X github.com/mulcahyio/libre-rws/modules/dicom/internal/buildinfo.Version=0.2.0 \
//	  -X github.com/mulcahyio/libre-rws/modules/dicom/internal/buildinfo.BuildDate=2026-11-18" ./modules/dicom/cmd/libredcm
package buildinfo

import "github.com/mulcahyio/libre-rws/platform/dicomuid"

// Version is the release version without the leading "v" (e.g.
// "0.2.0-beta.1"). Builds without one report "dev".
var Version = "dev"

// BuildDate is the release date, YYYY-MM-DD, checked against a licence's
// update period. Empty for development builds.
var BuildDate = ""

// Implementation returns LibreDCM's DICOM Implementation Class UID and
// Implementation Version Name for this build (DCM-SRS-102,
// docs/qms/uid-registry.md §4): 1.3.6.1.4.1.67686.1.1.1.<major>.<minor> and
// LIBREDCM_<major>_<minor> for a release, 1.3.6.1.4.1.67686.1.1.1.0.0 and
// LIBREDCM_DEV for a development build (decision 2 of 2026-12-01,
// docs/dhf/libredvt/decision-log.md).
func Implementation() (classUID, versionName string) {
	return dicomuid.Implementation(dicomuid.LibreDCM, Version)
}
