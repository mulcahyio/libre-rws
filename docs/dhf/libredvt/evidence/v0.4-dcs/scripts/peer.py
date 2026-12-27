# SPDX-License-Identifier: Apache-2.0
"""Recording peer for the LibreDVT DICOM Conformance Statement.

LibreDVT -> recorder (port 11200, own PDU parser, no DICOM library)
         -> test SCP (port 11201, pynetdicom)
The recorder prints every A-ASSOCIATE-RQ/AC, DIMSE command and other PDU that
passes. During a C-MOVE the test SCP also probes LibreDVT's Storage SCP, again
through a recorder. A small HTTP server (port 11202) prints request headers.
TEST data only.
"""
import http.server, socket, struct, sys, threading
from pydicom.dataset import Dataset
from pydicom.sequence import Sequence
from pydicom.uid import CTImageStorage, generate_uid
from pynetdicom import AE, ALL_TRANSFER_SYNTAXES, AllStoragePresentationContexts, build_role, evt
from pynetdicom.presentation import build_context

LOCK = threading.Lock()


def say(*a):
    with LOCK:
        print(*a, flush=True)


def items(b):
    while len(b) >= 4:
        t, n = b[0], struct.unpack(">H", b[2:4])[0]
        yield t, b[4:4 + n]
        b = b[4 + n:]


def user(b):
    out = []
    for t, v in items(b):
        if t == 0x51: out.append("max PDU %d" % struct.unpack(">I", v)[0])
        elif t == 0x52: out.append("class UID " + v.decode())
        elif t == 0x53: out.append("async %d/%d" % struct.unpack(">HH", v))
        elif t == 0x54:
            n = struct.unpack(">H", v[:2])[0]; out.append("role %s scu=%d scp=%d" % (v[2:2 + n].decode(), v[2 + n], v[3 + n]))
        elif t == 0x55: out.append("version " + v.decode())
        else: out.append("item %02X" % t)
    return "; ".join(out)


def command(b):
    d = {}
    while len(b) >= 8:
        g, e, n = struct.unpack("<HHI", b[:8]); d[e] = b[8:8 + n]; b = b[8 + n:]
    us = lambda e: struct.unpack("<H", d[e])[0] if e in d and len(d[e]) == 2 else None
    f = us(0x100); names = {0x01: "C-STORE", 0x10: "C-GET", 0x20: "C-FIND", 0x21: "C-MOVE", 0x30: "C-ECHO", 0x120: "N-SET", 0x140: "N-CREATE", 0xFFF: "C-CANCEL"}
    s = names.get(f & 0x7FFF, hex(f)) + ("-RSP" if f & 0x8000 else "-RQ")
    if us(0x700) is not None: s += " priority=%d" % us(0x700)
    if 0x600 in d: s += " destination=" + d[0x600].decode().strip()
    if us(0x900) is not None: s += " status=%04X" % us(0x900)
    return s


def show(tag, t, body):
    if t in (1, 2):
        ctx, info = [], ""
        for it, v in items(body[68:]):
            if it == 0x20:
                sub = list(items(v[4:])); ctx.append("%d %s [%s]" % (v[0], sub[0][1].decode(), " ".join(x.decode() for _, x in sub[1:])))
            elif it == 0x21: ctx.append("%d result=%d %s" % (v[0], v[2], next(items(v[4:]), (0, b""))[1].decode()))
            elif it == 0x50: info = user(v)
        say(tag, "A-ASSOCIATE-RQ" if t == 1 else "A-ASSOCIATE-AC", "called=%s calling=%s" % (body[4:20].decode().strip(), body[20:36].decode().strip()), "|", info, "|", len(ctx), "context(s):", "; ".join(ctx[:6]) + (" ..." if len(ctx) > 6 else ""))
    elif t == 3: say(tag, "A-ASSOCIATE-RJ result=%d source=%d reason=%d" % tuple(body[1:4]))
    elif t == 4:
        while body:
            n, _, h = struct.unpack(">IBB", body[:6]); v = body[6:4 + n]; body = body[4 + n:]
            if h & 1: say(tag, command(v))
    else: say(tag, {5: "A-RELEASE-RQ", 6: "A-RELEASE-RP", 7: "A-ABORT"}.get(t, t))


def pump(a, b, tag):
    buf = b""
    try:
        while True:
            d = a.recv(65536)
            if not d: break
            buf += d
            while len(buf) >= 6 and len(buf) >= 6 + struct.unpack(">I", buf[2:6])[0]:
                n = 6 + struct.unpack(">I", buf[2:6])[0]; show(tag, buf[0], buf[6:n]); buf = buf[n:]
            b.sendall(d)
    except OSError: pass
    try: b.shutdown(socket.SHUT_WR)
    except OSError: pass


def recorder(port, to, out, back):
    s = socket.create_server(("127.0.0.1", port))
    def run():
        while True:
            c, _ = s.accept()
            try: u = socket.create_connection(("127.0.0.1", to))
            except OSError: c.close(); continue
            threading.Thread(target=pump, args=(c, u, out), daemon=True).start()
            threading.Thread(target=pump, args=(u, c, back), daemon=True).start()
    threading.Thread(target=run, daemon=True).start()


stored, mpps = {}, {}


def on_store(e):
    ds = e.dataset; ds.file_meta = e.file_meta; stored[ds.SOPInstanceUID] = ds
    return 0


