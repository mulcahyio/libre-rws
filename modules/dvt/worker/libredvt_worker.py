# SPDX-License-Identifier: Apache-2.0
"""LibreDVT engine worker.

Runs one DICOM job per process and prints exactly one JSON document on
stdout. The Go side (modules/dvt/internal/engine) decides verdicts; this
worker only reports what it observed. A failed DICOM check is a normal
result (exit 0); a non-zero exit means the worker itself failed, which Go
reports as an engine error (DVT-SRS-007).

LibreDVT must stay independent of LibreDCM's DICOM libraries
(DVT-SRS-080): everything here uses pydicom, pynetdicom and
dicom-validator.

Commands:
  versions
  probe FILE...
  iod --standard-path DIR --edition ED FILE...
  echo   TARGET-ARGS
  store  TARGET-ARGS FILE...
  find   TARGET-ARGS --study UID...
  mwl    TARGET-ARGS [--station-aet A --start-date D[-D] --start-time T-T --modality M --patient-id I
         --patient-name N --performing-physician N] [--max-items N] [--expect KEY=VALUE]... [--mask-values]
         [--profile ihe-rad-5] [--orders]
  mpps   TARGET-ARGS   (the request is a JSON document on standard input)
  move   TARGET-ARGS --dest-aet AE --scp-port N --out DIR --study UID...
  reject TARGET-ARGS
  compare --sent FILE... --received DIR
  associate TARGET-ARGS --context AS;TS1,TS2[;ROLES]... [--async-ops I,P]
  tls-probe TARGET-ARGS --mode plaintext|tls_version|no_client_cert [--tls-version 1.0|1.1]
TARGET-ARGS: --host H --port N --called-aet AE --calling-aet AE --timeout SECONDS
             [--impl-uid UID --impl-version NAME]  (LibreDVT's DICOM identification, DVT-SRS-082)
             [--tls --tls-min 1.2|1.3 --ca-file F --server-name N --client-cert F --client-key F]
             (tls-probe takes no client certificate: a probe never carries credentials, DVT-SRS-106)
move also takes [--scp-tls-cert F --scp-tls-key F --scp-client-cert required|optional]: the
built-in Storage SCP then listens with TLS and checks the target's client certificate
against --ca-file (DVT-SRS-108).

Secrets (client private keys) reach the worker only as file paths; the worker
never prints their contents (DVT-SRS-153, DVT-SRS-107).
"""
import argparse
import datetime
import hashlib
import ipaddress
import json
import logging
import os
import re
import socket
import ssl
import struct
import sys
import threading
import time
import urllib.error
import urllib.request

# Nothing is logged to stderr: the root logger gets a null handler, and
# pynetdicom's errors are captured (TLS failures are reported as facts).
logging.root.addHandler(logging.NullHandler())
logging.getLogger("pydicom").setLevel(logging.CRITICAL + 1)

WORKER_VERSION = "0.2.0"


def out(doc):
    tls = globals().get("_TLS") or {}
    if tls.get("used"):  # v0.1 network commands over TLS (DVT-SRS-107)
        if tls.get("facts"):
            doc.setdefault("tls", tls["facts"])
        if tls.get("error"):
            doc.setdefault("tls_error", tls["error"])
    json.dump(doc, sys.stdout, sort_keys=True)
    sys.stdout.write("\n")


# ---------------------------------------------------------------- versions

def cmd_versions(args):
    import pydicom
    import pynetdicom
    from importlib.metadata import version

    doc = {
        "worker": WORKER_VERSION,
        "python": sys.version.split()[0],
        "pydicom": pydicom.__version__,
        "pynetdicom": pynetdicom.__version__,
        "dicom-validator": version("dicom-validator"),
    }
    if args.standard_path and args.edition:
        doc["standard-edition"] = args.edition if _edition_present(args.standard_path, args.edition) else "missing"
    # DVT-SRS-160: record the OpenSSL library the worker's TLS uses, the
    # openssl command-line tool (probe engine, DVT-SRS-165) and the TLS groups
    # they support, so every result shows which post-quantum groups existed.
    doc["openssl-library"] = ssl.OPENSSL_VERSION
    doc["openssl-tool"] = _openssl_tool("version")
    doc["openssl-tls-groups"] = _openssl_tool("list", "-tls-groups")
    doc["openssl-tls12-groups"] = _openssl_tool("list", "-tls-groups", "-tls1_2")
    out(doc)


OPENSSL_BIN = "/usr/bin/openssl"


def _openssl_tool(*argv):
    """Run the openssl tool with a fixed argument vector (no shell, bounded
    time and output). Failures are reported as "unavailable: ...", never
    hidden (DVT-SRS-008)."""
    import subprocess

    try:
        r = subprocess.run([OPENSSL_BIN, *argv], capture_output=True, text=True,
                           timeout=10, check=False, env={"PATH": "/usr/bin:/bin"})
    except (OSError, subprocess.SubprocessError) as e:
        return "unavailable: " + type(e).__name__
    if r.returncode != 0:
        return "unavailable: exit %d" % r.returncode
    text = r.stdout.strip()
    if not text or len(text) > 4096:
        return "unavailable: unexpected output"
    return text.splitlines()[0]


def _edition_present(path, edition):
    return os.path.isdir(os.path.join(path, edition, "json"))


# ---------------------------------------------------------------- probe

def _read(path, pixels=False):
    import pydicom
    from pydicom.errors import InvalidDicomError

    try:
        return pydicom.dcmread(path, stop_before_pixels=not pixels), None
    except InvalidDicomError:
        return None, "not a DICOM file"
    except Exception as e:  # unreadable, truncated, permission...
        return None, f"cannot read: {e.__class__.__name__}: {e}"


def probe_one(path):
    ds, err = _read(path)
    if ds is None:
        return {"file": path, "dicom": False, "error": err}
    meta = getattr(ds, "file_meta", None)
    return {
        "file": path,
        "dicom": True,
        "sop_class_uid": str(ds.get("SOPClassUID", "")),
        "sop_instance_uid": str(ds.get("SOPInstanceUID", "")),
        "study_instance_uid": str(ds.get("StudyInstanceUID", "")),
        "series_instance_uid": str(ds.get("SeriesInstanceUID", "")),
        "transfer_syntax_uid": str(getattr(meta, "TransferSyntaxUID", "")) if meta else "",
    }


def cmd_probe(args):
    out({"files": [probe_one(f) for f in args.files]})


# ---------------------------------------------------------------- iod

def cmd_iod(args):
    from dicom_validator.spec_reader.edition_reader import EditionReader
    from dicom_validator.validator.dicom_file_validator import DicomFileValidator
    from dicom_validator.validator.error_handler import (
        NullValidationResultHandler,
        ValidationResultFormatter,
    )
    from dicom_validator.validator.validation_result import ErrorCode, Status

    if not _edition_present(args.standard_path, args.edition):
        print(f"standard edition {args.edition} not found in {args.standard_path}", file=sys.stderr)
        sys.exit(3)
    # load_dicom_info reads the local JSON only: no network at runtime (DVT-SRS-064).
    info = EditionReader(args.standard_path).load_dicom_info(args.edition)
    validator = DicomFileValidator(info, error_handler=NullValidationResultHandler())
    fmt = ValidationResultFormatter(info.dictionary)
    files = []
    for path in args.files:
        res = validator.validate_file(path)[path]
        entry = {"file": path, "status": res.status.name, "findings": []}
        if res.status not in (Status.Passed, Status.Failed):
            entry["findings"].append({"severity": "error", "message": fmt.failed_validation_message(res)})
        for module, tag_errors in sorted(res.module_errors.items()):
            for tag, err in sorted(tag_errors.items(), key=lambda kv: kv[0]):
                if not err.is_error():
                    continue
                name = info.dictionary.get(str(tag.tag), {}).get("name", "")
                path_str = str(tag)
                # Attributes outside the IOD's modules (standard extended SOP
                # class, trailing padding) do not fail the file in
                # dicom-validator either; dciodvfy reports them as warnings.
                sev = "warning" if err.code == ErrorCode.TagUnexpected else "error"
                entry["findings"].append({
                    "severity": sev,
                    "module": module,
                    "tag": path_str,
                    "attribute": name,
                    "message": f"{path_str} ({name}){fmt.error_message(err)}".replace("\n", " ").strip(),
                })
        files.append(entry)
    out({"files": files, "edition": args.edition})


# ---------------------------------------------------------------- TLS (DVT-SRS-100..107)
#
# One client context factory for every command (architecture.md §7, decision
# 3). There is no switch that turns verification off (DVT-SRS-103).

TLS_MIN = {"1.2": ssl.TLSVersion.TLSv1_2, "1.3": ssl.TLSVersion.TLSv1_3}


class ConfigError(Exception):
    """A TLS file or setting is unusable: nothing was sent (DVT-SRS-104)."""


def _check_client_policy(ctx):
    """Refuse a context that would not enforce the TLS policy."""
    if (ctx.verify_mode != ssl.CERT_REQUIRED or not ctx.check_hostname
            or ctx.hostname_checks_common_name
            or ctx.minimum_version < ssl.TLSVersion.TLSv1_2):
        raise ConfigError("TLS context does not enforce certificate and host-name verification with TLS 1.2+")


def _load_trust(ctx, args):
    try:
        if args.ca_file:
            ctx.load_verify_locations(cafile=args.ca_file)
        else:
            ctx.load_default_certs(ssl.Purpose.SERVER_AUTH)
    except (OSError, ssl.SSLError, ValueError) as e:
        raise ConfigError(f"CA file not usable: {e.__class__.__name__}") from None


# The TLS 1.2 offer of a target with `legacy_ciphers: allow` (DVT-SRS-175):
# Python's default list (the v0.2 offer: forward-secret ECDHE/DHE suites,
# SHA-1 MACs excluded), unchanged and first, followed by RSA key-transport
# suites (no forward secrecy), including AES-SHA, which old devices often
# have alone. Security level 2 stays. TLS 1.3 suites are not affected.
LEGACY_CIPHERS = ("@SECLEVEL=2:ECDH+AESGCM:ECDH+CHACHA20:ECDH+AES:DHE+AES:!ECDH+SHA1:!DHE+SHA1:"
                  "kRSA+AESGCM:kRSA+AES:!aNULL:!eNULL:!aDSS:!AESCCM")


def tls_client_context(args, client_cert=True):
    """TLS 1.2+ (or 1.3), CA file or system store, SAN host-name check, optional
    client certificate (DVT-SRS-100, -101, -102, -104); legacy suites only
    when the target allows them (DVT-SRS-175)."""
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)  # CERT_REQUIRED and check_hostname
    ctx.minimum_version = TLS_MIN[args.tls_min]
    if getattr(args, "legacy_ciphers", False):
        ctx.set_ciphers(LEGACY_CIPHERS)
    ctx.hostname_checks_common_name = False  # subjectAltName only (DVT-SRS-102)
    _load_trust(ctx, args)
    if client_cert and getattr(args, "client_cert", None):
        try:
            ctx.load_cert_chain(args.client_cert, args.client_key)
        except (OSError, ssl.SSLError, ValueError) as e:
            # The message names the problem (e.g. key values mismatch), never key bytes.
            reason = getattr(e, "reason", None) or e.__class__.__name__
            raise ConfigError(f"client certificate or key not usable: {reason}") from None
    _check_client_policy(ctx)
    return ctx


def _server_name(args):
    return args.server_name or args.host


def _now():
    return datetime.datetime.now(datetime.timezone.utc)


def _rfc3339(t):
    return t.strftime("%Y-%m-%dT%H:%M:%S.") + f"{t.microsecond // 1000:03d}Z"


_RDN = {"commonName": "CN", "organizationName": "O", "organizationalUnitName": "OU",
        "countryName": "C", "localityName": "L", "stateOrProvinceName": "ST"}


def _dn(rdns):
    return ",".join(f"{_RDN.get(k, k)}={v}" for rdn in rdns for k, v in rdn)


def _cert_time(s):
    return _rfc3339(datetime.datetime.fromtimestamp(ssl.cert_time_to_seconds(s), datetime.timezone.utc))


def tls_facts(sock, client_cert_sent):
    """TLS facts of an established connection (DVT-SRS-107). Never key material."""
    info = {"version": sock.version() or "", "cipher": (sock.cipher() or ("",))[0],
            "verified": True, "client_cert_sent": bool(client_cert_sent)}
    der = sock.getpeercert(binary_form=True)
    d = sock.getpeercert() or {}
    if der:
        san = d.get("subjectAltName", ())
        info["peer"] = {
            "subject": _dn(d.get("subject", ())),
            "issuer": _dn(d.get("issuer", ())),
            "san_dns": [v for k, v in san if k == "DNS"],
            "san_ip": [v.strip() for k, v in san if k == "IP Address"],
            "not_before": _cert_time(d["notBefore"]) if "notBefore" in d else "",
            "not_after": _cert_time(d["notAfter"]) if "notAfter" in d else "",
            "sha256": hashlib.sha256(der).hexdigest(),
        }
    return info


def classify_error(e):
    """(observation, problem kind, message) for a connection or TLS error.
    The worker reports facts; Go decides what they mean."""
    if isinstance(e, ssl.SSLCertVerificationError):
        return "cert_verify_failed", "tls", f"certificate verification failed: {e.verify_message} (code {e.verify_code})"
    if isinstance(e, (socket.timeout, TimeoutError)):
        return "timeout", "timeout", "no answer within the timeout"
    if isinstance(e, (ssl.SSLEOFError, ssl.SSLZeroReturnError)):
        return "connection_closed", "connection_closed", "the target closed the connection"
    if isinstance(e, (ConnectionResetError, BrokenPipeError, ConnectionAbortedError)):
        return "connection_reset", "connection_closed", f"the connection was reset ({e.__class__.__name__})"
    if isinstance(e, ssl.SSLError):
        reason = e.reason or ""
        if reason in ("NO_PROTOCOLS_AVAILABLE", "NO_CIPHERS_AVAILABLE", "NO_SUITABLE_SIGNATURE_ALGORITHM"):
            return "local_error", "engine", f"the TLS engine cannot offer this handshake: {reason}"
        if "ALERT" in reason:
            return "handshake_alert", "tls", f"the target sent a TLS alert: {reason}"
        return "handshake_error", "tls", f"TLS handshake failed: {reason or e.__class__.__name__}"
    if isinstance(e, ConnectionRefusedError):
        return "connect_error", "connection_closed", "connection refused"
    if isinstance(e, OSError):
        return "connect_error", "connection_closed", f"connection failed: {e.__class__.__name__}: {e.strerror or e}"
    return "local_error", "engine", f"{e.__class__.__name__}: {e}"


class Exchanges:
    """Collects exchanges in the evidence-model shape (evidence-model.md §3.2)."""

    def __init__(self, endpoint):
        self.endpoint = endpoint
        self.items = []

    def start(self, protocol, operation):
        x = {"seq": len(self.items) + 1, "protocol": protocol, "operation": operation,
             "endpoint": self.endpoint, "started": _rfc3339(_now()), "duration_ms": 0,
             "outcome": "completed", "_t0": time.monotonic()}
        self.items.append(x)
        return x

    @staticmethod
    def done(x, outcome="completed", kind=None, message=None):
        x["duration_ms"] = int((time.monotonic() - x.pop("_t0")) * 1000)
        x["outcome"] = outcome
        if kind:
            x["error"] = {"kind": kind, "message": message}

    def doc(self):
        for x in self.items:
            if "_t0" in x:  # never finished: an engine bug, reported as such
                self.done(x, "error", "engine", "exchange not finished")
        return self.items


# ---------------------------------------------------------------- PDUs (PS3.8 §9.3)
#
# associate and tls-probe speak the upper-layer protocol directly, so every
# byte the target sends is visible: what it accepted, rejected, aborted,
# closed or garbled (DVT-SRS-090..096). Peers in LibreDVT's own tests are
# written independently in Go and DCMTK.

APP_CONTEXT = "1.2.840.10008.3.1.1.1"
MAX_PDU_IN = 1 << 20  # largest A-ASSOCIATE-AC/RJ/A-ABORT/A-RELEASE PDU we read
PROPOSED_MAX_PDU = 16384
PDU_NAMES = {1: "A-ASSOCIATE-RQ", 2: "A-ASSOCIATE-AC", 3: "A-ASSOCIATE-RJ", 4: "P-DATA-TF",
             5: "A-RELEASE-RQ", 6: "A-RELEASE-RP", 7: "A-ABORT"}
CONTEXT_RESULT = {1: "user-rejection", 2: "no-reason", 3: "abstract-syntax-not-supported",
                  4: "transfer-syntaxes-not-supported"}


class Closed(Exception):
    def __init__(self, got):
        super().__init__(f"connection closed after {got} byte(s) of a PDU")
        self.got = got


class Malformed(Exception):
    pass


def _item(t, payload):
    return struct.pack(">BBH", t, 0, len(payload)) + payload


def _ae_field(s):
    return s.encode("ascii").ljust(16, b" ")[:16]


def build_rq(called, calling, contexts, impl_uid, impl_version, async_ops=None):
    """A-ASSOCIATE-RQ. contexts: list of (abstract syntax, [transfer syntaxes],
    roles or None) with presentation context IDs 1, 3, 5, ..."""
    var = _item(0x10, APP_CONTEXT.encode())
    roles = []
    for i, (asx, tss, r) in enumerate(contexts):
        sub = _item(0x30, asx.encode()) + b"".join(_item(0x40, ts.encode()) for ts in tss)
        var += _item(0x20, struct.pack(">BBBB", 2 * i + 1, 0, 0, 0) + sub)
        if r is not None and asx not in [u for u, _ in roles]:
            roles.append((asx, r))
    ui = _item(0x51, struct.pack(">I", PROPOSED_MAX_PDU)) + _item(0x52, impl_uid.encode())
    if async_ops is not None:
        ui += _item(0x53, struct.pack(">HH", *async_ops))
    for uid, (scu, scp) in roles:
        ui += _item(0x54, struct.pack(">H", len(uid)) + uid.encode() + bytes([scu, scp]))
    ui += _item(0x55, impl_version.encode())
    var += _item(0x50, ui)
    body = struct.pack(">HH", 1, 0) + _ae_field(called) + _ae_field(calling) + b"\x00" * 32 + var
    return struct.pack(">BBI", 1, 0, len(body)) + body


RELEASE_RQ = struct.pack(">BBI", 5, 0, 4) + b"\x00" * 4
ABORT_RQ = struct.pack(">BBI", 7, 0, 4) + b"\x00\x00\x00\x00"  # source 0 (service-user), reason 0


def _recv_exact(sock, n, got=0):
    buf = b""
    while len(buf) < n:
        chunk = sock.recv(n - len(buf))
        if not chunk:
            raise Closed(got + len(buf))
        buf += chunk
    return buf


