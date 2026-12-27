# LibreDVT from this tree for the cross-check: same base image, pinned
# Python packages, worker and Go code as deploy/docker/Dockerfile.dvt, but
# without its Debian package upgrades and the DICOM standard download (both
# need hosts this test machine cannot reach). OpenSSL is therefore the base
# image's 3.5.9, not 3.5.10. Not shipped.
FROM python:3.12-slim-trixie@sha256:5b5fe805d367f8f5a359ded6ab2652b7f9a206453ee6ee789c0045ba6ec15016
COPY requirements.txt /opt/libredvt/worker/requirements.txt
RUN --mount=type=secret,id=ca,target=/run/ca.pem,required=false \
    if [ -s /run/ca.pem ]; then export PIP_CERT=/run/ca.pem; fi; \
    pip install -q --no-cache-dir --no-deps -r /opt/libredvt/worker/requirements.txt
COPY libredvt_worker.py /opt/libredvt/worker/libredvt_worker.py
COPY libredvt /usr/local/bin/libredvt
RUN useradd --system --uid 10001 --home-dir /var/lib/libredvt libredvt && mkdir -p /var/lib/libredvt && chown 10001 /var/lib/libredvt
ENV LIBRE_DVT_DATA=/var/lib/libredvt LIBRE_DVT_EDITION=2026d PYTHONDONTWRITEBYTECODE=1
USER 10001
ENTRYPOINT ["/usr/local/bin/libredvt"]