def on_find(e):
    q = e.identifier
    say("  identifier:", ", ".join(x.keyword + ("" if x.VR == "SQ" else "=" + str(x.value) if x.value not in (None, "") else "") for x in q))
    if "ScheduledProcedureStepSequence" in q:
        say("  step keys:", ", ".join(x.keyword + ("=" + str(x.value) if x.VR != "SQ" and x.value not in (None, "") else "") for x in q.ScheduledProcedureStepSequence[0]))
        for x in q.ScheduledProcedureStepSequence[0]:
            if x.keyword == "Modality": x.value = "CT"
        sps = q.ScheduledProcedureStepSequence[0]
        sps.ScheduledStationAETitle = "LIBREDVT"; sps.ScheduledProcedureStepStartDate = sps.ScheduledProcedureStepStartDate[:8]
        sps.ScheduledProcedureStepStartTime = "120000"; sps.ScheduledProcedureStepDescription = "TEST"; sps.ScheduledProcedureStepID = "TEST-S1"
        q.PatientName = "TEST^PEER"; q.PatientID = "TEST-P1"; q.AccessionNumber = "TEST-A1"; q.StudyInstanceUID = generate_uid()
        q.RequestedProcedureID = "TEST-R1"; q.RequestedProcedureDescription = "TEST"
    yield 0xFF00, q


def probe(aet, calling, contexts, note, store=None, roles=()):
    ae = AE(ae_title=calling); ae.acse_timeout = 5
    say("  probe:", note)
    a = ae.associate("127.0.0.1", 11203, contexts=contexts, ae_title=aet, ext_neg=list(roles))
    if a.is_established:
        if store is not None: say("  C-STORE status", hex(a.send_c_store(store).get("Status", -1)))
        a.release()


def on_move(e):
    say("  identifier:", ", ".join(x.keyword + "=" + str(x.value) for x in e.identifier))
    dest, me = e.move_destination, "PEER"
    hit = [d for d in stored.values() if d.StudyInstanceUID == e.identifier.StudyInstanceUID]
    ct = build_context(CTImageStorage, ["1.2.840.10008.1.2.2", "1.2.840.10008.1.2.4.90", "1.2.840.10008.1.2"])
    if not on_move.done:
        on_move.done = True
        probe(dest, "OTHER", [ct], "calling AE title is not the target's")
        probe("WRONG", me, [ct], "called AE title is not LibreDVT's")
        probe(dest, me, [build_context("1.2.840.10008.1.1"), ct, build_context("1.2.840.10008.5.1.4.1.1.2", ["1.2.3.4"]), build_context("1.2.3.4.5")], "Verification, CT with three syntaxes, CT with an unknown syntax, unknown class, role selection", roles=[build_role(CTImageStorage, scp_role=True, scu_role=True)])
        AE_ALL = [build_context(c.abstract_syntax, ALL_TRANSFER_SYNTAXES[:1]) for c in AllStoragePresentationContexts]
        for i in range(0, len(AE_ALL), 120): probe(dest, me, AE_ALL[i:i + 120], "all Storage classes, part %d" % (i // 120 + 1))
    yield ("127.0.0.1", 11203, {"contexts": [build_context(d.SOPClassUID, d.file_meta.TransferSyntaxUID) for d in hit]})
    yield len(hit)
    for d in hit: yield 0xFF00, d
on_move.done = False


def tree(ds): return ", ".join(x.keyword + ("(" + "; ".join(tree(i) for i in x.value) + ")" if x.VR == "SQ" else "") for x in ds)


def on_create(e):
    ds = e.attribute_list; uid = e.request.AffectedSOPInstanceUID
    say("  N-CREATE attributes:", tree(ds))
    if uid in mpps: return 0x0111, None
    if ds.PerformedProcedureStepStatus != "IN PROGRESS": return 0x0106, None
    mpps[uid] = "IN PROGRESS"; return 0, ds


def on_set(e):
    uid = e.request.RequestedSOPInstanceUID; ds = e.modification_list
    say("  N-SET attributes:", tree(ds))
    if mpps.get(uid) != "IN PROGRESS":
        st = Dataset(); st.Status = 0x0110; st.ErrorID = 0xA710; return st, None
    mpps[uid] = ds.PerformedProcedureStepStatus; return 0, ds


class H(http.server.BaseHTTPRequestHandler):
    def go(self):
        n = int(self.headers.get("Content-Length") or 0); self.rfile.read(n)
        say("HTTP", self.command, self.path, "|", "; ".join("%s: %s" % x for x in self.headers.items() if x[0] != "Host"))
        self.send_response(204); self.end_headers()
    do_GET = do_POST = go
    def log_message(self, *a): pass


scp = AE(ae_title="PEER")
for c in AllStoragePresentationContexts: scp.add_supported_context(c.abstract_syntax, ALL_TRANSFER_SYNTAXES)
for u in ("1.2.840.10008.1.1", "1.2.840.10008.5.1.4.1.2.2.1", "1.2.840.10008.5.1.4.1.2.2.2", "1.2.840.10008.5.1.4.31", "1.2.840.10008.3.1.2.3.3"): scp.add_supported_context(u)
scp.require_called_aet = True
recorder(11200, 11201, "DVT>", "   <"); recorder(11203, 11115, "   >SCP", "SCP<DVT")
threading.Thread(target=http.server.HTTPServer(("127.0.0.1", 11202), H).serve_forever, daemon=True).start()
say("ready")
scp.start_server(("127.0.0.1", 11201), evt_handlers=[(evt.EVT_C_STORE, on_store), (evt.EVT_C_FIND, on_find), (evt.EVT_C_MOVE, on_move), (evt.EVT_N_CREATE, on_create), (evt.EVT_N_SET, on_set)])