def read_pdu(sock):
    hdr = _recv_exact(sock, 6)
    t, _, length = struct.unpack(">BBI", hdr)
    if t not in PDU_NAMES:
        raise Malformed(f"unknown PDU type 0x{t:02X} (first bytes {hdr.hex()})")
    if length > MAX_PDU_IN:
        raise Malformed(f"{PDU_NAMES[t]} length {length} exceeds {MAX_PDU_IN}")
    return t, _recv_exact(sock, length, 6)


def _uid_text(b):
    return b.rstrip(b"\x00 ").decode("ascii", "replace")


def _items(b, where):
    pos = 0
    while pos < len(b):
        if pos + 4 > len(b):
            raise Malformed(f"truncated item header in {where}")
        t, _, ln = struct.unpack(">BBH", b[pos:pos + 4])
        if pos + 4 + ln > len(b):
            raise Malformed(f"item 0x{t:02X} in {where} runs past its container")
        yield t, b[pos + 4:pos + 4 + ln]
        pos += 4 + ln


def parse_ac(body):
    """Facts of an A-ASSOCIATE-AC: contexts by ID, user information."""
    if len(body) < 68:
        raise Malformed(f"A-ASSOCIATE-AC is {len(body)} bytes, shorter than its fixed fields")
    ac = {"contexts": {}, "max_pdu": None, "impl_class_uid": "", "impl_version": "",
          "async_ops": None, "roles": {}, "duplicate_ids": []}
    for t, v in _items(body[68:], "A-ASSOCIATE-AC"):
        if t == 0x21:
            if len(v) < 4:
                raise Malformed("presentation context item too short")
            pcid, result = v[0], v[2]
            ts = ""
            for st, sv in _items(v[4:], "presentation context"):
                if st == 0x40:
                    ts = _uid_text(sv)
            if pcid in ac["contexts"]:
                ac["duplicate_ids"].append(pcid)
            ac["contexts"][pcid] = (result, ts)
        elif t == 0x50:
            for st, sv in _items(v, "user information"):
                if st == 0x51 and len(sv) == 4:
                    ac["max_pdu"] = struct.unpack(">I", sv)[0]
                elif st == 0x52:
                    ac["impl_class_uid"] = _uid_text(sv)
                elif st == 0x53 and len(sv) == 4:
                    ac["async_ops"] = struct.unpack(">HH", sv)
                elif st == 0x54 and len(sv) >= 4:
                    n = struct.unpack(">H", sv[:2])[0]
                    if len(sv) != 2 + n + 2:
                        raise Malformed("role selection item length does not match its UID length")
                    ac["roles"][_uid_text(sv[2:2 + n])] = (sv[2 + n], sv[3 + n])
                elif st == 0x55:
                    ac["impl_version"] = sv.decode("ascii", "replace").rstrip(" \x00")
    return ac


def _connect(args, xs, protocol="dimse"):
    """TCP connect, then TLS when configured. Returns (sock, None) or
    (None, (observation, kind, message)) with the failure in the exchanges."""
    x = xs.start(protocol, "TCP-CONNECT")
    try:
        sock = socket.create_connection((args.host, args.port), timeout=args.timeout)
    except Exception as e:
        obs, kind, msg = classify_error(e)
        xs.done(x, "error", kind, msg)
        return None, (obs, kind, msg)
    xs.done(x)
    xs.items.pop()  # a plain TCP connect is not an exchange of its own
    return sock, None


def _tls_handshake(sock, ctx, args, xs, client_cert_sent):
    x = xs.start("tls", "TLS-HANDSHAKE")
    try:
        ts = ctx.wrap_socket(sock, server_hostname=_server_name(args), do_handshake_on_connect=False)
        ts.settimeout(args.timeout)
        ts.do_handshake()
    except Exception as e:
        obs, kind, msg = classify_error(e)
        info = {"version": "", "cipher": "", "verified": False, "client_cert_sent": False}
        if obs == "cert_verify_failed":
            info["verify_error"] = msg
        x["tls"] = info
        xs.done(x, "error" if obs not in ("handshake_alert", "connection_closed", "connection_reset") else "refused", kind, msg)
        sock.close()
        return None, (obs, kind, msg)
    x["tls"] = tls_facts(ts, client_cert_sent)
    xs.done(x)
    return ts, None


def _parse_context_arg(s):
    parts = s.split(";")
    if len(parts) not in (2, 3) or not parts[0] or not parts[1]:
        raise SystemExit(f"bad --context {s!r}")
    roles = None
    if len(parts) == 3:
        if parts[2] not in ("00", "01", "10", "11"):
            raise SystemExit(f"bad roles in --context {s!r}")
        roles = (int(parts[2][0]), int(parts[2][1]))
    return parts[0], parts[1].split(","), roles


def _send_abort(sock):
    try:
        sock.sendall(ABORT_RQ)
    except Exception:
        pass


def _read_answer(sock, x, xs):
    """Read one PDU; on failure finish x as an error. Returns (type, body) or None."""
    try:
        return read_pdu(sock)
    except Closed as e:
        if e.got == 0:
            xs.done(x, "error", "connection_closed", "the target closed the connection without answering")
        else:
            xs.done(x, "error", "protocol", f"malformed PDU: {e}")
    except Malformed as e:
        xs.done(x, "error", "protocol", f"malformed PDU: {e}")
    except Exception as e:
        _, kind, msg = classify_error(e)
        xs.done(x, "error", kind, msg)
    return None


def cmd_associate(args):
    contexts = [_parse_context_arg(c) for c in args.context]
    if len(contexts) > 128:
        raise SystemExit("more than 128 presentation contexts")
    async_ops = None
    if args.async_ops:
        i, p = args.async_ops.split(",")
        async_ops = (int(i), int(p))
    xs = Exchanges(f"{args.host}:{args.port}")
    ctx = None
    if args.tls:
        try:
            ctx = tls_client_context(args)
        except ConfigError as e:
            x = xs.start("tls", "TLS-HANDSHAKE")
            x["tls"] = {"version": "", "cipher": "", "verified": False, "client_cert_sent": False}
            xs.done(x, "error", "config", f"{e}; nothing was sent")
            out({"exchanges": xs.doc()})
            return
    sock, fail = _connect(args, xs)
    if sock is not None and ctx is not None:
        sock, fail = _tls_handshake(sock, ctx, args, xs, bool(args.client_cert))
    if sock is None:
        out({"exchanges": xs.doc()})
        return
    try:
        _associate_on(sock, args, contexts, async_ops, xs)
    finally:
        try:
            sock.close()
        except Exception:
            pass
    out({"exchanges": xs.doc()})


def _associate_on(sock, args, contexts, async_ops, xs):
    x = xs.start("dimse", "A-ASSOCIATE")
    info = {"result": "no_response", "released": False, "contexts": [
        {"id": 2 * i + 1, "abstract_syntax": a, "proposed_transfer_syntaxes": t, "result": "missing"}
        for i, (a, t, _) in enumerate(contexts)]}
    x["association"] = info
    sock.settimeout(args.timeout)
    try:
        sock.sendall(build_rq(args.called_aet, args.calling_aet, contexts, args.impl_uid or "",
                              args.impl_version or "", async_ops))
    except Exception as e:
        _, kind, msg = classify_error(e)
        xs.done(x, "error", kind, msg)
        return
    got = _read_answer(sock, x, xs)
    if got is None:
        return
    t, body = got
    if t == 3:  # A-ASSOCIATE-RJ
        if len(body) < 4:
            xs.done(x, "error", "protocol", "malformed PDU: A-ASSOCIATE-RJ too short")
            return
        info["result"] = "rejected"
        info["reject"] = {"result": body[1], "source": body[2], "reason": body[3]}
        for c in info["contexts"]:
            c["result"] = "rejected"
            c["reason"] = "association rejected"
        xs.done(x, "refused")
        return
    if t == 7:  # A-ABORT
        src, reason = (body[2], body[3]) if len(body) >= 4 else (-1, -1)
        info["result"] = "aborted"
        info["abort"] = {"source": src, "reason": reason}
        xs.done(x, "error", "protocol", f"the target aborted the association (A-ABORT source {src}, reason {reason})")
        return
    if t != 2:
        xs.done(x, "error", "protocol", f"unexpected {PDU_NAMES[t]} in answer to A-ASSOCIATE-RQ")
        _send_abort(sock)
        return
    try:
        ac = parse_ac(body)
    except Malformed as e:
        xs.done(x, "error", "protocol", f"malformed PDU: {e}")
        _send_abort(sock)
        return
    info["result"] = "accepted"
    if ac["max_pdu"] is not None:
        info["max_pdu"] = ac["max_pdu"]
    info["impl_class_uid"] = ac["impl_class_uid"]
    info["impl_version"] = ac["impl_version"]
    if async_ops is not None and ac["async_ops"] is not None:
        info["async_ops"] = {"invoked": ac["async_ops"][0], "performed": ac["async_ops"][1]}
    proposed_ids = {c["id"] for c in info["contexts"]}
    for c in info["contexts"]:
        if c["id"] in ac["contexts"]:
            result, ts = ac["contexts"][c["id"]]
            if result == 0:
                c["result"] = "accepted"
                c["accepted_transfer_syntax"] = ts
            else:
                c["result"] = "rejected"
                c["reason"] = f"{CONTEXT_RESULT.get(result, 'unknown')} ({result})"
        if c["abstract_syntax"] in ac["roles"]:
            scu, scp = ac["roles"][c["abstract_syntax"]]
            c["roles"] = {"scu": scu == 1, "scp": scp == 1}
    problems = []
    extra = sorted(set(ac["contexts"]) - proposed_ids)
    if extra:
        problems.append(f"A-ASSOCIATE-AC holds presentation context ID(s) {extra} that were not proposed")
    if ac["duplicate_ids"]:
        problems.append(f"A-ASSOCIATE-AC repeats presentation context ID(s) {sorted(set(ac['duplicate_ids']))}")
    if problems:
        xs.done(x, "error", "protocol", "; ".join(problems))
    else:
        xs.done(x)
    _release(sock, info, xs)


def _release(sock, info, xs):
    """A-RELEASE (DVT-SRS-096). A failed release is recorded, never hidden."""
    x = xs.start("dimse", "A-RELEASE")
    try:
        sock.sendall(RELEASE_RQ)
    except Exception as e:
        _, kind, msg = classify_error(e)
        xs.done(x, "error", kind, msg)
        return
    got = _read_answer(sock, x, xs)
    if got is None:
        _send_abort(sock)
        return
    t, body = got
    if t == 6:
        info["released"] = True
        xs.done(x)
        return
    if t == 7:
        src, reason = (body[2], body[3]) if len(body) >= 4 else (-1, -1)
        xs.done(x, "error", "protocol", f"the target aborted instead of releasing (A-ABORT source {src}, reason {reason})")
        return
    xs.done(x, "error", "protocol", f"unexpected {PDU_NAMES[t]} in answer to A-RELEASE-RQ")
    _send_abort(sock)


# ---------------------------------------------------------------- tls-probe (DVT-SRS-105, -106)

VERIFICATION = "1.2.840.10008.1.1"
IMPLICIT_LE = "1.2.840.10008.1.2"
OLD_TLS = {"1.0": ssl.TLSVersion.TLSv1, "1.1": ssl.TLSVersion.TLSv1_1}


def _old_version_context(args):
    """A narrow context that offers only TLS 1.0 or 1.1, for a refusal probe.
    Certificate and host-name checks stay on; no client certificate."""
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.hostname_checks_common_name = False
    try:
        ctx.set_ciphers("DEFAULT:@SECLEVEL=0")  # old versions need SHA-1 signatures
        ctx.minimum_version = OLD_TLS[args.tls_version]
        ctx.maximum_version = OLD_TLS[args.tls_version]
    except (ValueError, ssl.SSLError) as e:
        raise ConfigError(f"the TLS engine cannot offer TLS {args.tls_version}: {e}") from None
    _load_trust(ctx, args)
    if ctx.verify_mode != ssl.CERT_REQUIRED or not ctx.check_hostname:
        raise ConfigError("probe context does not verify the target")
    return ctx


def cmd_tls_probe(args):
    """Facts for a tls_reject step: what happened when LibreDVT broke the TLS
    policy on purpose. observation is one of: dicom_reply, non_dicom_reply,
    connection_closed, connection_reset, handshake_alert, handshake_error,
    handshake_completed, cert_verify_failed, timeout, connect_error,
    local_error. Go decides what each means for the mode."""
    xs = Exchanges(f"{args.host}:{args.port}")
    doc = {"mode": args.mode, "observation": "", "detail": ""}
    web = None
    if args.base_url:  # DICOMweb target: the probe is one bare HTTP request
        import urllib.parse

        u = urllib.parse.urlsplit(args.base_url)
        args.host = u.hostname or ""
        args.port = u.port or (443 if u.scheme == "https" else 80)
        web = (u.netloc, u.path.rstrip("/") + "/studies?limit=1")
        xs = Exchanges(args.base_url)

    def finish(obs, detail):
        doc["observation"], doc["detail"] = obs, detail
        doc["exchanges"] = xs.doc()
        out(doc)

    ctx = None
    if args.mode == "tls_version":
        try:
            ctx = _old_version_context(args)
        except ConfigError as e:
            finish("local_error", str(e))
            return
    elif args.mode == "no_client_cert":
        try:
            ctx = tls_client_context(args, client_cert=False)
        except ConfigError as e:
            finish("local_error", str(e))
            return
    sock, fail = _connect(args, xs, "http" if web else "dimse")
    if sock is None:
        finish(fail[0], fail[2])
        return
    try:
        if ctx is not None:
            sock, fail = _tls_handshake(sock, ctx, args, xs, False)
            if sock is None:
                finish(fail[0], fail[2])
                return
            if args.mode == "tls_version":
                # The target completed a handshake with the old version.
                finish("handshake_completed", f"handshake completed with {sock.version()}")
                return
        if web:
            obs, detail = _probe_http(sock, args, xs, web[0], web[1])
        else:
            obs, detail = _probe_association(sock, args, xs)
        finish(obs, detail)
    finally:
        try:
            sock.close()
        except Exception:
            pass


def _probe_association(sock, args, xs):
    """Send only an A-ASSOCIATE-RQ (Verification) and see whether the target
    answers it. An accepted association is aborted at once: no P-DATA, no
    release (DVT-SRS-106)."""
    x = xs.start("dimse", "A-ASSOCIATE")
    x["association"] = {"result": "no_response", "released": False}
    sock.settimeout(args.timeout)
    try:
        sock.sendall(build_rq(args.called_aet, args.calling_aet, [(VERIFICATION, [IMPLICIT_LE], None)],
                              args.impl_uid or "", args.impl_version or ""))
        t, body = read_pdu(sock)
    except Closed as e:
        if e.got == 0:
            xs.done(x, "refused")
            return "connection_closed", "the target closed the connection without answering"
        xs.done(x, "refused")
        return "non_dicom_reply", f"the target sent {e.got} byte(s) that are not a DICOM PDU, then closed"
    except Malformed as e:
        xs.done(x, "refused")
        return "non_dicom_reply", f"the target answered with bytes that are not a DICOM PDU: {e}"
    except Exception as e:
        obs, kind, msg = classify_error(e)
        if obs in ("handshake_alert", "connection_closed", "connection_reset"):
            xs.done(x, "refused")
            return obs, msg
        xs.done(x, "error", kind, msg)
        return obs, msg
    name = PDU_NAMES[t]
    if t == 2:
        x["association"]["result"] = "accepted"
        _send_abort(sock)
    elif t == 3:
        x["association"]["result"] = "rejected"
        if len(body) >= 4:
            x["association"]["reject"] = {"result": body[1], "source": body[2], "reason": body[3]}
    elif t == 7:
        x["association"]["result"] = "aborted"
    xs.done(x)
    return "dicom_reply", f"the target answered the A-ASSOCIATE-RQ with {name}"


# ---------------------------------------------------------------- network helpers

class _TLSCapture(logging.Handler):
    """Keeps the reason pynetdicom gives when a TLS connection fails."""

    def __init__(self):
        super().__init__(logging.ERROR)
        self.error = None

    def emit(self, record):
        # The exception itself (logged after the text) is preferred: it
        # carries the verification reason.
        if record.exc_info and isinstance(record.exc_info[1], OSError):
            if not isinstance(self.error, OSError):
                self.error = record.exc_info[1]
        elif self.error is None and record.getMessage().startswith("TCP Initialisation Error:"):
            self.error = record.getMessage()


_TLS = {"used": False, "facts": None, "error": None}


class _RecordingServerContext:
    """Wraps the built-in Storage SCP's server context: every incoming TLS
    connection is recorded (accepted or refused, with the client certificate
    subject), and a silent client cannot block the server (DVT-SRS-108)."""

    def __init__(self, ctx, timeout, log, lock):
        self.ctx, self.timeout, self.log, self.lock = ctx, timeout, log, lock

    def __bool__(self):
        return True

    def wrap_socket(self, sock, server_side=True, **_):
        peer = ""
        try:
            peer = "%s:%s" % sock.getpeername()[:2]
        except OSError:
            pass
        entry = {"peer": peer, "started": _rfc3339(_now())}
        sock.settimeout(self.timeout)
        try:
            s = self.ctx.wrap_socket(sock, server_side=True)
        except Exception as e:
            entry.update(outcome="refused", error=classify_error(e)[2])
            with self.lock:
                self.log.append(entry)
            try:
                sock.close()
            except OSError:
                pass
            raise OSError(entry["error"]) from None
        s.settimeout(None)
        info = {"version": s.version() or "", "cipher": (s.cipher() or ("",))[0]}
        cert = s.getpeercert()
        if cert:
            info["client_subject"] = _dn(cert.get("subject", ()))
            info["client_issuer"] = _dn(cert.get("issuer", ()))
            der = s.getpeercert(binary_form=True)
            info["client_sha256"] = hashlib.sha256(der).hexdigest() if der else ""
        entry.update(outcome="completed", tls=info)
        with self.lock:
            self.log.append(entry)
        return s


def scp_server_context(args):
    """TLS server context of the built-in Storage SCP (DVT-SRS-108): TLS 1.2+
    with LibreDVT's certificate; the target's client certificate is checked
    against the target's CA (required unless the target says optional)."""
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.minimum_version = TLS_MIN[args.tls_min]
    try:
        ctx.load_cert_chain(args.scp_tls_cert, args.scp_tls_key)
        if args.ca_file:
            ctx.load_verify_locations(cafile=args.ca_file)
        else:
            ctx.load_default_certs(ssl.Purpose.CLIENT_AUTH)
    except (OSError, ssl.SSLError, ValueError) as e:
        reason = getattr(e, "reason", None) or e.__class__.__name__
        raise ConfigError(f"Storage SCP certificate, key or CA not usable: {reason}") from None
    ctx.verify_mode = ssl.CERT_OPTIONAL if args.scp_client_cert == "optional" else ssl.CERT_REQUIRED
    if ctx.minimum_version < ssl.TLSVersion.TLSv1_2:
        raise ConfigError("Storage SCP context allows TLS below 1.2")
    return ctx


