#!/bin/bash
# DCM-SRS-103 mutation check (issue #56): each mutant must make the -gen-cert
# tests fail. Run from the repository root; the file is restored after each.
F=modules/dicom/cmd/libredcm/gencert.go
cp "$F" "$F.orig"; SUM=$(sha256sum < "$F")
mut() { # name sed-expression
  cp "$F.orig" "$F"; sed -i "$2" "$F"
  if cmp -s "$F" "$F.orig"; then echo "$1: INVALID (no change)"; return; fi
  if rws-go test -count=1 -run TestGenCert ./modules/dicom/cmd/libredcm/ >/tmp/mut.out 2>&1; then echo "$1: SURVIVED"
  elif grep -q "build failed" /tmp/mut.out; then echo "$1: INVALID (does not compile) :: $(grep -m1 'error' /tmp/mut.out)"
  else echo "$1: killed :: $(grep -m1 -E -- '--- FAIL' /tmp/mut.out | sed 's/^ *//') $(grep -m1 -E 'gencert_test.go:[0-9]+:' /tmp/mut.out | sed 's/^ *//')"; fi
}
mut M1-p256-default      's/elliptic.P384()/elliptic.P256()/'
mut M2-rsa-2048          's/rsa.GenerateKey(rand.Reader, 3072)/rsa.GenerateKey(rand.Reader, 2048)/'
mut M3-rsa-sha256        's/x509.SHA384WithRSA/x509.SHA256WithRSA/'
mut M4-ecdsa-sha256      's/x509.ECDSAWithSHA384/x509.ECDSAWithSHA256/'
mut M5-accept-p256       's/case "", certKeyP384, certKeyRSA3072:/case "", certKeyP384, certKeyRSA3072, "p256":/'
mut M6-no-early-check   '/Check the key type before anything else/,+4d'
cp "$F.orig" "$F"; rm -f "$F.orig"
[ "$(sha256sum < "$F")" = "$SUM" ] && echo "restored: identical to the file before the run" || echo "restored: DIFFERENT"
