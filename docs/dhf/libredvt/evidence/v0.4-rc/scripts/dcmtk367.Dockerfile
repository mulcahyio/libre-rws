# Test-only peer: DCMTK 3.6.7 on Debian bookworm (OpenSSL 3.0), as the
# rws-e2e-dcmtk image of earlier LibreDVT validations. Not shipped.
FROM debian:bookworm-slim
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends dcmtk && rm -rf /var/lib/apt/lists/*
