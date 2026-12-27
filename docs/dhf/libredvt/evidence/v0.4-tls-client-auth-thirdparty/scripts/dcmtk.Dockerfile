# Test-only peer and reference client: DCMTK 3.7.0 on OpenSSL 3.5.10 from
# conda-forge. Not shipped. The optional secret "ca" is a CA bundle for a
# build behind a TLS-inspecting proxy.
FROM mambaorg/micromamba@sha256:e1476182cd40eb1f7c0cfae4adec9bfd78f3d7f05c61368306abfdc8939c1198
USER root
RUN --mount=type=secret,id=ca,target=/run/ca.pem,required=false \
    if [ -s /run/ca.pem ]; then export MAMBA_SSL_VERIFY=/run/ca.pem; fi; \
    micromamba create -y -q -p /opt/dcmtk --override-channels -c conda-forge dcmtk=3.7.0 openssl=3.5.10 && micromamba clean -aqy
ENV PATH=/opt/dcmtk/bin:/usr/bin:/bin DCMDICTPATH=/opt/dcmtk/share/dcmtk-3.7.0/dicom.dic
ENTRYPOINT []