def _identify(ae, args):
    """Send LibreDVT's own Implementation Class UID and Version Name (from the
    Go side) instead of pynetdicom's (DVT-SRS-082)."""
    if args.impl_uid:
        ae.implementation_class_uid = args.impl_uid
    if args.impl_version:
        ae.implementation_version_name = args.impl_version


def _ae(args):
    from pynetdicom import AE

    timeout = args.timeout
    ae = AE(ae_title=args.calling_aet)
    ae.acse_timeout = timeout
    ae.dimse_timeout = timeout
    ae.network_timeout = timeout
    ae.connection_timeout = timeout
    _identify(ae, args)
    return ae


def _assoc_failure(assoc):
    tls_error = _TLS.get("error")
    if tls_error:
        return {"rejected": False, "error": f"TLS: {tls_error}"}
    if assoc.is_rejected:
        return {"rejected": True, "error": "association rejected"}
    if assoc.is_aborted:
        return {"rejected": False, "error": "association aborted"}
    return {"rejected": False, "error": "association failed (no answer or connection refused)"}


class _NoAssociation:
    """Stands in for an association that was never attempted (TLS
    configuration error: nothing was sent)."""
    is_established = False
    is_rejected = False
    is_aborted = False


def _describe(err):
    if isinstance(err, OSError):
        return classify_error(err)[2]
    return str(err).replace("TCP Initialisation Error: ", "", 1)


def _associate(ae, a, contexts=None, handlers=()):
    """Request an association and keep the target's refusal as it was received.

    pynetdicom 3.0.4 can lose an answer that comes at once: when the network
    thread has read an A-ASSOCIATE-RJ or A-ABORT and closed the socket before
    the requesting thread checks the connection, the library takes this for a
    failed connection and reports "aborted" (ACSE._negotiate_as_requestor)."""
    from pynetdicom import evt
    from pynetdicom.pdu import A_ABORT_RQ, A_ASSOCIATE_RJ

    refusals = []

    def on_pdu(event):
        if isinstance(event.pdu, (A_ASSOCIATE_RJ, A_ABORT_RQ)):
            refusals.append(event.pdu)

    assoc = _request_association(ae, a, contexts, [(evt.EVT_PDU_RECV, on_pdu), *handlers])
    if refusals and not assoc.is_established:
        assoc.libredvt_refusal = refusals[0].to_primitive()
        if isinstance(refusals[0], A_ASSOCIATE_RJ):
            assoc.is_rejected, assoc.is_aborted = True, False
    return assoc


def _request_association(ae, a, contexts, handlers):
    """The request itself; with --tls over the one TLS context factory
    (DVT-SRS-100..104). TLS facts and errors go into the command's output
    (DVT-SRS-107)."""
    if not getattr(a, "tls", False):
        return ae.associate(a.host, a.port, contexts=contexts, ae_title=a.called_aet, evt_handlers=list(handlers))
    from pynetdicom import evt

    _TLS["used"] = True
    try:
        ctx = tls_client_context(a)
    except ConfigError as e:
        _TLS["error"] = f"{e}; nothing was sent"
        return _NoAssociation()
    cap = _TLSCapture()
    logger = logging.getLogger("pynetdicom")
    logger.addHandler(cap)

    def on_open(event):
        sock = getattr(getattr(event.assoc.dul, "socket", None), "socket", None)
        if isinstance(sock, ssl.SSLSocket):
            _TLS["facts"] = tls_facts(sock, bool(a.client_cert))

    try:
        assoc = ae.associate(a.host, a.port, contexts=contexts, ae_title=a.called_aet,
                             tls_args=(ctx, _server_name(a)), evt_handlers=[(evt.EVT_CONN_OPEN, on_open), *handlers])
    finally:
        logger.removeHandler(cap)
    if cap.error is not None and _TLS["facts"] is None:
        _TLS["error"] = _describe(cap.error)
    elif _TLS["facts"] is None and not assoc.is_established:
        _TLS["error"] = "no TLS connection was established"
    return assoc


def _status(ds):
    return int(ds.Status) if ds is not None and "Status" in ds else None


# ---------------------------------------------------------------- echo

def cmd_echo(args):
    from pynetdicom.sop_class import Verification

    ae = _ae(args)
    ae.add_requested_context(Verification)
    assoc = _associate(ae, args)
    if not assoc.is_established:
        out({"associated": False, **_assoc_failure(assoc)})
        return
    st = _status(assoc.send_c_echo())
    assoc.release()
    out({"associated": True, "status": st})


# ---------------------------------------------------------------- reject

# The contexts pynetdicom proposed for Verification in LibreDVT 0.1/0.2, so
# the A-ASSOCIATE-RQ stays the same.
REJECT_CONTEXTS = [(VERIFICATION, [IMPLICIT_LE, "1.2.840.10008.1.2.1", "1.2.840.10008.1.2.1.99",
                                   "1.2.840.10008.1.2.2"], None)]


def cmd_reject(args):
    """Ask for an association the target is expected to reject, and read the
    answer PDU directly (issue #61). Until LibreDVT 0.3 this went through
    pynetdicom, which sometimes reported an A-ASSOCIATE-RJ followed at once
    by the peer's close as an abort (#59). Output fields are unchanged; the
    RJ's result, source and reason are added. Go decides."""
    xs = Exchanges(f"{args.host}:{args.port}")
    if args.tls:
        _TLS["used"] = True
        try:
            ctx = tls_client_context(args)
        except ConfigError as e:
            _TLS["error"] = f"{e}; nothing was sent"
            out({"associated": False, "rejected": False, "aborted": False, "error": "TLS: " + _TLS["error"]})
            return
    sock, fail = _connect(args, xs)
    if sock is not None and args.tls:
        sock, fail = _tls_handshake(sock, ctx, args, xs, bool(args.client_cert))
        if sock is not None:
            _TLS["facts"] = xs.items[-1]["tls"]
        else:
            _TLS["error"] = fail[2]
    if sock is None:
        out({"associated": False, "rejected": False, "aborted": False,
             "error": "no association rejection received: " + (("TLS: " if args.tls and fail[0] != "connect_error" else "") + fail[2])})
        return
    try:
        x = xs.start("dimse", "A-ASSOCIATE")
        sock.settimeout(args.timeout)
        try:
            sock.sendall(build_rq(args.called_aet, args.calling_aet, REJECT_CONTEXTS,
                                  args.impl_uid or "", args.impl_version or ""))
        except Exception as e:
            out({"associated": False, "rejected": False, "aborted": False,
                 "error": "no association rejection received: sending the A-ASSOCIATE-RQ failed: " + classify_error(e)[2]})
            return
        got = _read_answer(sock, x, xs)
        if got is None:
            out({"associated": False, "rejected": False, "aborted": False,
                 "error": "no association rejection received: " + x.get("error", {}).get("message", "no answer")})
            return
        t, body = got
        if t == 3:
            if len(body) < 4:
                out({"associated": False, "rejected": False, "aborted": False,
                     "error": "no association rejection received: malformed PDU: A-ASSOCIATE-RJ too short"})
                return
            out({"associated": False, "rejected": True, "aborted": False, "error": "",
                 "reject": {"result": body[1], "source": body[2], "reason": body[3]}})
            return
        if t == 2:
            info = {"released": False}
            _release(sock, info, xs)
            out({"associated": True, "rejected": False, "released": info["released"]})
            return
        if t == 7:
            src, reason = (body[2], body[3]) if len(body) >= 4 else (-1, -1)
            out({"associated": False, "rejected": False, "aborted": True,
                 "error": f"no association rejection received: the target aborted (A-ABORT source {src}, reason {reason})"})
            return
        _send_abort(sock)
        out({"associated": False, "rejected": False, "aborted": False,
             "error": f"no association rejection received: unexpected {PDU_NAMES[t]} in answer to A-ASSOCIATE-RQ"})
    finally:
        try:
            sock.close()
        except Exception:
            pass


# ---------------------------------------------------------------- store

def cmd_store(args):
    from pynetdicom.presentation import build_context

    infos = []
    for f in args.files:
        p = probe_one(f)
        infos.append(p)
    pairs = sorted({(p["sop_class_uid"], p["transfer_syntax_uid"]) for p in infos if p.get("dicom")})
    if len(pairs) > 128:
        print("more than 128 SOP class / transfer syntax pairs in one store step", file=sys.stderr)
        sys.exit(3)
    ae = _ae(args)
    contexts = [build_context(sc, [ts]) for sc, ts in pairs]
    results = []
    assoc = _associate(ae, args, contexts) if contexts else None
    if contexts and not assoc.is_established:
        out({"associated": False, **_assoc_failure(assoc),
             "files": [{"file": p["file"], "status": None, "error": "not sent"} for p in infos]})
        return
    for p in infos:
        r = {"file": p["file"], "sop_instance_uid": p.get("sop_instance_uid", ""),
             "study_instance_uid": p.get("study_instance_uid", ""),
             "series_instance_uid": p.get("series_instance_uid", ""),
             "transfer_syntax_uid": p.get("transfer_syntax_uid", "")}
        if not p.get("dicom"):
            r.update(status=None, error=p.get("error", "not a DICOM file"))
        else:
            accepted = [c for c in assoc.accepted_contexts
                        if c.abstract_syntax == p["sop_class_uid"] and p["transfer_syntax_uid"] in c.transfer_syntax]
            if not accepted:
                r.update(status=None, error="presentation context not accepted by the target")
            else:
                ds, err = _read(p["file"], pixels=True)
                if ds is None:
                    r.update(status=None, error=err)
                else:
                    try:
                        r["status"] = _status(assoc.send_c_store(ds))
                    except Exception as e:
                        r.update(status=None, error=f"{e.__class__.__name__}: {e}")
        results.append(r)
    if assoc is not None and assoc.is_established:
        assoc.release()
    out({"associated": assoc is not None, "files": results})


# ---------------------------------------------------------------- find

def cmd_find(args):
    from pydicom.dataset import Dataset
    from pynetdicom.sop_class import StudyRootQueryRetrieveInformationModelFind

    ae = _ae(args)
    ae.add_requested_context(StudyRootQueryRetrieveInformationModelFind)
    assoc = _associate(ae, args)
    if not assoc.is_established:
        out({"associated": False, **_assoc_failure(assoc)})
        return
    queries = []
    for uid in args.study:
        q = Dataset()
        q.QueryRetrieveLevel = "STUDY"
        q.StudyInstanceUID = uid
        found, final, pending = [], None, 0
        for status, ident in assoc.send_c_find(q, StudyRootQueryRetrieveInformationModelFind):
            st = _status(status)
            if st in (0xFF00, 0xFF01):
                pending += 1
                if ident is not None and "StudyInstanceUID" in ident:
                    found.append(str(ident.StudyInstanceUID))
            else:
                final = st
        queries.append({"study": uid, "final_status": final, "matches": found, "pending": pending})
    assoc.release()
    out({"associated": True, "queries": queries})


# ---------------------------------------------------------------- mwl
#
# Modality Worklist C-FIND (DVT-SRS-200..207). pynetdicom carries the
# messages; the identifiers are read here from their bytes, because pydicom
# accepts a truncated data set and replaces characters it cannot decode, and
# both must fail the step (DVT-SRS-201, -206). For a masked query no returned
# value may leave this process (DVT-SRS-192).

MWL_SOP_CLASS = "1.2.840.10008.5.1.4.31"
EXPLICIT_LE = "1.2.840.10008.1.2.1"
MWL_MAX_IDENTIFIER = 1 << 20  # bytes of one identifier
MWL_MAX_VALUE = 256  # characters of one value kept in lab evidence
CHARSET_TAG, SPS_TAG = 0x00080005, 0x00400100
_REF_SOP = (("ReferencedSOPClassUID", 0x00081150, "UI"), ("ReferencedSOPInstanceUID", 0x00081155, "UI"))
_CODE = (("CodeValue", 0x00080100, "SH"), ("CodingSchemeDesignator", 0x00080102, "SH"))
_MEANING = ("CodeMeaning", 0x00080104, "LO")

# Return keys asked for: PS3.4 Table K.6-1, Type 1 and Type 2 without a
# condition, plus the two description/code pairs of DVT-SRS-202. Go holds the
# same names with their types (engine/mwl.go) and refuses any other list.
MWL_TOP = (
    ("PatientName", 0x00100010, "PN"), ("PatientID", 0x00100020, "LO"), ("PatientBirthDate", 0x00100030, "DA"),
    ("PatientSex", 0x00100040, "CS"), ("PatientWeight", 0x00101030, "DS"),
    ("ConfidentialityConstraintOnPatientDataDescription", 0x00403001, "LO"), ("PatientState", 0x00380500, "LO"),
    ("PregnancyStatus", 0x001021C0, "US"), ("MedicalAlerts", 0x00102000, "LO"), ("Allergies", 0x00102110, "LO"),
    ("SpecialNeeds", 0x00380050, "LO"), ("AccessionNumber", 0x00080050, "SH"), ("RequestingPhysician", 0x00321032, "PN"),
    ("ReferringPhysicianName", 0x00080090, "PN"), ("AdmissionID", 0x00380010, "LO"),
    ("CurrentPatientLocation", 0x00380300, "LO"), ("ReferencedPatientSequence", 0x00081120, "SQ"),
    ("ReferencedStudySequence", 0x00081110, "SQ"), ("StudyInstanceUID", 0x0020000D, "UI"),
    ("RequestedProcedureID", 0x00401001, "SH"), ("RequestedProcedureDescription", 0x00321060, "LO"),
    ("RequestedProcedureCodeSequence", 0x00321064, "SQ"), ("RequestedProcedurePriority", 0x00401003, "SH"),
    ("PatientTransportArrangements", 0x00401004, "LO"))
MWL_SPS = (
    ("ScheduledStationAETitle", 0x00400001, "AE"), ("ScheduledProcedureStepStartDate", 0x00400002, "DA"),
    ("ScheduledProcedureStepStartTime", 0x00400003, "TM"), ("Modality", 0x00080060, "CS"),
    ("ScheduledPerformingPhysicianName", 0x00400006, "PN"), ("ScheduledProcedureStepDescription", 0x00400007, "LO"),
    ("ScheduledProtocolCodeSequence", 0x00400008, "SQ"), ("ScheduledStationName", 0x00400010, "SH"),
    ("ScheduledProcedureStepLocation", 0x00400011, "SH"), ("ScheduledProcedureStepID", 0x00400009, "SH"))
MWL_NESTED = {0x00081120: _REF_SOP, 0x00081110: _REF_SOP, 0x00321064: _CODE, 0x00400008: _CODE}
# What the profile ihe-rad-5 asks for in addition (DVT-SRS-207): IHE RAD TF-2
# Rev. 23.0, Table 4.5-3; the rules are in engine/mwl.go.
RAD5_REASON = ("ReasonForRequestedProcedureCodeSequence", 0x0040100A, "SQ")
_MWL_VR = {t: vr for keys in (MWL_TOP, MWL_SPS, _REF_SOP, _CODE, (_MEANING, RAD5_REASON)) for _, t, vr in keys}
_MWL_VR.update({CHARSET_TAG: "CS", SPS_TAG: "SQ"})
_MWL_NAME = {t: k for keys in (MWL_TOP, MWL_SPS, _REF_SOP, _CODE, (_MEANING, RAD5_REASON)) for k, t, _ in keys}


class BadDataset(ValueError):
    """An identifier that is not a well-formed data set. The text never holds
    a value of the data set."""


def _mwl_vr(tag):
    """VR of a tag in an implicit VR data set."""
    if tag in _MWL_VR:
        return _MWL_VR[tag]
    if tag >> 16 & 1:
        return "UN"
    return _vr(f"{tag:08X}")


_LONG_VR = {"OB", "OD", "OF", "OL", "OV", "OW", "SQ", "SV", "UC", "UN", "UR", "UT", "UV"}
_SHORT_VR = {"AE", "AS", "AT", "CS", "DA", "DS", "DT", "FD", "FL", "IS", "LO", "LT", "PN", "SH", "SL", "SS",
             "ST", "TM", "UI", "UL", "US"}
_UNDEFINED = 0xFFFFFFFF
_ITEM, _ITEM_END, _SQ_END = 0xFFFEE000, 0xFFFEE00D, 0xFFFEE0DD


def read_dataset(b, explicit, vr_of=_mwl_vr):
    """Strict little-endian data set reader: {tag: (VR, bytes or list of
    items)}. Every length must fit and tags must rise, so a truncated or
    repeated element is an error."""
    return _read_elements(b, 0, len(b), explicit, vr_of, False, 0)[0]


def _tag_at(b, pos, end):
    if pos + 8 > end:
        raise BadDataset("truncated element header")
    g, e = struct.unpack_from("<HH", b, pos)
    return g << 16 | e


def _read_elements(b, pos, end, explicit, vr_of, delimited, depth):
    if depth > 16:
        raise BadDataset("sequences nested too deeply")
    ds, last = {}, -1
    while pos < end:
        tag = _tag_at(b, pos, end)
        if tag == _ITEM_END and delimited:
            return ds, pos + 8
        if tag >> 16 == 0xFFFE:
            raise BadDataset("unexpected item or delimiter")
        if tag <= last:
            raise BadDataset("elements not in rising order")
        last = tag
        if explicit:
            vr = b[pos + 4:pos + 6].decode("latin-1")
            if vr in _LONG_VR:
                if pos + 12 > end:
                    raise BadDataset("truncated element header")
                n, pos = struct.unpack_from("<I", b, pos + 8)[0], pos + 12
            elif vr in _SHORT_VR:
                n, pos = struct.unpack_from("<H", b, pos + 6)[0], pos + 8
            else:
                raise BadDataset("unknown value representation")
        else:
            vr, n, pos = vr_of(tag), struct.unpack_from("<I", b, pos + 4)[0], pos + 8
        if vr == "SQ" or n == _UNDEFINED:
            if vr not in ("SQ", "UN"):
                raise BadDataset("undefined length on an element that is not a sequence")
            # A UN element of undefined length is an implicit VR sequence (PS3.5 6.2.2).
            value, pos = _read_items(b, pos, end, n, explicit and vr == "SQ", vr_of, depth + 1)
            vr = "SQ"
        else:
            if pos + n > end:
                raise BadDataset("element runs past the end of the data set")
            value, pos = b[pos:pos + n], pos + n
        ds[tag] = (vr, value)
    if delimited:
        raise BadDataset("item without its delimiter")
    return ds, pos


