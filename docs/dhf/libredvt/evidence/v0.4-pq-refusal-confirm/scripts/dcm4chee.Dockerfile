# Test-only peer: dcm4chee-arc-light 5.36.0 (WildFly 42) with its Java 21
# replaced by the Corretto image given in JDK. Not shipped.
ARG JDK
FROM ${JDK} AS jdk
RUN mv "$JAVA_HOME" /jdk
FROM dcm4che/dcm4chee-arc-psql:5.36.0
COPY --from=jdk /jdk /opt/jdk
ENV JAVA_HOME=/opt/jdk TRUSTSTORE=/opt/jdk/lib/security/cacerts
