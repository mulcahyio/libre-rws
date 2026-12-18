# Test-only cross-check peer for LibreDVT 0.3.0-rc.1 (issue #91, card L4g):
# DCMTK from Debian trixie, linked against trixie's OpenSSL 3.5 (v0.3 plan,
# scope item 1: "Rebuild the DCMTK cross-check peer on OpenSSL 3.5 as well").
# Not shipped; built by scripts/pq-crosscheck.sh.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends dcmtk \
    && rm -rf /var/lib/apt/lists/*