def _read_items(b, pos, end, n, explicit, vr_of, depth):
    undefined = n == _UNDEFINED
    if not undefined:
        if pos + n > end:
            raise BadDataset("sequence runs past the end of the data set")
        end = pos + n
    items = []
    while undefined or pos < end:
        tag = _tag_at(b, pos, end)
        size, pos = struct.unpack_from("<I", b, pos + 4)[0], pos + 8
        if tag == _SQ_END and undefined:
            return items, pos
        if tag != _ITEM:
            raise BadDataset("sequence holds something other than items")
        if size == _UNDEFINED:
            ds, pos = _read_elements(b, pos, end, explicit, vr_of, True, depth)
        else:
            if pos + size > end:
                raise BadDataset("item runs past the end of its sequence")
            ds, pos = _read_elements(b, pos, pos + size, explicit, vr_of, False, depth)
        items.append(ds)
    return items, pos


# Specific Character Set (PS3.3 C.12.1.1.2, PS3.5 6.1.2): Python codecs of
# the terms without code extensions, and the escape sequences of those with.
_CHARSETS = {"": "ascii", "ISO_IR 6": "ascii", "ISO_IR 100": "iso8859_1", "ISO_IR 101": "iso8859_2",
             "ISO_IR 109": "iso8859_3", "ISO_IR 110": "iso8859_4", "ISO_IR 144": "iso8859_5",
             "ISO_IR 127": "iso8859_6", "ISO_IR 126": "iso8859_7", "ISO_IR 138": "iso8859_8",
             "ISO_IR 148": "iso8859_9", "ISO_IR 203": "iso8859_15", "ISO_IR 13": "shift_jis",
             "ISO_IR 166": "iso8859_11", "ISO_IR 192": "utf-8", "GB18030": "gb18030", "GBK": "gbk"}
_G1 = {"100": b"-A", "101": b"-B", "109": b"-C", "110": b"-D", "144": b"-L", "127": b"-G", "126": b"-F",
       "138": b"-H", "148": b"-M", "203": b"-b", "166": b"-T"}
# term: its code elements as (escape for G0 or None, escape for G1 or None, codec, bytes per character)
_ISO2022 = {"ISO 2022 IR " + n: ((None, b"\x1b" + e, _CHARSETS["ISO_IR " + n], 1),) for n, e in _G1.items()}
_ISO2022.update({
    "ISO 2022 IR 6": (),
    "ISO 2022 IR 13": ((b"\x1b(J", None, "ascii", 1), (None, b"\x1b)I", "shift_jis", 1)),
    "ISO 2022 IR 87": ((b"\x1b$B", None, "iso2022_jp", 2),),
    "ISO 2022 IR 159": ((b"\x1b$(D", None, "iso2022_jp_1", 2),),
    "ISO 2022 IR 149": ((None, b"\x1b$)C", "euc_kr", 2),),
    "ISO 2022 IR 58": ((None, b"\x1b$)A", "gb2312", 2),)})
_ASCII_G0 = (b"\x1b(B", None, "ascii", 1)
_TEXT_VR = {"LO", "LT", "PN", "SH", "ST", "UC", "UT"}
_ASCII_VR = {"AE", "AS", "CS", "DA", "DS", "DT", "IS", "TM", "UI", "UR"}


def decode_text(b, terms, pn=False):
    """Decode a text value strictly; UnicodeError when it does not fit terms
    (the values of Specific Character Set)."""
    terms = [t.strip() for t in terms] or [""]
    if len(terms) == 1 and terms[0] in _CHARSETS:
        s = b.decode(_CHARSETS[terms[0]], "strict")
    else:
        s = _decode_2022(b, terms, pn)
    # Escape characters that no declared term explains, and C1 controls (what
    # Latin-1 makes of many bytes of other character sets), are not text.
    if any(c == "\x1b" or "\x80" <= c <= "\x9f" for c in s):
        raise UnicodeError("control characters")
    return s


def _decode_2022(b, terms, pn):
    escapes = {_ASCII_G0[0]: (0, _ASCII_G0)}
    start = [_ASCII_G0, None]
    for i, t in enumerate(terms):
        if i == 0 and t == "":
            continue
        if t not in _ISO2022:
            raise UnicodeError("character set not defined or not allowed with code extensions")
        for c in _ISO2022[t]:
            g = 0 if c[0] else 1
            escapes[c[g]] = (g, c)
            if i == 0 and c[3] == 1:  # active at the start of every value
                start[g] = c
    state, outv, pos = list(start), [], 0
    ends = b"\\^=\t\n\f\r" if pn else b"\\\t\n\f\r"
    while pos < len(b):
        x = b[pos]
        if x == 0x1B:
            esc = next((e for e in escapes if b.startswith(e, pos)), None)
            if esc is None:
                raise UnicodeError("undeclared escape sequence")
            g, c = escapes[esc]
            state[g] = c
            pos += len(esc)
            continue
        c = state[0] if x < 0x80 else state[1]
        if c is None:
            raise UnicodeError("no character set for bytes above 7F")
        if x < 0x21 or (x in ends and c[3] == 1):  # never the start of a two-byte character
            outv.append(chr(x))
            if x in ends:
                state = list(start)
            pos += 1
            continue
        ch = b[pos:pos + c[3]]
        if len(ch) < c[3] or (c[3] == 2 and (ch[1] < 0x80) != (x < 0x80)):
            raise UnicodeError("incomplete two-byte character")
        outv.append((c[0] + ch if c[3] == 2 and c[0] else ch).decode(c[2], "strict"))
        pos += len(ch)
    return "".join(outv)


def _strip(s):
    return s.strip(" \x00")


def _raw(ds, tag):
    vr, v = ds.get(tag, ("", b""))
    return b"" if vr == "SQ" else v


def _charset(ds, inherited):
    if CHARSET_TAG not in ds:
        return list(inherited)
    return [_strip(t) for t in _raw(ds, CHARSET_TAG).decode("latin-1").split("\\")]


def check_text(ds, inherited=(), bad=None):
    """Names of all elements, also in nested items, whose text does not fit
    the Specific Character Set in force: [(name, "undecodable"|"missing")]."""
    bad = [] if bad is None else bad
    terms = _charset(ds, inherited)
    for tag, (vr, v) in ds.items():
        if vr == "SQ":
            for it in v:
                check_text(it, terms, bad)
            continue
        if vr not in _TEXT_VR and vr not in _ASCII_VR:
            continue
        try:
            if vr in _TEXT_VR:
                decode_text(v, terms, vr == "PN")
            else:
                v.decode("ascii")
        except (UnicodeError, LookupError):
            name = _MWL_NAME.get(tag) or f"({tag >> 16:04x},{tag & 0xFFFF:04x})"
            entry = (name, "undecodable" if any(terms) or vr in _ASCII_VR else "missing")
            if entry not in bad:
                bad.append(entry)
    return bad


