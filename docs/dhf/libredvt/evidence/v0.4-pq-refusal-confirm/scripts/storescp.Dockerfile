# Test-only peer: dcm4che 5.35.1 tools with their Java replaced by the one of
# the image given in JDK. Not shipped.
ARG JDK
FROM ${JDK} AS jdk
RUN mv "$JAVA_HOME" /jdk
FROM dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce
COPY --from=jdk /jdk /opt/jdk
ENV JAVA_HOME=/opt/jdk