def _text(ds, tag, terms):
    vr, v = ds.get(tag, ("", b""))
    if vr in ("", "SQ"):
        return ""
    if vr == "US":
        return "\\".join(str(x) for x in struct.unpack(f"<{len(v) // 2}H", v[:len(v) // 2 * 2]))
    try:
        s = decode_text(v, terms if vr in _TEXT_VR else [""], vr == "PN")
    except (UnicodeError, LookupError):
        return ""  # reported by check_text; an unreadable value never matches
    return _strip(s)


def _has_value(ds, tag):
    """Whether an element has a value. A sequence has one when an item does:
    a code sequence needs a code, not only a meaning, and an SCP may return
    an empty Type 2 sequence as no item or as one empty item."""
    if tag not in ds:
        return False
    vr, v = ds[tag]
    if vr == "SQ":
        # Code Value, Long Code Value, URN Code Value
        codes = (0x00080100, 0x00080119, 0x00080120) if MWL_NESTED.get(tag) is _CODE else None
        return any(_has_value(it, t) for it in v for t in codes or it)
    if vr == "PN":
        return bool(v.strip(b" \x00\\^="))
    if vr in _TEXT_VR or vr in _ASCII_VR:
        return bool(v.strip(b" \x00\\"))
    return bool(v)


def match_name(key, value):
    """PN matching: wild cards, no regard to case; each component group of
    the key is compared with the same group of the value."""
    def norm(s):
        return "^".join(c.strip() for c in s.split("^")).rstrip("^").casefold()

    groups = value.split("=")
    for i, k in enumerate(key.split("=")):
        if not k.strip(" ^"):
            continue
        v = norm(groups[i]) if i < len(groups) else ""
        pat = "".join(".*" if c == "*" else "." if c == "?" else re.escape(c)
                      for c in re.sub(r"\*+", "*", norm(k)))
        if not v or not re.fullmatch(pat, v, re.S):
            return False
    return True


def _date(s):
    if not re.fullmatch(r"[0-9]{8}", s):
        return None
    try:
        datetime.date(int(s[:4]), int(s[4:6]), int(s[6:]))
    except ValueError:
        return None
    return s


def _time(s):
    """HH[MM[SS[.F]]] as HHMMSS; a fraction of the last second counts as that second."""
    if not re.fullmatch(r"[0-9]{2}([0-9]{2}([0-9]{2}(\.[0-9]{1,6})?)?)?", s):
        return None
    s = (s.split(".")[0] + "0000")[:6]
    return s if s[:2] < "24" and s[2:4] < "60" and s[4:] <= "60" else None


def match_start(date_key, time_key, date_value, time_value):
    """(date matches, time matches) of a scheduled start. A date range and a
    time range together are one period (PS3.4 C.2.2.2.5, Table K.6-1)."""
    d, t = _date(date_value), _time(time_value)
    lo, _, hi = date_key.partition("-")
    hi = hi or lo
    date_ok = d is not None and lo <= d <= hi
    if not time_key:
        return date_ok, True
    tlo, _, thi = time_key.partition("-")
    return date_ok, d is not None and t is not None and lo + tlo <= d + t <= hi + thi


def match_keys(keys, top, step, terms, step_terms):
    """{key name: whether the returned item matches it} (DVT-SRS-203)."""
    m = {}
    for name, tag, ds, tt in (("ScheduledStationAETitle", 0x00400001, step, step_terms),
                              ("Modality", 0x00080060, step, step_terms), ("PatientID", 0x00100020, top, terms)):
        if keys.get(name):  # Scheduled Station AE Title may hold several values
            m[name] = _strip(keys[name]) in [_strip(x) for x in _text(ds, tag, tt).split("\\")]
    if keys.get("PatientName"):
        m["PatientName"] = match_name(keys["PatientName"], _text(top, 0x00100010, terms))
    if keys.get("ScheduledPerformingPhysicianName"):
        m["ScheduledPerformingPhysicianName"] = match_name(
            keys["ScheduledPerformingPhysicianName"], _text(step, 0x00400006, step_terms))
    dk, tk = keys.get("ScheduledProcedureStepStartDate", ""), keys.get("ScheduledProcedureStepStartTime", "")
    if dk:
        d, t = match_start(dk, tk, _text(step, 0x00400002, step_terms), _text(step, 0x00400003, step_terms))
        m["ScheduledProcedureStepStartDate"] = d
        if tk:
            m["ScheduledProcedureStepStartTime"] = t
    return m


def _returned_items(ds, tag):
    """The items of a sequence; none when no item holds a value, because an
    SCP may return an empty sequence as one empty item."""
    vr, v = ds.get(tag, ("SQ", []))
    return v if vr == "SQ" and any(_has_value(it, t) for it in v for t in it) else []


def rad5_facts(top, step, terms):
    """What Go needs for the RAD-5 rules (DVT-SRS-207): counts and one match
    result, no value."""
    def codes(ds, tag):
        items = _returned_items(ds, tag)
        return {"items": len(items), "with_meaning": sum(_MEANING[1] in it for it in items)}

    study = _text(top, 0x0020000D, terms)
    refs = _returned_items(top, 0x00081110)
    return {"requested_procedure_codes": codes(top, 0x00321064), "protocol_codes": codes(step, 0x00400008),
            "reason_codes": codes(top, RAD5_REASON[1]), "study_references": len(refs),
            "study_reference_matches": bool(study) and bool(refs) and all(_text(it, 0x00081155, terms) == study for it in refs)}


def worklist_order(top, step, terms, step_terms):
    """The patient and order attributes a later mpps step copies from this
    item (DVT-SRS-194). Lab targets only."""
    def codes(ds, tag, tt):
        found = []
        for it in _returned_items(ds, tag):
            for kind, t in (("CodeValue", 0x00080100), ("LongCodeValue", 0x00080119), ("URNCodeValue", 0x00080120)):
                if _has_value(it, t):
                    found.append({"kind": kind, "value": _text(it, t, tt), "scheme": _text(it, 0x00080102, tt),
                                  "version": _text(it, 0x00080103, tt), "meaning": _text(it, 0x00080104, tt)})
                    break
        return found

    def refs(tag):
        its = [{"class": _text(it, 0x00081150, terms), "instance": _text(it, 0x00081155, terms)}
               for it in _returned_items(top, tag)]
        return [r for r in its if r["class"] and r["instance"]]

    doc = {k: _text(top, t, terms) for k, t in (
        ("patient_name", 0x00100010), ("patient_id", 0x00100020), ("patient_birth_date", 0x00100030),
        ("patient_sex", 0x00100040), ("study_instance_uid", 0x0020000D), ("accession_number", 0x00080050),
        ("requested_procedure_id", 0x00401001), ("requested_procedure_description", 0x00321060))}
    doc.update({k: _text(step, t, step_terms) for k, t in (
        ("sps_id", 0x00400009), ("sps_description", 0x00400007), ("modality", 0x00080060))})
    doc.update(referenced_study=refs(0x00081110), referenced_patient=refs(0x00081120),
               requested_procedure_codes=codes(top, 0x00321064, terms), protocol_codes=codes(step, 0x00400008, step_terms))
    return doc


def worklist_item(index, data, explicit, keys, expect, mask, profile="", orders=False):
    """What Go needs to judge one pending response. data is None when the
    response had no identifier."""
    if data is None:
        return {"index": index, "identifier": "missing"}
    if len(data) > MWL_MAX_IDENTIFIER:
        return {"index": index, "identifier": "too_large"}
    try:
        ds = read_dataset(data, explicit)
    except BadDataset:
        return {"index": index, "identifier": "undecodable"}
    if not ds:
        return {"index": index, "identifier": "missing"}
    sq = ds.get(SPS_TAG, ("SQ", []))
    steps = sq[1] if sq[0] == "SQ" else []
    step = steps[0] if steps else {}
    terms = _charset(ds, [])
    step_terms = _charset(step, terms)
    matched = match_keys(keys, ds, step, terms, step_terms)
    attrs = []

    def add(name, present, has_value, text, match=None):
        a = {"name": name, "present": present, "empty": not has_value}
        if match is not None:
            a["matched"] = match
        if not mask and text:
            a["value"] = text[:MWL_MAX_VALUE]
        attrs.append(a)

    for prefix, node, tt, table in (("", ds, terms, MWL_TOP),
                                    ("ScheduledProcedureStepSequence.", step, step_terms, MWL_SPS)):
        for name, tag, _ in table:
            add(prefix + name, tag in node, _has_value(node, tag), _text(node, tag, tt), matched.get(name))
            if MWL_NESTED.get(tag) is _REF_SOP and _has_value(node, tag):
                its = node[tag][1]
                for sub, st, _ in _REF_SOP:
                    add(f"{prefix}{name}.{sub}", all(st in it for it in its),
                        all(_has_value(it, st) for it in its), _text(its[0], st, tt))
    acc, sid = _text(ds, 0x00080050, terms), _text(step, 0x00400009, step_terms)
    more = {"rad5": rad5_facts(ds, step, terms)} if profile else {}
    if orders and not mask:
        more["order"] = worklist_order(ds, step, terms, step_terms)
    return {**more, "index": index, "identifier": "ok", "sps_count": len(steps), "attributes": attrs,
            "charset_errors": [{"name": n, "reason": r} for n, r in check_text(ds)],
            "expected": [i for i, (k, v) in enumerate(expect)
                         if _strip(v) == (acc if k == "accession_number" else sid)]}


def _mwl_query(keys, profile=""):
    """The C-FIND-RQ identifier: every return key empty, the matching keys
    with their values at their own level."""
    code = _CODE + ((_MEANING,) if profile else ())
    nested = {tag: code if sub is _CODE else sub for tag, sub in {**MWL_NESTED, RAD5_REASON[1]: _CODE}.items()}
    from pydicom.dataset import Dataset
    from pydicom.sequence import Sequence

    def level(table):
        ds = Dataset()
        for name, tag, vr in table:
            if vr == "SQ":
                setattr(ds, name, Sequence([level(nested[tag])]))
            else:
                setattr(ds, name, keys.get(name) or None)
        return ds

    q = level(MWL_TOP + ((RAD5_REASON,) if profile else ()))
    q.ScheduledProcedureStepSequence = Sequence([level(MWL_SPS)])
    if not all(v.isascii() for v in keys.values()):
        q.SpecificCharacterSet = "ISO_IR 192"
    return q


def cmd_mwl(args):
    xs = Exchanges(f"{args.host}:{args.port}")
    doc = {"masked": bool(args.mask_values), "associated": False, "ended": "", "received": 0,
           "cancelled": False, "final_status": None, "final_identifier": False, "items": []}
    try:
        _mwl_run(args, xs, doc)
    except Exception as e:
        # The class only: an exception text could hold a returned value (DVT-SRS-192).
        x = next((x for x in xs.items if "_t0" in x), None) or xs.start("dimse", "C-FIND")
        x.pop("association", None)
        xs.done(x, "error", "engine", f"worker error: {e.__class__.__name__}")
        doc["ended"] = "error"
    doc["exchanges"] = xs.doc()
    _TLS["used"] = False  # the TLS facts are in the exchanges
    out(doc)


def _mwl_run(args, xs, doc):
    import collections

    keys = {k: v for k, v in (
        ("ScheduledStationAETitle", args.station_aet), ("ScheduledProcedureStepStartDate", args.start_date),
        ("ScheduledProcedureStepStartTime", args.start_time), ("Modality", args.modality),
        ("PatientID", args.patient_id), ("PatientName", args.patient_name),
        ("ScheduledPerformingPhysicianName", args.performing_physician)) if v}
    expect = [tuple(e.split("=", 1)) for e in args.expect or []]
    responses = collections.deque()

    def on_dimse(event):  # runs before pynetdicom hands the response to _mwl_find
        m = event.message
        cs = m.command_set
        data = m.data_set.getvalue() if m.data_set is not None else b""
        responses.append({"status": cs.get("Status"), "to": cs.get("MessageIDBeingRespondedTo"),
                          "has_data": cs.get("CommandDataSetType") != 0x0101, "data": data,
                          "comment": str(cs.get("ErrorComment") or "")})

    query = _mwl_query(keys, args.profile)
    assoc, info, syntax = _workflow_associate(args, xs, MWL_SOP_CLASS, "Modality Worklist", on_dimse)
    if assoc is None:
        return
    doc["associated"] = True

    try:
        _mwl_find(assoc, query, args, keys, expect, syntax == EXPLICIT_LE, responses, xs, doc)
    finally:
        if doc["ended"] != "final" and assoc.is_established:
            assoc.abort()
    if doc["ended"] == "final":
        _workflow_release(assoc, info, xs)


def _workflow_associate(args, xs, sop_class, name, on_dimse):
    """[TLS and] association of a workflow step with one presentation context:
    (association, its record, transfer syntax), or (None, None, "") with the
    reason in the exchanges."""
    from pynetdicom import evt

    answers = []

    def on_acse(event):
        answers.append(event.primitive)

    x = xs.start("tls", "TLS-HANDSHAKE") if args.tls else xs.start("dimse", "A-ASSOCIATE")
    ae = _ae(args)
    ae.add_requested_context(sop_class, [IMPLICIT_LE, EXPLICIT_LE])
    assoc = _associate(ae, args, handlers=[(evt.EVT_DIMSE_RECV, on_dimse), (evt.EVT_ACSE_RECV, on_acse)])
    if args.tls:
        if _TLS["facts"] is None:
            msg = _TLS["error"] or "no TLS connection was established"
            x["tls"] = {"version": "", "cipher": "", "verified": False, "client_cert_sent": False}
            xs.done(x, "error", "config" if msg.endswith("nothing was sent") else "tls", msg)
            return None, None, ""
        x["tls"] = _TLS["facts"]
        xs.done(x)
        x = xs.start("dimse", "A-ASSOCIATE")
    info = {"result": "no_response", "released": False, "contexts": [{
        "id": 1, "abstract_syntax": sop_class, "proposed_transfer_syntaxes": [IMPLICIT_LE, EXPLICIT_LE],
        "result": "missing"}]}
    x["association"] = info
    if not assoc.is_established:
        _workflow_not_associated(assoc, answers, info, x, xs, name)
        return None, None, ""
    cx = assoc.accepted_contexts[0]
    syntax = str(cx.transfer_syntax[0])
    info["result"] = "accepted"
    info["impl_class_uid"] = str(assoc.acceptor.implementation_class_uid or "")
    info["impl_version"] = str(assoc.acceptor.implementation_version_name or "")
    info["contexts"][0].update(id=cx.context_id, result="accepted", accepted_transfer_syntax=syntax)
    xs.done(x)
    return assoc, info, syntax


def _workflow_release(assoc, info, xs):
    x = xs.start("dimse", "A-RELEASE")
    if assoc.is_established:
        assoc.release()
    info["released"] = bool(assoc.is_released)
    if info["released"]:
        xs.done(x)
    else:
        xs.done(x, "error", "protocol", "the target did not release the association")


def _workflow_not_associated(assoc, answers, info, x, xs, name):
    a = answers[0] if answers else getattr(assoc, "libredvt_refusal", None)
    result = getattr(a, "result", None)
    if assoc.is_rejected and result:
        info["result"] = "rejected"
        info["reject"] = {"result": int(result), "source": int(getattr(a, "result_source", 0) or 0),
                          "reason": int(getattr(a, "diagnostic", 0) or 0)}
        info["contexts"][0].update(result="rejected", reason="association rejected")
        xs.done(x, "refused")
    elif result == 0:
        info["result"] = "accepted"
        info["contexts"][0].update(result="rejected", reason=f"{name} context not accepted")
        xs.done(x, "refused")
    elif assoc.is_aborted and a is not None:
        info["result"] = "aborted"
        xs.done(x, "error", "protocol", "the target aborted the association")
    else:
        xs.done(x, "error", "connection_closed", "no association (connection failed, closed or no answer)")


def _mwl_find(assoc, query, args, keys, expect, explicit, responses, xs, doc):
    """One C-FIND-RQ and its responses, all within the step timeout; C-CANCEL
    once when more than --max-items items arrive (DVT-SRS-205)."""
    deadline = time.monotonic() + args.timeout
    x = xs.start("dimse", "C-FIND")
    x["direction"], x["dimse"] = "out", {"message_id": 1, "sop_class_uid": MWL_SOP_CLASS}
    replies = assoc.send_c_find(query, MWL_SOP_CLASS, msg_id=1)
    xs.done(x)
    while True:
        left = deadline - time.monotonic()
        if left <= 0:
            doc["ended"] = "timeout"
            return
        assoc.dimse_timeout = left
        status, _ = next(replies, (None, None))
        if _status(status) is None or not responses:
            doc["ended"] = "timeout" if deadline - time.monotonic() < 0.05 else "closed"
            return
        r = responses.popleft()
        st = int(r["status"])
        pending = st in (0xFF00, 0xFF01)
        if pending:
            doc["received"] += 1
        if not pending or doc["received"] <= args.max_items + 1:  # an endless peer must not fill the evidence
            x = xs.start("dimse", "C-FIND")
            x["direction"], x["dimse_status"] = "in", f"0x{st:04X}"
            x["dimse"] = {"message_id": int(r["to"] or 0), "status": x["dimse_status"]}
            if r["comment"] and not args.mask_values:
                x["dimse"]["error_comment"] = r["comment"][:MWL_MAX_VALUE]
            if r["to"] == 1:
                xs.done(x)
            else:
                xs.done(x, "error", "protocol", "response to another message")
        if not pending:
            doc["ended"], doc["final_status"], doc["final_identifier"] = "final", st, bool(r["has_data"])
            return
        if doc["received"] <= args.max_items:
            doc["items"].append(worklist_item(doc["received"], r["data"] if r["has_data"] else None,
                                              explicit, keys, expect, args.mask_values, args.profile, args.orders))
        elif not doc["cancelled"]:
            x = xs.start("dimse", "C-CANCEL")
            x["direction"], x["dimse"] = "out", {"message_id": 1, "sop_class_uid": MWL_SOP_CLASS}
            assoc.send_c_cancel(1, query_model=MWL_SOP_CLASS)
            xs.done(x)
            doc["cancelled"] = True


# ---------------------------------------------------------------- mpps
#
# Modality Performed Procedure Step, N-CREATE and N-SET (DVT-SRS-220..225).
# Go supplies every UID and value; this side builds the messages, sends them
# in a fixed order and reports each answer. It judges nothing: it only stops
# when going on would make no sense.

MPPS_SOP_CLASS = "1.2.840.10008.3.1.2.3.3"
MPPS_RESPONSES = {"N-CREATE": 0x8140, "N-SET": 0x8120}


def _performed(status):
    """Whether an operation was performed: Success or a warning (PS3.7 Annex C)."""
    return status is not None and (status in (0x0000, 0x0001, 0x0107, 0x0116) or status >> 12 == 0xB)


def _make(**values):
    from pydicom.dataset import Dataset

    ds = Dataset()
    for name, v in values.items():
        setattr(ds, name, v)
    return ds


def _codes(codes):
    from pydicom.sequence import Sequence

    items = []
    for c in codes:
        it = _make(**{c["kind"]: c["value"]})
        if c["scheme"]:
            it.CodingSchemeDesignator = c["scheme"]
        if c["version"]:
            it.CodingSchemeVersion = c["version"]
        it.CodeMeaning = c["meaning"] or c["value"][:64]  # Type 1 here, Type 3 in a worklist item
        items.append(it)
    return Sequence(items)


def _refs(refs):
    from pydicom.sequence import Sequence

    return Sequence([_make(ReferencedSOPClassUID=r["class"], ReferencedSOPInstanceUID=r["instance"]) for r in refs])


def mpps_create(req, status="IN PROGRESS"):
    """The N-CREATE attribute list: every Type 1 and Type 2 attribute of
    PS3.4 Table F.7.2-1. What the final N-SET sets is created empty here,
    because an attribute must be created before it can be set (F.7.2.1.2)."""
    from pydicom.sequence import Sequence

    o = req["order"]
    ds = _make(
        ScheduledStepAttributesSequence=Sequence([_make(
            StudyInstanceUID=o["study_instance_uid"], ReferencedStudySequence=_refs(o["referenced_study"]),
            AccessionNumber=o["accession_number"], RequestedProcedureID=o["requested_procedure_id"],
            RequestedProcedureDescription=o["requested_procedure_description"],
            ScheduledProcedureStepID=o["sps_id"], ScheduledProcedureStepDescription=o["sps_description"],
            ScheduledProtocolCodeSequence=_codes(o["protocol_codes"]))]),
        PatientName=o["patient_name"], PatientID=o["patient_id"], PatientBirthDate=o["patient_birth_date"],
        PatientSex=o["patient_sex"], ReferencedPatientSequence=_refs(o["referenced_patient"]),
        PerformedProcedureStepID=req["pps_id"], PerformedStationAETitle=req["station_aet"],
        PerformedStationName="", PerformedLocation="",
        PerformedProcedureStepStartDate=req["date"], PerformedProcedureStepStartTime=req["time"],
        PerformedProcedureStepStatus=status, PerformedProcedureStepDescription="",
        PerformedProcedureTypeDescription="", ProcedureCodeSequence=_codes(o["requested_procedure_codes"]),
        PerformedProcedureStepEndDate="", PerformedProcedureStepEndTime="",
        Modality=o["modality"], StudyID=o["study_id"], PerformedProtocolCodeSequence=Sequence([]),
        PerformedSeriesSequence=Sequence([]))
    if o["requested_procedure_codes"]:  # Type 3
        ds.ScheduledStepAttributesSequence[0].RequestedProcedureCodeSequence = _codes(o["requested_procedure_codes"])
    if not json.dumps(o, ensure_ascii=False).isascii():
        ds.SpecificCharacterSet = "ISO_IR 192"
    return ds


def mpps_final(req, status, series):
    """The N-SET modification list with the final state: all that Table
    F.7.2-1 requires then, and nothing it does not allow in an N-SET."""
    from pydicom.sequence import Sequence

    return _make(
        PerformedProcedureStepStatus=status, PerformedProcedureStepEndDate=req["date"],
        PerformedProcedureStepEndTime=req["time"],
        PerformedSeriesSequence=Sequence([_make(
            PerformingPhysicianName="", ProtocolName="LIBREDVT TEST", OperatorsName="", SeriesInstanceUID=s["uid"],
            SeriesDescription="", RetrieveAETitle="", ReferencedImageSequence=_refs(s["images"]),
            ReferencedNonImageCompositeSOPInstanceSequence=_refs(s["others"])) for s in series]))


def mpps_series(req):
    """The instances to reference by series (DVT-SRS-224): (series, count).
    The SOP Class comes from the file that was sent."""
    from pydicom import dcmread

    series, count = {}, 0
    for f in req["files"]:
        ds = dcmread(f["file"], stop_before_pixels=True, specific_tags=["SOPClassUID", "SOPInstanceUID", "SeriesInstanceUID", "Rows"])
        if str(ds.get("SOPInstanceUID")) != f["instance"] or str(ds.get("SeriesInstanceUID")) != f["series"]:
            raise ValueError("a stored file changed since it was sent")
        s = series.setdefault(f["series"], {"uid": f["series"], "images": [], "others": []})
        s["images" if "Rows" in ds else "others"].append({"class": str(ds.SOPClassUID), "instance": f["instance"]})
        count += 1
    return list(series.values()) or [{"uid": req["series_uid"], "images": [], "others": []}], count


def cmd_mpps(args):
    req = json.load(sys.stdin)
    xs = Exchanges(f"{args.host}:{args.port}")
    series, count = mpps_series(req)  # before anything is sent
    doc = {"associated": False, "sent": [], "references": count}
    try:
        _mpps_run(args, req, series, xs, doc)
    except Exception as e:
        x = next((x for x in xs.items if "_t0" in x), None) or xs.start("dimse", "A-RELEASE")
        x.pop("association", None)
        xs.done(x, "error", "engine", f"worker error: {e.__class__.__name__}")
    doc["exchanges"] = xs.doc()
    _TLS["used"] = False  # the TLS facts are in the exchanges
    out(doc)


def _mpps_run(args, req, series, xs, doc):
    responses = []

    def on_dimse(event):
        cs = event.message.command_set
        responses.append({k: cs.get(k) for k in ("CommandField", "Status", "MessageIDBeingRespondedTo", "ErrorComment",
                                                 "ErrorID", "AffectedSOPClassUID", "AffectedSOPInstanceUID")})

    assoc, info, _ = _workflow_associate(args, xs, MPPS_SOP_CLASS, "Modality Performed Procedure Step", on_dimse)
    if assoc is None:
        return
    doc["associated"] = True

    def send(case, op, ds, uid):
        """Send one request; its status, or None when there was no usable answer."""
        n = len(doc["sent"]) + 1
        doc["sent"].append(case)
        responses.clear()
        started = time.monotonic()
        x = xs.start("dimse", op)
        x["direction"] = "out"
        x["dimse"] = {"message_id": n, "sop_class_uid": MPPS_SOP_CLASS, "sop_instance_uid": uid}
        if assoc.is_established:
            (assoc.send_n_create if op == "N-CREATE" else assoc.send_n_set)(ds, MPPS_SOP_CLASS, uid, msg_id=n)
        waited = time.monotonic() - started
        xs.done(x)
        x = xs.start("dimse", op)
        x["direction"] = "in"
        if not responses:
            if waited >= args.timeout - 0.05:
                xs.done(x, "error", "timeout", f"no response to the {op} request in time")
            else:
                xs.done(x, "error", "connection_closed", f"the association ended without a usable response to the {op} request")
            return None
        r = responses[0]
        status = r["Status"]
        x["dimse"] = {"message_id": int(r["MessageIDBeingRespondedTo"] or 0),
                      "sop_class_uid": str(r["AffectedSOPClassUID"] or ""),
                      "sop_instance_uid": str(r["AffectedSOPInstanceUID"] or "")}
        if status is not None:
            x["dimse_status"] = x["dimse"]["status"] = f"0x{int(status):04X}"
        if r["ErrorComment"]:
            x["dimse"]["error_comment"] = str(r["ErrorComment"])[:64]
        if r["ErrorID"] is not None:
            x["dimse"]["error_id"] = int(r["ErrorID"])
        if r["CommandField"] != MPPS_RESPONSES[op] or r["MessageIDBeingRespondedTo"] != n or status is None or len(responses) != 1:
            xs.done(x, "error", "protocol", f"the answer to the {op} request is not one matching response with a status")
            return None
        xs.done(x)
        return int(status)

    try:
        _mpps_messages(req, series, send)
    finally:
        if assoc.is_established and any("error" in x for x in xs.items):
            assoc.abort()
    if assoc.is_established:
        _workflow_release(assoc, info, xs)


def _mpps_messages(req, series, send):
    """The messages of a phase, in order. Each wrong request is valid except
    for the one thing it tests (DVT-SRS-222)."""
    uid, phase, final = req["uid"], req["phase"], req["final"]
    if phase == "cleanup":  # DVT-SRS-225
        for u in req["cleanup"]:
            if send("cleanup", "N-SET", mpps_final(req, "DISCONTINUED", series), u) is None:
                return
        return
    if phase != "finish" and not _performed(send("create", "N-CREATE", mpps_create(req), uid)):
        return
    if phase == "start":
        return
    if req["refusals"]:
        if send("duplicate", "N-CREATE", mpps_create(req), uid) is None:
            return
        if send("not_in_progress", "N-CREATE", mpps_create(req, "COMPLETED"), req["wrong_uid"]) is None:
            return
    if _performed(send("final", "N-SET", mpps_final(req, final, series), uid)) and req["refusals"]:
        other = "DISCONTINUED" if final == "COMPLETED" else "COMPLETED"
        send("after_final", "N-SET", mpps_final(req, other, series), uid)


# ---------------------------------------------------------------- move

MAX_SCP_REJECTIONS = 20  # rejected associations kept as evidence


def cmd_move(args):
    from pydicom.dataset import Dataset
    from pydicom.filewriter import write_file_meta_info
    from pynetdicom import AE, ALL_TRANSFER_SYNTAXES, AllStoragePresentationContexts, evt
    from pynetdicom.sop_class import StudyRootQueryRetrieveInformationModelMove

    os.makedirs(args.out, exist_ok=True)
    received, lock = [], threading.Lock()

    def on_store(event):
        uid = str(event.request.AffectedSOPInstanceUID)
        name = hashlib.sha256(uid.encode()).hexdigest()[:32] + ".dcm"
        path = os.path.join(args.out, name)
        meta = event.file_meta
        if args.impl_uid:  # the file is written by LibreDVT, not pynetdicom (DVT-SRS-082)
            meta.ImplementationClassUID = args.impl_uid
        if args.impl_version:
            meta.ImplementationVersionName = args.impl_version
        # Write the bytes as received (no re-encoding), so pixel comparison is exact.
        with open(path, "wb") as fh:
            fh.write(b"\x00" * 128 + b"DICM")
            write_file_meta_info(fh, meta, enforce_standard=True)
            fh.write(event.request.DataSet.getvalue())
        with lock:
            received.append({"sop_instance_uid": uid, "file": path,
                             "transfer_syntax_uid": str(event.context.transfer_syntax),
                             "calling_aet": event.assoc.requestor.ae_title})
        return 0x0000

    scp = AE(ae_title=args.dest_aet)
    scp.network_timeout = args.timeout
    scp.dimse_timeout = args.timeout
    _identify(scp, args)
    for cx in AllStoragePresentationContexts:
        scp.add_supported_context(cx.abstract_syntax, ALL_TRANSFER_SYNTAXES)
    # Only the target may store to the built-in SCP during this step, and only
    # to the AE title it was told as Move Destination (DVT-SRS-030).
    scp.require_calling_aet = [args.called_aet]
    scp.require_called_aet = True
    rejections = []

    def on_rejected(event):
        rq = event.assoc.requestor.primitive
        with lock:
            if len(rejections) < MAX_SCP_REJECTIONS:
                rejections.append({"peer": str(event.assoc.requestor.address or ""),
                                   "calling_aet": rq.calling_ae_title, "called_aet": rq.called_ae_title})
    # With a TLS target the SCP listens with TLS too, never in clear text
    # (DVT-SRS-108).
    scp_log, scp_ctx = [], None
    if args.tls or args.scp_tls_cert:
        try:
            if not (args.tls and args.scp_tls_cert and args.scp_tls_key):
                raise ConfigError("a TLS move needs the Storage SCP certificate and key; nothing was sent")
            scp_ctx = _RecordingServerContext(scp_server_context(args), args.timeout, scp_log, lock)
        except ConfigError as e:
            _TLS["used"] = True
            _TLS["error"] = str(e)
            out({"associated": False, "rejected": False, "error": f"TLS: {e}", "received": [],
                 "scp_connections": []})
            return
    server = scp.start_server(("0.0.0.0", args.scp_port), block=False, ssl_context=scp_ctx,
                              evt_handlers=[(evt.EVT_C_STORE, on_store), (evt.EVT_REJECTED, on_rejected)])
    try:
        ae = _ae(args)
        ae.add_requested_context(StudyRootQueryRetrieveInformationModelMove)
        assoc = _associate(ae, args)
        if not assoc.is_established:
            out({"associated": False, **_assoc_failure(assoc), "received": [], "scp_connections": list(scp_log)})
            return
        moves = []
        for uid in args.study:
            q = Dataset()
            q.QueryRetrieveLevel = "STUDY"
            q.StudyInstanceUID = uid
            final, last = None, None
            for status, _ in assoc.send_c_move(q, args.dest_aet, StudyRootQueryRetrieveInformationModelMove):
                st = _status(status)
                if st is None:
                    continue
                last = status
                if st not in (0xFF00,):
                    final = st
            entry = {"study": uid, "final_status": final}
            if last is not None:
                for k in ("NumberOfCompletedSuboperations", "NumberOfFailedSuboperations",
                          "NumberOfWarningSuboperations"):
                    if k in last:
                        entry[k] = int(last.get(k))
            moves.append(entry)
        assoc.release()
        time.sleep(0.5)  # let the last store association finish
    finally:
        server.shutdown()
    with lock:
        rec = list(received)
        conns = list(scp_log)
        refused = list(rejections)
    doc = {"associated": True, "moves": moves, "received": rec, "scp_rejections": refused}
    if scp_ctx is not None:
        doc["scp_connections"] = conns
    out(doc)


# ---------------------------------------------------------------- compare

def _pixel_digest(path):
    ds, err = _read(path, pixels=True)
    if ds is None:
        return None, None, err
    raw = ds.get("PixelData")  # bytes as stored (encapsulated stays encapsulated)
    ts = str(ds.file_meta.TransferSyntaxUID) if hasattr(ds, "file_meta") and "TransferSyntaxUID" in ds.file_meta else ""
    return str(ds.get("SOPInstanceUID", "")), (hashlib.sha256(raw).hexdigest() if raw is not None else "", ts), None


def cmd_compare(args):
    recv = {}
    for name in sorted(os.listdir(args.received)):
        uid, dig, err = _pixel_digest(os.path.join(args.received, name))
        if uid:
            recv[uid] = (dig, os.path.join(args.received, name))
    results = []
    for f in args.sent:
        uid, dig, err = _pixel_digest(f)
        r = {"file": f, "sop_instance_uid": uid or ""}
        if err:
            r.update(match=False, error=err)
        elif uid not in recv:
            r.update(match=False, error="not received")
        else:
            (rdig, rts), rpath = recv[uid]
            sdig, sts = dig
            # Facts only; Go decides whether a transfer syntax change matters.
            r.update(received=rpath, sent_pixel_sha256=sdig, received_pixel_sha256=rdig,
                     sent_transfer_syntax=sts, received_transfer_syntax=rts,
                     match=(sdig == rdig))
            if not r["match"]:
                r["error"] = "pixel data differs"
        results.append(r)
    out({"files": results})


# ---------------------------------------------------------------- DICOMweb (DVT-SRS-111..136, -151, -154, -155)
#
# A plain HTTP/1.1 client on the standard library (http.client over the one
# TLS context factory). Every request is one connection, opened after the
# previous one closed, so a target never sees parallel traffic
# (DVT-SRS-155). Redirects are never followed (DVT-SRS-151). The worker
# reports facts; Go decides.

REDACTED = "[REDACTED]"
TOKEN_CHARS = set("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~+/")
MIN_TOKEN = 16
DICOM_JSON = "application/dicom+json"
ACCEPT_MULTIPART = 'multipart/related; type="application/dicom"'
UNIQUE_KEY = {"studies": "0020000D", "series": "0020000E", "instances": "00080018"}
TAG_STUDY, TAG_SERIES, TAG_SOP, TAG_CLASS = "0020000D", "0020000E", "00080018", "00080016"


class WebConfigError(Exception):
    """A DICOMweb setting or keyword is unusable: nothing was sent."""


class LimitError(Exception):
    """A configured size limit was reached (DVT-SRS-154)."""


def _read_token(path):
    """The bearer token from its file (DVT-SRS-111, -153). Errors never quote it."""
    try:
        with open(path, "rb") as fh:
            raw = fh.read(1 << 20)
    except OSError:
        raise WebConfigError("auth token file not readable") from None
    try:
        tok = raw.decode("ascii").rstrip("\r\n")
    except UnicodeDecodeError:
        raise WebConfigError("auth token file is not ASCII") from None
    body = tok.rstrip("=")
    if ("\r" in tok or "\n" in tok or len(tok) < MIN_TOKEN or not body
            or any(c not in TOKEN_CHARS for c in body)):
        raise WebConfigError(f"auth token must be one line of at least {MIN_TOKEN} RFC 6750 token characters")
    return tok


def _is_loopback(host):
    if host.lower() == "localhost":
        return True
    import ipaddress
    try:
        return ipaddress.ip_address(host.strip("[]")).is_loopback
    except ValueError:
        return False


def media_type(value):
    """(lower-case media type, {param: value}) of a Content-Type value."""
    if value is None:
        return "", {}
    parts, cur, quoted = [], "", False
    for ch in value:
        if ch == '"':
            quoted = not quoted
            cur += ch
        elif ch == ";" and not quoted:
            parts.append(cur)
            cur = ""
        else:
            cur += ch
    parts.append(cur)
    params = {}
    for p in parts[1:]:
        if "=" not in p:
            continue
        k, v = p.split("=", 1)
        v = v.strip()
        if len(v) >= 2 and v[0] == v[-1] == '"':
            v = v[1:-1]
        params[k.strip().lower()] = v
    return parts[0].strip().lower(), params


class Web:
    """One DICOMweb target: base URL, TLS, token, limits; records exchanges."""

    def __init__(self, args):
        import urllib.parse

        u = urllib.parse.urlsplit(args.base_url)
        if u.scheme not in ("http", "https") or not u.hostname or u.username or u.query or u.fragment:
            raise WebConfigError("base URL must be http(s)://host[:port][/path] without user-info, query or fragment")
        self.args = args
        self.https = u.scheme == "https"
        self.host = u.hostname
        self.port = u.port or (443 if self.https else 80)
        self.netloc = u.netloc
        self.origin = (u.scheme, self.host.lower(), self.port)
        self.base = f"{u.scheme}://{u.netloc}"
        self.path = u.path.rstrip("/")
        self.timeout = args.timeout
        self.xs = Exchanges(args.base_url)
        self.token = None
        if args.token_file:
            if not self.https and not _is_loopback(self.host):
                # DVT-SRS-112: never a token in clear text off the host.
                raise WebConfigError("a bearer token over http is only sent to a loopback host")
            self.token = _read_token(args.token_file)
        self.ctx = None
        if self.https:
            args.host = self.host  # name checked against the certificate unless --server-name
            try:
                self.ctx = tls_client_context(args)
            except ConfigError as e:
                raise WebConfigError(str(e)) from None

    def url(self, target):
        return self.base + target

    def same_origin(self, url):
        import urllib.parse

        u = urllib.parse.urlsplit(url)
        try:
            port = u.port or (443 if u.scheme == "https" else 80)
        except ValueError:
            return False
        return (u.scheme, (u.hostname or "").lower(), port) == self.origin

    def request(self, method, target, accept, body=None, content_type=None, max_bytes=None):
        """One request on its own connection. Returns (status, content type,
        body, exchange) or None when it failed (the failure is in the
        exchange)."""
        import http.client

        a = self.args
        max_bytes = max_bytes or a.max_response_bytes
        url = self.url(target)
        x = self.xs.start("http", method)
        x["endpoint"] = url
        headers = [("Host", self.netloc), ("Accept", accept), ("User-Agent", f"LibreDVT-worker/{WORKER_VERSION}"),
                   ("Connection", "close")]
        if body is not None:
            headers += [("Content-Type", content_type), ("Content-Length", str(len(body)))]
        if self.token and self.same_origin(url):  # own origin only (DVT-SRS-111)
            headers.append(("Authorization", "Bearer " + self.token))
        rec = {}
        for k, v in headers:
            rec.setdefault(k, []).append(REDACTED if k.lower() == "authorization" else v)
        info = {"method": method, "url": url, "request_headers": rec, "status": 0}
        x["http"] = info
        try:
            sock = socket.create_connection((self.host, self.port), timeout=self.timeout)
        except Exception as e:
            _, kind, msg = classify_error(e)
            self.xs.done(x, "error", kind, msg)
            return None
        try:
            if self.ctx is not None:
                try:
                    ts = self.ctx.wrap_socket(sock, server_hostname=a.server_name or self.host,
                                              do_handshake_on_connect=False)
                    ts.settimeout(self.timeout)
                    ts.do_handshake()
                except Exception as e:
                    obs, kind, msg = classify_error(e)
                    t = {"version": "", "cipher": "", "verified": False, "client_cert_sent": False}
                    if obs == "cert_verify_failed":
                        t["verify_error"] = msg
                    x["tls"] = t
                    self.xs.done(x, "error", kind, msg)
                    return None
                x["tls"] = tls_facts(ts, bool(getattr(a, "client_cert", None)))
                sock = ts
            conn = http.client.HTTPConnection(self.host, self.port, timeout=self.timeout)
            conn.sock = sock
            conn.putrequest(method, target, skip_host=True, skip_accept_encoding=True)
            for k, v in headers:
                conn.putheader(k, v)
            conn.endheaders()
            if body is not None:
                view = memoryview(body)
                for i in range(0, len(body), 1 << 16):
                    conn.send(view[i:i + (1 << 16)])
            resp = conn.getresponse()
            info["status"] = resp.status
            rh = {}
            for k, v in resp.getheaders():
                rh.setdefault(k, []).append(REDACTED if k.lower() in ("authorization", "set-cookie") else v)
            info["response_headers"] = rh
            data = bytearray()
            while True:
                chunk = resp.read(1 << 20)
                if not chunk:
                    break
                data += chunk
                if len(data) > max_bytes:
                    raise LimitError(f"response body larger than the limit ({max_bytes} bytes)")
            data = bytes(data)
            if resp.length:  # Content-Length promised more than arrived
                raise http.client.IncompleteRead(data, resp.length)
        except LimitError as e:
            self.xs.done(x, "error", "limit", str(e))
            return None
        except http.client.IncompleteRead as e:
            self.xs.done(x, "error", "protocol", f"truncated response body ({len(e.partial)} bytes, more expected)")
            return None
        except (http.client.HTTPException, ValueError) as e:
            self.xs.done(x, "error", "protocol", f"malformed HTTP response: {e.__class__.__name__}: {e}")
            return None
        except Exception as e:
            _, kind, msg = classify_error(e)
            self.xs.done(x, "error", kind, msg)
            return None
        finally:
            try:
                sock.close()
            except Exception:
                pass
        ctype = resp.getheader("Content-Type") or ""
        b = {"content_type": ctype, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}
        mt, _ = media_type(ctype)
        if data and not mt.startswith("multipart/") and a.max_excerpt > 0:
            b["excerpt"] = data[:a.max_excerpt].decode("utf-8", "replace")
            if len(data) > a.max_excerpt:
                b["excerpt_truncated"] = True
        info["body"] = b
        self.xs.done(x)
        return resp.status, ctype, data, x

    def fail(self, x, kind, message):
        """Turn a completed exchange into a failed one (protocol or limit
        error found while reading its body)."""
        x["outcome"] = "error"
        x["error"] = {"kind": kind, "message": message}


def parse_multipart(ctype, body, max_parts, max_part_bytes):
    """Strict multipart/related parser (RFC 2046 §5.1, RFC 2387). Returns a
    list of (headers, data). Raises ValueError (protocol) or LimitError."""
    mt, params = media_type(ctype)
    if mt != "multipart/related":
        raise ValueError(f"Content-Type is {mt or 'missing'}, not multipart/related")
    boundary = params.get("boundary", "")
    if not boundary or len(boundary) > 70:
        raise ValueError("no usable boundary parameter in the Content-Type")
    delim = b"--" + boundary.encode("latin-1")
    if body.startswith(delim):
        pos = 0
    else:
        i = body.find(b"\r\n" + delim)
        if i < 0:
            raise ValueError("the body does not contain the boundary from the Content-Type")
        pos = i + 2
    parts = []
    while True:
        pos += len(delim)
        if body[pos:pos + 2] == b"--":
            return parts  # closing delimiter
        j = pos
        while body[j:j + 1] in (b" ", b"\t"):
            j += 1
        if body[j:j + 2] != b"\r\n":
            raise ValueError("a boundary delimiter is not followed by CRLF or '--' (truncated or malformed body)")
        hstart = j + 2
        if body[hstart:hstart + 2] == b"\r\n":
            hraw, dstart = b"", hstart + 2
        else:
            hend = body.find(b"\r\n\r\n", hstart)
            if hend < 0:
                raise ValueError(f"part {len(parts) + 1}: headers not terminated")
            hraw, dstart = body[hstart:hend], hend + 4
        headers = {}
        for line in hraw.split(b"\r\n") if hraw else []:
            if b":" not in line:
                raise ValueError(f"part {len(parts) + 1}: malformed header line")
            k, v = line.split(b":", 1)
            headers[k.decode("latin-1").strip().lower()] = v.decode("latin-1").strip()
        # Next delimiter: CRLF--boundary followed by '--' or LWSP*CRLF. The
        # boundary text elsewhere in the data does not end the part.
        k = dstart
        while True:
            k = body.find(b"\r\n" + delim, k)
            if k < 0:
                raise ValueError(f"part {len(parts) + 1}: no closing boundary delimiter (truncated body)")
            after = k + 2 + len(delim)
            rest = body[after:after + 2]
            m = after
            while body[m:m + 1] in (b" ", b"\t"):
                m += 1
            if rest == b"--" or body[m:m + 2] == b"\r\n" or after == len(body):
                break
            k += 1
        data = body[dstart:k]
        if len(data) > max_part_bytes:
            raise LimitError(f"part {len(parts) + 1} is larger than the limit ({max_part_bytes} bytes)")
        parts.append((headers, data))
        if len(parts) > max_parts:
            raise LimitError(f"more than {max_parts} parts (limit)")
        pos = k + 2


def _keyword_tag(key):
    """8-hex tag for a keyword or tag (pydicom's dictionary), or WebConfigError."""
    from pydicom.datadict import tag_for_keyword

    if len(key) == 8 and all(c in "0123456789abcdefABCDEF" for c in key):
        return key.upper()
    t = tag_for_keyword(key)
    if t is None:
        raise WebConfigError(f"{key!r} is not a keyword in the DICOM dictionary; nothing was sent")
    return f"{t:08X}"


def _vr(tag):
    from pydicom.datadict import dictionary_VR

    try:
        return dictionary_VR(int(tag, 16))
    except KeyError:
        return "UN"


def _json_value_strings(el):
    """String forms of a DICOM JSON element's values (PS3.18 F.2). Sequences
    and bulk data give no strings."""
    vals = el.get("Value")
    if not isinstance(vals, list):
        return []
    outv = []
    for v in vals:
        if isinstance(v, str):
            outv.append(v)
        elif isinstance(v, bool):
            continue
        elif isinstance(v, (int, float)):
            outv.append(json.dumps(v))
        elif isinstance(v, dict) and "Alphabetic" in v:
            outv.append(str(v["Alphabetic"]))
    return outv


def check_dicom_json_object(o):
    """'' when o looks like a DICOM JSON object (PS3.18 F.2), else why not."""
    if not isinstance(o, dict):
        return f"an item is a JSON {type(o).__name__}, not an object"
    for k, v in o.items():
        if len(k) != 8 or any(c not in "0123456789ABCDEF" for c in k):
            return f"key {k[:20]!r} is not an 8-hex-digit tag"
        if not isinstance(v, dict) or not isinstance(v.get("vr"), str) or len(v["vr"]) != 2:
            return f"attribute {k} has no two-letter vr"
    return ""


def _load_json(data, limit):
    if len(data) > limit:
        raise LimitError(f"DICOM JSON document larger than the limit ({limit} bytes)")
    return json.loads(data.decode("utf-8"))


def web_doc(web, extra):
    doc = {"exchanges": web.xs.doc()}
    doc.update(extra)
    return doc


def _config_failure(e, extra):
    out(dict(extra, exchanges=[], config_error=str(e)))


# ---- qido

def _qido_path(level, study, series):
    if level == "studies":
        return "/studies"
    if level == "series":
        return f"/studies/{study}/series" if study else "/series"
    if study and series:
        return f"/studies/{study}/series/{series}/instances"
    return f"/studies/{study}/instances" if study else "/instances"


def _exact(value, vr, fuzzy):
    """Single-value matching without wildcards (DVT-SRS-116)."""
    if value == "" or any(c in value for c in "*?\\"):
        return False
    if vr == "UI" and "," in value:
        return False  # UID list matching
    if vr in ("DA", "TM", "DT") and "-" in value:
        return False  # range matching
    if vr == "PN" and fuzzy:
        return False
    return True


def cmd_qido(args):
    import urllib.parse

    base = {"keywords": {}, "query": [], "pages": [], "page_limit_reached": False}
    try:
        web = Web(args)
        query = []
        for q in args.query or []:
            if "=" not in q:
                raise WebConfigError(f"bad query {q!r}")
            k, v = q.split("=", 1)
            tag = _keyword_tag(k)
            vr = _vr(tag)
            query.append({"key": k, "tag": tag, "vr": vr, "value": v, "exact": _exact(v, vr, args.fuzzymatching)})
        keywords = {}
        for k in (args.keyword or []):
            keywords[k] = _keyword_tag(k)
        for k in (args.includefield or []):
            if k != "all":
                keywords.setdefault(k, _keyword_tag(k))
    except WebConfigError as e:
        _config_failure(e, base)
        return
    base["keywords"], base["query"] = keywords, query
    want = set(UNIQUE_KEY.values()) | {q["tag"] for q in query} | set(keywords.values())
    path = web.path + _qido_path(args.level, args.study, args.series)
    # from_store: one search per expected UID on the level's unique key, so
    # a large archive's default page size cannot hide an object.
    searches = list(args.uid_filter) if args.uid_filter else [None]
    pages = []
    for uid in searches:
        params = [(q["key"], q["value"]) for q in query]
        if uid is not None:
            params.append((UNIQUE_KEY[args.level], uid))
        for k in args.includefield or []:
            params.append(("includefield", k))
        if args.fuzzymatching:
            params.append(("fuzzymatching", "true"))
        offset = args.offset if args.limit else None
        if args.limit and offset is None:
            offset = 0
        while True:
            p = list(params)
            if args.limit:
                p += [("limit", str(args.limit)), ("offset", str(offset))]
            target = path + ("?" + urllib.parse.urlencode(p, quote_via=urllib.parse.quote) if p else "")
            page = {"search": uid or "", "offset": offset, "status": 0, "content_type": "", "json": "none",
                    "detail": "", "objects": []}
            pages.append(page)
            got = web.request("GET", target, DICOM_JSON)
            if got is None:
                last = web.xs.items[-1]
                page["exchange"] = last["seq"]
                page["status"] = last.get("http", {}).get("status", 0)
                break
            status, ctype, data, x = got
            page.update(exchange=x["seq"], status=status, content_type=ctype)
            if status == 204 or (status == 200 and not data):
                page["json"] = "empty"
            elif data:
                try:
                    doc = _load_json(data, args.max_json_bytes)
                except LimitError as e:
                    web.fail(x, "limit", str(e))
                    break
                except (ValueError, UnicodeDecodeError) as e:
                    page["json"], page["detail"] = "invalid", f"not JSON: {e.__class__.__name__}"
                    doc = None
                if doc is not None:
                    if not isinstance(doc, list):
                        page["json"], page["detail"] = "not_array", f"a JSON {type(doc).__name__}, not an array"
                    else:
                        bad = next((w for w in (check_dicom_json_object(o) for o in doc) if w), "")
                        if bad:
                            page["json"], page["detail"] = "not_dicom_json", bad
                        else:
                            page["json"] = "array"
                            for o in doc:
                                page["objects"].append({
                                    "present": sorted(o.keys()),
                                    "values": {t: _json_value_strings(o[t]) for t in sorted(want) if t in o}})
            n = len(page["objects"])
            if not args.limit or status != 200 or page["json"] != "array" or n != args.limit:
                break
            if len([pg for pg in pages if pg["search"] == (uid or "")]) >= args.max_pages:
                base["page_limit_reached"] = True
                break
            offset += args.limit
    base["pages"] = pages
    out(web_doc(web, base))


# ---- wado

def _canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"))


def _file_attrs(path, tags):
    """sop uid and canonical DICOM JSON values of the named tags in a file."""
    ds, err = _read(path)
    if ds is None:
        return {"file": path, "error": err}
    attrs = {}
    for t in tags:
        tag = int(t, 16)
        if tag not in ds:
            attrs[t] = "(absent)"
            continue
        j = ds[tag].to_json_dict(None, 0)
        attrs[t] = _canonical(j["Value"]) if "Value" in j else "(empty)"
    return {"file": path, "sop_instance_uid": str(ds.get("SOPInstanceUID", "")), "attrs": attrs}


def _dicom_part(data, path):
    """Facts of one received part; the bytes are written to path unchanged."""
    import io

    import pydicom

    try:
        ds = pydicom.dcmread(io.BytesIO(data), stop_before_pixels=True)
        ts = str(ds.file_meta.TransferSyntaxUID)
    except Exception as e:
        return {"error": f"not a DICOM Part 10 object: {e.__class__.__name__}"}
    with open(path, "wb") as fh:
        fh.write(data)
    return {"transfer_syntax": ts, "sop_instance_uid": str(ds.get("SOPInstanceUID", "")),
            "sop_class_uid": str(ds.get("SOPClassUID", "")), "study_instance_uid": str(ds.get("StudyInstanceUID", "")),
            "series_instance_uid": str(ds.get("SeriesInstanceUID", "")), "file": path}


def cmd_wado(args):
    base = {"parts": [], "metadata": [], "originals": [], "keywords": {}}
    try:
        web = Web(args)
        keywords = {k: _keyword_tag(k) for k in (args.attr or [])}
    except WebConfigError as e:
        _config_failure(e, base)
        return
    base["keywords"] = keywords
    if args.metadata:
        base["originals"] = [_file_attrs(f, sorted(set(keywords.values()))) for f in args.expect_file or []]
    os.makedirs(args.out, exist_ok=True)
    for res in args.resource:
        if args.metadata:
            got = web.request("GET", web.path + res + "/metadata", DICOM_JSON, max_bytes=args.max_json_bytes)
            if got is None:
                continue
            status, ctype, data, x = got
            if status != 200:
                continue
            mt, _ = media_type(ctype)
            if mt != DICOM_JSON:
                web.fail(x, "protocol", f"metadata Content-Type is {mt or 'missing'}, not {DICOM_JSON}")
                continue
            try:
                doc = _load_json(data, args.max_json_bytes)
            except LimitError as e:
                web.fail(x, "limit", str(e))
                continue
            except (ValueError, UnicodeDecodeError) as e:
                web.fail(x, "protocol", f"metadata is not JSON: {e.__class__.__name__}")
                continue
            if not isinstance(doc, list):
                web.fail(x, "protocol", "metadata is not a JSON array")
                continue
            bad = next((w for w in (check_dicom_json_object(o) for o in doc) if w), "")
            if bad:
                web.fail(x, "protocol", f"metadata is not DICOM JSON: {bad}")
                continue
            for o in doc:
                rec = {"exchange": x["seq"]}
                for name, tag in (("study_instance_uid", TAG_STUDY), ("series_instance_uid", TAG_SERIES),
                                  ("sop_instance_uid", TAG_SOP)):
                    v = _json_value_strings(o.get(tag, {}))
                    rec[name] = v[0] if v else ""
                rec["attrs"] = {}
                for tag in sorted(set(keywords.values())):
                    if tag not in o:
                        rec["attrs"][tag] = "(absent)"
                    elif "Value" in o[tag]:
                        rec["attrs"][tag] = _canonical(o[tag]["Value"])
                    else:
                        rec["attrs"][tag] = "(empty)"
                base["metadata"].append(rec)
            continue
        accept = ACCEPT_MULTIPART
        if args.transfer_syntax:
            accept += f"; transfer-syntax={args.transfer_syntax}"
        got = web.request("GET", web.path + res, accept)
        if got is None:
            continue
        status, ctype, data, x = got
        if status != 200:
            continue
        try:
            parts = parse_multipart(ctype, data, args.max_parts, args.max_part_bytes)
        except LimitError as e:
            web.fail(x, "limit", str(e))
            continue
        except ValueError as e:
            web.fail(x, "protocol", f"multipart: {e}")
            continue
        infos = []
        for i, (h, pdata) in enumerate(parts, 1):
            pct = h.get("content-type", "")
            pmt, pparams = media_type(pct)
            rec = {"exchange": x["seq"], "index": i, "content_type": pct, "media_type": pmt,
                   "ts_param": pparams.get("transfer-syntax", ""), "size": len(pdata),
                   "sha256": hashlib.sha256(pdata).hexdigest()}
            if pmt != "application/dicom":
                rec["error"] = f"part Content-Type is {pmt or 'missing'}, not application/dicom"
            else:
                rec.update(_dicom_part(pdata, os.path.join(args.out, f"x{x['seq']:03d}-p{i:05d}.dcm")))
            base["parts"].append(rec)
            infos.append({"index": i, "content_type": pct, "transfer_syntax": rec.get("transfer_syntax", ""),
                          "sop_instance_uid": rec.get("sop_instance_uid", ""), "size": len(pdata),
                          "sha256": rec["sha256"]})
        x["http"]["parts"] = infos
    out(web_doc(web, base))


# ---- stow

def _reason(item, tag):
    v = item.get(tag, {}).get("Value") if isinstance(item.get(tag), dict) else None
    if isinstance(v, list) and v and isinstance(v[0], int) and not isinstance(v[0], bool):
        return f"0x{v[0]:04X}"
    if isinstance(v, list) and v:
        return str(v[0])
    return ""


def _first(item, tag):
    v = _json_value_strings(item.get(tag, {})) if isinstance(item.get(tag), dict) else []
    return v[0] if v else ""


def _seq_items(o, tag):
    el = o.get(tag)
    if not isinstance(el, dict):
        return []
    v = el.get("Value")
    return [i for i in v if isinstance(i, dict)] if isinstance(v, list) else []


def parse_stow_response(ctype, data, limit):
    """Facts of a STOW-RS response body (DVT-SRS-129)."""
    r = {"json": "", "detail": "", "referenced": [], "failed": [], "retrieve_url": "", "warning_reason": ""}
    mt, _ = media_type(ctype)
    if not data:
        r["json"] = "empty"
        return r
    if mt != DICOM_JSON:
        r["json"], r["detail"] = "other_type", f"Content-Type {mt or 'missing'}"
        return r
    doc = _load_json(data, limit) if len(data) <= limit else None
    if doc is None:
        raise LimitError(f"DICOM JSON document larger than the limit ({limit} bytes)")
    if not isinstance(doc, dict):
        r["json"], r["detail"] = "not_object", f"a JSON {type(doc).__name__}, not an object"
        return r
    bad = check_dicom_json_object(doc)
    if bad:
        r["json"], r["detail"] = "not_dicom_json", bad
        return r
    r["json"] = "object"
    r["retrieve_url"] = _first(doc, "00081190")
    r["warning_reason"] = _reason(doc, "00081196")
    for it in _seq_items(doc, "00081199"):
        r["referenced"].append({"sop_class_uid": _first(it, "00081150"), "sop_instance_uid": _first(it, "00081155"),
                                "retrieve_url": _first(it, "00081190"), "warning_reason": _reason(it, "00081196")})
    for it in _seq_items(doc, "00081198"):
        r["failed"].append({"sop_class_uid": _first(it, "00081150"), "sop_instance_uid": _first(it, "00081155"),
                            "failure_reason": _reason(it, "00081197")})
    return r


def cmd_stow(args):
    import uuid

    files = []
    for f in args.files:
        p = probe_one(f)
        rec = {"file": f}
        if not p.get("dicom") or not p.get("transfer_syntax_uid") or not p.get("sop_instance_uid"):
            rec["error"] = p.get("error") or "not a DICOM Part 10 file with file meta and SOP Instance UID"
        else:
            try:
                with open(f, "rb") as fh:
                    data = fh.read()
            except OSError as e:
                rec["error"] = f"cannot read: {e.__class__.__name__}"
                data = b""
            rec.update(sop_instance_uid=p["sop_instance_uid"], sop_class_uid=p["sop_class_uid"],
                       study_instance_uid=p["study_instance_uid"], series_instance_uid=p.get("series_instance_uid", ""),
                       transfer_syntax=p["transfer_syntax_uid"], size=len(data),
                       sha256=hashlib.sha256(data).hexdigest())
        files.append(rec)
    base = {"files": files, "requests": []}
    if any("error" in f for f in files):  # DVT-SRS-133: nothing is sent
        out(dict(base, exchanges=[]))
        return
    try:
        web = Web(args)
    except WebConfigError as e:
        _config_failure(e, base)
        return
    target = web.path + (f"/studies/{args.study}" if args.study else "/studies")
    for start in range(0, len(files), args.batch_size):
        batch = list(range(start, min(start + args.batch_size, len(files))))
        boundary = "libredvt-" + uuid.uuid4().hex
        body = bytearray()
        for i in batch:
            with open(files[i]["file"], "rb") as fh:
                body += b"--" + boundary.encode() + b"\r\nContent-Type: application/dicom\r\n\r\n" + fh.read() + b"\r\n"
        body += b"--" + boundary.encode() + b"--\r\n"
        ctype = f'multipart/related; type="application/dicom"; boundary={boundary}'
        req = {"files": batch}
        base["requests"].append(req)
        got = web.request("POST", target, DICOM_JSON, body=bytes(body), content_type=ctype,
                          max_bytes=args.max_json_bytes)
        if got is None:
            last = web.xs.items[-1]
            req["exchange"] = last["seq"]
            req["status"] = last.get("http", {}).get("status", 0)
            continue
        status, rctype, data, x = got
        req.update(exchange=x["seq"], status=status)
        try:
            req.update(parse_stow_response(rctype, data, args.max_json_bytes))
        except LimitError as e:
            web.fail(x, "limit", str(e))
        except (ValueError, UnicodeDecodeError) as e:
            req.update(json="invalid", detail=f"not JSON: {e.__class__.__name__}", referenced=[], failed=[],
                       retrieve_url="", warning_reason="")
    out(web_doc(web, base))


# ---------------------------------------------------------------- pq-probe (DVT-SRS-165, -166)
#
# One probe handshake with the openssl command-line tool: the only way to
# offer an exact list of key-exchange groups and see which one the target
# chose (Python's ssl module has no API for either; Go's TLS stack is not
# used because LibreDCM uses it). The worker only runs the tool and returns
# what it printed; Go parses the output with exact formats and decides
# (architecture §8.2, §8.3).

PQ_GROUPS_RE = re.compile(r"^[A-Za-z0-9*:/-]{1,512}$")
PQ_CIPHERS_RE = re.compile(r"^TLS_[A-Z0-9_]{1,60}(?::TLS_[A-Z0-9_]{1,60}){0,7}$")
PQ_MAX_STDOUT = 256 << 10
PQ_MAX_STDERR = 16 << 10
# s_client prints session state in an "SSL-Session:" block (TLS 1.2: in
# the main output, with the master key) and after "Post-Handshake New
# Session Ticket arrived:" (TLS 1.3: tickets and resumption secrets). The
# worker keeps nothing after the ticket marker and, from a session block,
# only its "Verify return code:" line; lines naming secret fields are
# dropped wherever they appear (DVT-SRS-152).
PQ_STOP = "Post-Handshake New Session Ticket arrived:"
PQ_SECRET = ("Master-Key", "Resumption PSK", "Session-ID", "session ticket", "PSK identity", "Key-Arg")


def _pq_clean(text):
    keep, in_session = [], False
    for line in text.splitlines():
        t = line.strip()
        if t == PQ_STOP:
            break
        if t == "SSL-Session:":
            in_session = True
            continue
        if in_session:
            if t == "---":
                in_session = False
                keep.append(line)
            elif t.startswith("Verify return code:"):
                keep.append(t)
            continue
        if any(k in line for k in PQ_SECRET):
            continue
        keep.append(line)
    return "\n".join(keep) + ("\n" if keep else "")


# s_client has printed its whole handshake summary once the "---" after the
# "Verify return code:" line is there (it flushes stdout at that point).
PQ_SUMMARY_RE = re.compile(rb"^ *Verify return code: [0-9]+ [^\n]*\n(?:[^\n]*\n){0,3}?---\n", re.M)
PQ_CERT_ASKED_RE = re.compile(rb"^Requested Signature Algorithms: ", re.M)
PQ_TLS13_RE = re.compile(rb"^Protocol: TLSv1\.3$", re.M)
PQ_TICKET_RE = re.compile(rb"^" + PQ_STOP.encode() + rb"$", re.M)


def _pq_run(argv, timeout, client_auth_wait, doc):
    """Runs s_client with its stdin held open and nothing written to it, so
    it sends nothing after the handshake. In TLS 1.3 the client finishes
    before the target has checked the client certificate, so a rejection
    arrives afterwards (DVT-SRS-171, issue #104). When the target asked for a
    client certificate, the connection therefore stays open until the
    target ends it, sends a session ticket (which a server that asked for a
    certificate sends only after the client's flight, RFC 8446 4.6.1) or
    client_auth_wait seconds have passed. Otherwise it is closed at once.
    s_client does not flush a small ticket until it exits, so such a ticket is
    seen only after the full wait; the answer is the same, only slower.
    Returns (stdout, stderr), each at most one byte over its limit."""
    import subprocess
    import threading

    p = subprocess.Popen(argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                         env={"PATH": "/usr/bin:/bin"})
    bufs = {"out": bytearray(), "err": bytearray()}
    changed = threading.Condition()
    open_streams = [2]

    def drain(name, stream, limit):
        while True:
            b = stream.read1(65536)
            with changed:
                if not b:
                    open_streams[0] -= 1
                    changed.notify()
                    return
                bufs[name] += b[:max(0, limit + 1 - len(bufs[name]))]
                changed.notify()

    threads = [threading.Thread(target=drain, args=a, daemon=True)
               for a in (("out", p.stdout, PQ_MAX_STDOUT), ("err", p.stderr, PQ_MAX_STDERR))]
    for t in threads:
        t.start()

    def wait(cond, seconds):
        """True when cond() holds or both output streams have ended."""
        with changed:
            return changed.wait_for(lambda: open_streams[0] == 0 or cond(), seconds)

    try:
        if not wait(lambda: PQ_SUMMARY_RE.search(bufs["out"]), timeout):
            doc["timed_out"] = True
            return bytes(bufs["out"]), bytes(bufs["err"])
        if PQ_CERT_ASKED_RE.search(bufs["out"]) and PQ_TLS13_RE.search(bufs["out"]):
            t0 = time.monotonic()
            wait(lambda: PQ_TICKET_RE.search(bufs["out"]), client_auth_wait)
            doc["waited_ms"] = int((time.monotonic() - t0) * 1000)
        with changed:
            doc["ended_by"] = "target" if open_streams[0] == 0 else "probe"
        p.stdin.close()  # end of input: s_client sends close_notify and exits
        try:
            doc["exit"] = p.wait(timeout)
        except subprocess.TimeoutExpired:
            doc["timed_out"] = True
    finally:
        if p.poll() is None:
            p.kill()
            p.wait()
        for t in threads:
            t.join(5)
    doc["ticket"] = bool(PQ_TICKET_RE.search(bufs["out"]))
    return bytes(bufs["out"]), bytes(bufs["err"])


def cmd_pq_probe(args):
    """Facts for one probe handshake: the argument vector, exit status and
    both output streams of openssl s_client, and what ended the connection.
    Nothing is written to its stdin, so nothing is sent after the handshake:
    no DICOM PDU, no HTTP request, no token (DVT-SRS-165)."""

    doc = {"offer": args.offer, "groups": args.groups, "ciphersuites": args.ciphersuites or "",
           "tls_max": args.tls_max or "", "endpoint": f"{args.host}:{args.port}",
           "started": _rfc3339(_now()), "duration_ms": 0, "exit": None, "timed_out": False,
           "stdout": "", "stderr": "", "truncated": False, "client_cert_sent": bool(args.client_cert),
           "ended_by": "", "waited_ms": 0, "ticket": False, "argv": []}
    if not PQ_GROUPS_RE.match(args.groups):
        doc["stderr"] = "refused before running: groups argument has characters outside [A-Za-z0-9*:/-]"
        out(doc)
        return
    if args.ciphersuites and not PQ_CIPHERS_RE.match(args.ciphersuites):
        doc["stderr"] = "refused before running: ciphersuites argument is not a list of TLS 1.3 suite names"
        out(doc)
        return
    name = args.server_name or args.host
    try:
        is_ip = bool(ipaddress.ip_address(name))
    except ValueError:
        is_ip = False
    argv = [OPENSSL_BIN, "s_client", "-connect", f"{args.host}:{args.port}",
            "-nocommands", "-no_ticket", "-showcerts", "-verify_return_error",
            # the tls12 offer is fixed (TLS 1.2 only) whatever the target's
            # minimum, like every probe offer (DVT-SRS-165, -189)
            "-min_protocol", "TLSv1.3" if args.tls_min == "1.3" and not args.tls_max else "TLSv1.2",
            "-groups", args.groups]
    if args.ciphersuites:
        # TLS 1.3 suites only; the TLS 1.2 offer is unchanged (DVT-SRS-186)
        argv += ["-ciphersuites", args.ciphersuites]
    if args.tls_max:
        # the tls12 offer: TLS 1.2 only (DVT-SRS-189)
        argv += ["-max_protocol", "TLSv1.2"]
    if is_ip:
        argv += ["-verify_ip", name, "-noservername"]
    else:
        argv += ["-servername", name, "-verify_hostname", name]
    if args.ca_file:
        argv += ["-CAfile", args.ca_file]
    else:
        argv += ["-CApath", "/etc/ssl/certs"]
    if args.client_cert:
        argv += ["-cert", args.client_cert, "-key", args.client_key]
    doc["argv"] = argv[1:]
    t0 = time.monotonic()
    try:
        so, se = _pq_run(argv, args.timeout, args.client_auth_wait, doc)
    except OSError as e:
        so, se = b"", ("could not run openssl: " + type(e).__name__).encode()
    doc["duration_ms"] = int((time.monotonic() - t0) * 1000)
    if len(so) > PQ_MAX_STDOUT or len(se) > PQ_MAX_STDERR:
        doc["truncated"] = True
    doc["stdout"] = _pq_clean(so[:PQ_MAX_STDOUT].decode("utf-8", "replace"))
    doc["stderr"] = _pq_clean(se[:PQ_MAX_STDERR].decode("utf-8", "replace"))
    out(doc)


# ---- revocation-probe and fetch (DVT-SRS-180, -181, -182)

REV_MSG_RE = re.compile(r"^<<< (TLS 1\.[23]), Handshake \[length ([0-9a-f]{4,6})\], (Certificate|CertificateStatus)$")
REV_HEX_RE = re.compile(r"^    ([0-9a-f]{2}(?: [0-9a-f]{2})*)$")
REV_MAX_MSG = 256 << 10


def _rev_messages(text):
    """The server's Certificate and CertificateStatus handshake messages as
    openssl s_client -msg prints them (direction <<<), as hex, plus the lines
    Go needs. Nothing else of the output leaves the worker: it holds the
    session block and, in TLS 1.2, the master key."""
    doc = {"messages": [], "verify": "", "protocol": "", "ocsp_line": ""}
    lines = text.splitlines()
    i = 0
    while i < len(lines):
        line = lines[i]
        if line.startswith(PQ_STOP):
            break
        m = REV_MSG_RE.match(line)
        if m:
            hexes = []
            i += 1
            while i < len(lines) and REV_HEX_RE.match(lines[i]):
                hexes.append(REV_HEX_RE.match(lines[i]).group(1).replace(" ", ""))
                i += 1
            if len(doc["messages"]) < 4:
                doc["messages"].append({"version": m.group(1), "type": m.group(3), "length": m.group(2),
                                        "hex": "".join(hexes)[:2 * REV_MAX_MSG]})
            continue
        if line.startswith("Verify return code: ") or line.startswith("    Verify return code: "):
            doc["verify"] = doc["verify"] or line.strip()[len("Verify return code: "):]
        elif line.startswith("Protocol: ") or line.startswith("    Protocol  : "):
            doc["protocol"] = doc["protocol"] or line.split(":", 1)[1].strip()
        elif line.startswith("OCSP response: "):
            doc["ocsp_line"] = line[len("OCSP response: "):].strip() or "present"
        i += 1
    return doc


def cmd_revocation_probe(args):
    """One handshake with the default offer that asks for a stapled OCSP
    response (-status) and prints the handshake messages (-msg). stdin is
    empty and -no-interactive is set: nothing is sent after the handshake
    (decision 35). The worker returns facts only; Go decides."""
    import subprocess

    doc = {"endpoint": f"{args.host}:{args.port}", "started": _rfc3339(_now()), "duration_ms": 0,
           "exit": None, "timed_out": False, "truncated": False, "client_cert_sent": bool(args.client_cert),
           "argv": [], "stderr": ""}
    name = args.server_name or args.host
    try:
        is_ip = bool(ipaddress.ip_address(name))
    except ValueError:
        is_ip = False
    # -no_rx_cert_comp: Java 27 compresses its certificates for a client that
    # allows it (RFC 8879); -msg then shows no Certificate message.
    argv = [OPENSSL_BIN, "s_client", "-connect", f"{args.host}:{args.port}",
            "-no-interactive", "-no_ticket", "-no_rx_cert_comp", "-status", "-msg", "-verify_return_error",
            "-min_protocol", "TLSv1.3" if args.tls_min == "1.3" else "TLSv1.2"]
    if is_ip:
        argv += ["-verify_ip", name, "-noservername"]
    else:
        argv += ["-servername", name, "-verify_hostname", name]
    argv += ["-CAfile", args.ca_file] if args.ca_file else ["-CApath", "/etc/ssl/certs"]
    if args.client_cert:
        argv += ["-cert", args.client_cert, "-key", args.client_key]
    doc["argv"] = argv[1:]
    t0 = time.monotonic()
    try:
        r = subprocess.run(argv, input=b"", capture_output=True, timeout=args.timeout,
                           check=False, env={"PATH": "/usr/bin:/bin"})
        so, se, doc["exit"] = r.stdout, r.stderr, r.returncode
    except subprocess.TimeoutExpired as e:
        so, se, doc["timed_out"] = e.stdout or b"", e.stderr or b"", True
    except OSError as e:
        so, se = b"", ("could not run openssl: " + type(e).__name__).encode()
    doc["duration_ms"] = int((time.monotonic() - t0) * 1000)
    if len(so) > 4 * PQ_MAX_STDOUT:
        doc["truncated"] = True
    doc.update(_rev_messages(so[:4 * PQ_MAX_STDOUT].decode("utf-8", "replace")))
    doc["stderr"] = _pq_clean(se[:PQ_MAX_STDERR].decode("utf-8", "replace"))
    out(doc)


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise _Redirected(code, newurl)


class _Redirected(Exception):
    def __init__(self, code, url):
        super().__init__(code, url)
        self.code, self.url = code, url


def cmd_fetch(args):
    """One revocation lookup (DVT-SRS-181): an HTTP GET of a CRL or a POST of
    an OCSP request to a URL Go took from the certificate. No proxy, no
    redirect, no Authorization header, no client certificate; the body is
    read up to --max-bytes. Facts only; Go decides."""
    import base64

    doc = {"url": args.url, "method": args.method, "status": 0, "content_type": "", "size": 0,
           "body_b64": "", "truncated": False, "error": "", "redirect": ""}
    if not (args.url.startswith("http://") or args.url.startswith("https://")):
        doc["error"] = "refused: only http and https URLs are fetched"
        out(doc)
        return
    data = bytes.fromhex(args.body_hex) if args.body_hex else None
    req = urllib.request.Request(args.url, data=data, method=args.method)
    if args.content_type:
        req.add_header("Content-Type", args.content_type)
    req.add_header("Accept", args.accept)
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), _NoRedirect(),
                                         urllib.request.HTTPSHandler(context=ssl.create_default_context()))
    try:
        with opener.open(req, timeout=args.timeout) as r:
            body = r.read(args.max_bytes + 1)
            doc["status"], doc["content_type"] = r.status, r.headers.get("Content-Type", "")
    except _Redirected as e:
        doc["status"], doc["redirect"] = e.code, e.url
        doc["error"] = f"redirect to {e.url} not followed"
        out(doc)
        return
    except urllib.error.HTTPError as e:
        doc["status"], doc["error"] = e.code, f"HTTP {e.code}"
        out(doc)
        return
    except Exception as e:
        doc["error"] = classify_error(e)[2] if isinstance(e, OSError) else f"{type(e).__name__}: {e}"
        out(doc)
        return
    if len(body) > args.max_bytes:
        doc["truncated"], doc["size"] = True, len(body)
        doc["error"] = f"response larger than {args.max_bytes} bytes"
        out(doc)
        return
    doc["size"], doc["body_b64"] = len(body), base64.b64encode(body).decode()
    out(doc)


# ---- tls-probe over HTTP (DVT-SRS-105, -106)

def _probe_http(sock, args, xs, web_host, target):
    """Send one bare GET (no Authorization) and see whether an HTTP response
    comes back."""
    x = xs.start("http", "GET")
    x["endpoint"] = args.base_url.rstrip("/") + "/studies?limit=1"
    x["http"] = {"method": "GET", "url": x["endpoint"], "status": 0}
    sock.settimeout(args.timeout)
    try:
        sock.sendall(f"GET {target} HTTP/1.1\r\nHost: {web_host}\r\nAccept: {DICOM_JSON}\r\n"
                     f"Connection: close\r\n\r\n".encode("latin-1"))
        buf = b""
        while b"\r\n" not in buf and len(buf) < 65536:
            chunk = sock.recv(4096)
            if not chunk:
                break
            buf += chunk
    except Exception as e:
        obs, kind, msg = classify_error(e)
        if obs in ("handshake_alert", "connection_closed", "connection_reset"):
            xs.done(x, "refused")
            return obs, msg
        xs.done(x, "error", kind, msg)
        return obs, msg
    if not buf:
        xs.done(x, "refused")
        return "connection_closed", "the target closed the connection without answering"
    line = buf.split(b"\r\n", 1)[0]
    parts = line.split(b" ")
    if len(parts) >= 2 and parts[0] in (b"HTTP/1.0", b"HTTP/1.1") and parts[1].isdigit():
        x["http"]["status"] = int(parts[1])
        xs.done(x)
        return "http_reply", f"the target answered with HTTP status {int(parts[1])}"
    xs.done(x, "refused")
    return "non_http_reply", f"the target sent {len(buf)} byte(s) that are not an HTTP response"


# ---------------------------------------------------------------- main

def main(argv=None):
    p = argparse.ArgumentParser(prog="libredvt_worker")
    sub = p.add_subparsers(dest="cmd", required=True)

    v = sub.add_parser("versions")
    v.add_argument("--standard-path")
    v.add_argument("--edition")

    pr = sub.add_parser("probe")
    pr.add_argument("files", nargs="+")

    i = sub.add_parser("iod")
    i.add_argument("--standard-path", required=True)
    i.add_argument("--edition", required=True)
    i.add_argument("files", nargs="+")

    def target(sp, client_cert=True, required=True):
        sp.add_argument("--host", required=required)
        sp.add_argument("--port", type=int, required=required)
        sp.add_argument("--called-aet", required=required)
        sp.add_argument("--calling-aet", required=required)
        sp.add_argument("--timeout", type=float, default=30)
        sp.add_argument("--impl-uid")
        sp.add_argument("--impl-version")
        # TLS: paths only; there is no option that weakens verification (DVT-SRS-103).
        sp.add_argument("--tls", action="store_true")
        sp.add_argument("--tls-min", choices=sorted(TLS_MIN), default="1.2")
        sp.add_argument("--ca-file")
        sp.add_argument("--server-name")
        sp.add_argument("--legacy-ciphers", action="store_true")  # per target (DVT-SRS-175)
        if client_cert:
            sp.add_argument("--client-cert")
            sp.add_argument("--client-key")

    for name in ("echo", "reject"):
        target(sub.add_parser(name))
    s = sub.add_parser("store")
    target(s)
    s.add_argument("files", nargs="+")
    f = sub.add_parser("find")
    target(f)
    f.add_argument("--study", action="append", required=True)
    w = sub.add_parser("mwl")
    target(w)
    w.add_argument("--station-aet", default="")
    w.add_argument("--start-date", default="")
    w.add_argument("--start-time", default="")
    w.add_argument("--modality", default="")
    w.add_argument("--patient-id", default="")
    w.add_argument("--patient-name", default="")
    w.add_argument("--performing-physician", default="")
    w.add_argument("--max-items", type=int, default=100)
    w.add_argument("--mask-values", action="store_true")  # production targets (DVT-SRS-192)
    w.add_argument("--expect", action="append")  # accession_number=V or sps_id=V
    w.add_argument("--profile", choices=["", "ihe-rad-5"], default="")
    w.add_argument("--orders", action="store_true")  # a later mpps step uses an item (lab targets)
    target(sub.add_parser("mpps"))
    m = sub.add_parser("move")
    target(m)
    m.add_argument("--dest-aet", required=True)
    m.add_argument("--scp-port", type=int, required=True)
    m.add_argument("--out", required=True)
    m.add_argument("--study", action="append", required=True)
    m.add_argument("--scp-tls-cert")
    m.add_argument("--scp-tls-key")
    m.add_argument("--scp-client-cert", choices=["required", "optional"], default="required")
    c = sub.add_parser("compare")
    c.add_argument("--sent", nargs="+", required=True)
    c.add_argument("--received", required=True)
    a = sub.add_parser("associate")
    target(a)
    a.add_argument("--context", action="append", required=True)
    a.add_argument("--async-ops")
    tp = sub.add_parser("tls-probe")
    target(tp, client_cert=False, required=False)
    tp.add_argument("--base-url")  # DICOMweb target: probe with one bare HTTP request
    tp.add_argument("--mode", choices=["plaintext", "tls_version", "no_client_cert"], required=True)
    tp.add_argument("--tls-version", choices=sorted(OLD_TLS))
    pq = sub.add_parser("pq-probe")
    pq.add_argument("--host", required=True)
    pq.add_argument("--port", type=int, required=True)
    pq.add_argument("--timeout", type=float, default=30)
    pq.add_argument("--offer", choices=["default", "classical", "pq", "cnsa", "tls12", "classical-keys", "classical-keys-2", "classical-keys-3", "classical-keys-4"], required=True)
    pq.add_argument("--groups", required=True)
    pq.add_argument("--client-auth-wait", type=float, required=True)
    pq.add_argument("--ciphersuites")
    pq.add_argument("--tls-max", choices=["1.2"])
    pq.add_argument("--tls-min", choices=sorted(TLS_MIN), default="1.2")
    pq.add_argument("--ca-file")
    pq.add_argument("--server-name")
    pq.add_argument("--client-cert")
    pq.add_argument("--client-key")
    rp = sub.add_parser("revocation-probe")
    rp.add_argument("--host", required=True)
    rp.add_argument("--port", type=int, required=True)
    rp.add_argument("--timeout", type=float, default=30)
    rp.add_argument("--tls-min", choices=sorted(TLS_MIN), default="1.2")
    rp.add_argument("--ca-file")
    rp.add_argument("--server-name")
    rp.add_argument("--client-cert")
    rp.add_argument("--client-key")
    fe = sub.add_parser("fetch")
    fe.add_argument("--url", required=True)
    fe.add_argument("--method", choices=["GET", "POST"], required=True)
    fe.add_argument("--body-hex")
    fe.add_argument("--content-type")
    fe.add_argument("--accept", required=True)
    fe.add_argument("--max-bytes", type=int, required=True)
    fe.add_argument("--timeout", type=float, default=30)

    def web(sp):
        # A DICOMweb target: base URL, TLS by its scheme, a token by file path
        # only (DVT-SRS-153), and the plan's limits (DVT-SRS-154).
        sp.add_argument("--base-url", required=True)
        sp.add_argument("--timeout", type=float, default=30)
        sp.add_argument("--token-file")
        sp.add_argument("--tls-min", choices=sorted(TLS_MIN), default="1.2")
        sp.add_argument("--ca-file")
        sp.add_argument("--server-name")
        sp.add_argument("--legacy-ciphers", action="store_true")  # per target (DVT-SRS-175)
        sp.add_argument("--client-cert")
        sp.add_argument("--client-key")
        for name, default in (("max-response-bytes", 512 << 20), ("max-parts", 1000), ("max-part-bytes", 256 << 20),
                              ("max-json-bytes", 32 << 20), ("max-pages", 100), ("max-excerpt", 64 << 10)):
            sp.add_argument("--" + name, type=int, default=default)

    q = sub.add_parser("qido")
    web(q)
    q.add_argument("--level", choices=sorted(UNIQUE_KEY), required=True)
    q.add_argument("--study")
    q.add_argument("--series")
    q.add_argument("--query", action="append")
    q.add_argument("--includefield", action="append")
    q.add_argument("--fuzzymatching", action="store_true")
    q.add_argument("--limit", type=int)
    q.add_argument("--offset", type=int)
    q.add_argument("--keyword", action="append")
    q.add_argument("--uid-filter", action="append")
    w = sub.add_parser("wado")
    web(w)
    w.add_argument("--resource", action="append", required=True)
    w.add_argument("--transfer-syntax")
    w.add_argument("--out", required=True)
    w.add_argument("--metadata", action="store_true")
    w.add_argument("--attr", action="append")
    w.add_argument("--expect-file", action="append")
    st = sub.add_parser("stow")
    web(st)
    st.add_argument("--study")
    st.add_argument("--batch-size", type=int, default=10)
    st.add_argument("files", nargs="+")

    args = p.parse_args(argv)
    if args.cmd == "tls-probe":
        if (args.mode == "tls_version") != (args.tls_version is not None):
            p.error("--tls-version is required with --mode tls_version and not allowed otherwise")
        if not args.base_url and not (args.host and args.port and args.called_aet and args.calling_aet):
            p.error("tls-probe needs --base-url or --host, --port, --called-aet and --calling-aet")
    if args.cmd == "pq-probe" and bool(args.client_cert) != bool(args.client_key):
        p.error("--client-cert and --client-key go together")
    if args.cmd == "qido" and args.limit is not None and not 1 <= args.limit <= 1000:
        p.error("--limit must be 1-1000")
    if args.cmd == "mwl":
        if not 1 <= args.max_items <= 1000:
            p.error("--max-items must be 1-1000")
        if args.start_time and not args.start_date:
            p.error("--start-time needs --start-date")
        if not all(re.match("(accession_number|sps_id)=.", e) for e in args.expect or []):
            p.error("--expect must be accession_number=VALUE or sps_id=VALUE")
    if args.cmd == "stow" and not 1 <= args.batch_size <= 100:
        p.error("--batch-size must be 1-100")
    {"versions": cmd_versions, "probe": cmd_probe, "iod": cmd_iod, "echo": cmd_echo,
     "reject": cmd_reject, "store": cmd_store, "find": cmd_find, "mwl": cmd_mwl, "mpps": cmd_mpps, "move": cmd_move,
     "compare": cmd_compare, "associate": cmd_associate, "tls-probe": cmd_tls_probe,
     "pq-probe": cmd_pq_probe,
     "revocation-probe": cmd_revocation_probe,
     "fetch": cmd_fetch,
     "qido": cmd_qido, "wado": cmd_wado, "stow": cmd_stow}[args.cmd](args)


if __name__ == "__main__":
    main()
