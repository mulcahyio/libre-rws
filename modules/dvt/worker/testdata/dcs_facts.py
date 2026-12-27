# SPDX-License-Identifier: Apache-2.0
"""What the worker really sends and accepts, as JSON, for the check of the
DICOM Conformance Statement (DVT-SRS-159).

    python3 dcs_facts.py WORKER_DIR FILE...

Every worker command runs through its own main(). Only the last step is
replaced: instead of opening a connection, the association request is
recorded and the command stops. Nothing goes over the network.
"""
import contextlib
import inspect
import io
import json
import socket
import sys
import tempfile

sys.dont_write_bytecode = True
sys.path.insert(0, sys.argv[1])
import libredvt_worker as w  # noqa: E402
import pynetdicom  # noqa: E402
from pydicom.datadict import dictionary_description  # noqa: E402
from pydicom.uid import UID  # noqa: E402

FILES = sys.argv[2:]
STUDY = "1.3.6.1.4.1.67686.9.3.159.1"
real_associate = pynetdicom.AE.associate


class Recorded(BaseException):
    """Ends a command after its request was recorded; no worker code catches it."""


seen = {}


def contexts(cxs):
    return [{"abstract": str(c.abstract_syntax), "syntaxes": [str(t) for t in c.transfer_syntax]} for c in cxs]


def associate(self, *args, **kwargs):
    call = inspect.signature(real_associate).bind(self, *args, **kwargs)
    call.apply_defaults()
    a = call.arguments
    seen["request"] = {"contexts": contexts(a["contexts"] or self.requested_contexts), "max_pdu": a["max_pdu"],
                       "timeouts": [self.acse_timeout, self.dimse_timeout, self.network_timeout, self.connection_timeout],
                       "negotiation_items": len(a["ext_neg"] or [])}
    raise Recorded


def start_server(self, address, **kwargs):
    seen["acceptor"] = {"contexts": contexts(self.supported_contexts), "max_pdu": self.maximum_pdu_size,
                        "max_associations": self.maximum_associations, "called_checked": self.require_called_aet,
                        "calling_accepted": list(self.require_calling_aet)}

    class Server:
        def shutdown(self):
            pass

        server_close = shutdown

    return Server()


def build_rq(called, calling, cxs, impl_uid, impl_version, async_ops=None):
    seen["request"] = {"contexts": [{"abstract": a, "syntaxes": t} for a, t, _ in cxs], "max_pdu": w.PROPOSED_MAX_PDU,
                       "timeouts": [], "negotiation_items": 0 if async_ops is None else 1}
    raise Recorded


def run(cmd, *args, stdin=""):
    """The request `cmd` makes. A command that makes none is an error."""
    seen.pop("request", None)
    old = sys.stdin
    sys.stdin = io.StringIO(stdin)
    try:
        with contextlib.redirect_stdout(io.StringIO()):
            w.main([cmd, "--host", "127.0.0.1", "--port", "1", "--called-aet", "PEER", "--calling-aet", "LIBREDVT",
                    "--timeout", "7", *args])
    except Recorded:
        return seen["request"]
    finally:
        sys.stdin = old
    raise SystemExit(f"{cmd}: no association request was recorded")


def attributes(ds):
    """[{name, empty, nested}]; nested is left out for coded entries and
    references, whose items have a fixed form."""
    fixed = {"CodeValue", "LongCodeValue", "URNCodeValue", "CodingSchemeDesignator", "CodingSchemeVersion", "CodeMeaning",
             "ReferencedSOPClassUID", "ReferencedSOPInstanceUID"}
    out = []
    for e in ds:
        a = {"name": dictionary_description(e.tag), "tag": f"({e.tag.group:04X},{e.tag.element:04X})",
             "empty": e.is_empty, "nested": [], "fixed": [], "value": "" if e.VR == "SQ" else str(e.value or "")}
        if e.VR == "SQ" and e.value:
            inner = attributes(e.value[0])
            coded = all(x.keyword in fixed for x in e.value[0])
            a["fixed" if coded else "nested"] = [x["name"] for x in inner] if coded else inner
        out.append(a)
    return out


pynetdicom.AE.associate = associate
pynetdicom.AE.start_server = start_server
w.build_rq = build_rq
w._connect = lambda args, xs, protocol="dimse": (socket.socket(), None)
socket.create_connection = lambda *a, **k: socket.socket()

code = [{"kind": "CodeValue", "value": "C1", "scheme": "99TEST", "version": "1", "meaning": "Test"}]
ref = [{"class": "1.2.840.10008.3.1.2.3.1", "instance": STUDY}]
order = {"study_instance_uid": STUDY, "referenced_study": ref, "accession_number": "TEST-1", "requested_procedure_id": "R",
         "requested_procedure_description": "R", "sps_id": "S", "sps_description": "S", "protocol_codes": code,
         "patient_name": "LIBREDVT^TEST", "patient_id": "TEST-1", "patient_birth_date": "19000101", "patient_sex": "O",
         "referenced_patient": ref, "requested_procedure_codes": code, "modality": "OT", "study_id": "TEST-1"}
req = {"uid": STUDY + ".1", "wrong_uid": STUDY + ".2", "phase": "", "final": "COMPLETED", "refusals": True, "cleanup": [],
       "files": [], "series_uid": STUDY + ".3", "order": order, "pps_id": "P", "station_aet": "LIBREDVT", "date": "20260101",
       "time": "120000"}
series = [{"uid": STUDY + ".3", "images": ref, "others": ref}]
KEYS = {"station_aet": "ScheduledStationAETitle", "start_date": "ScheduledProcedureStepStartDate",
        "start_time": "ScheduledProcedureStepStartTime", "modality": "Modality", "patient_id": "PatientID",
        "patient_name": "PatientName", "performing_physician": "ScheduledPerformingPhysicianName"}


def matching_keys():
    """Plan field -> the attribute whose value the worker's option sets."""
    out = {}
    real, real_run = w._mwl_query, w._mwl_run
    for field in KEYS:
        value = {"start_date": "20260101", "start_time": "1200-1300"}.get(field, "VALUE")
        extra = ["--start-date", "20260102"] if field == "start_time" else []

        def query(keys, profile=""):
            raise KeyError(json.dumps(keys))

        w._mwl_query = query

        def mwl_run(args, xs, doc):
            try:
                real_run(args, xs, doc)
            except KeyError as e:
                keys = json.loads(e.args[0])
                ds = real(keys)
                hits = [a for a in attributes(ds) if a["value"] == value]
                hits += [a for s in attributes(ds) for a in s["nested"] if a["value"] == value]
                assert len(hits) == 1, (field, hits)
                out[field] = {"name": hits[0]["name"], "tag": hits[0]["tag"]}
                raise Recorded from None

        w._mwl_run = mwl_run
        with contextlib.suppress(Recorded), contextlib.redirect_stdout(io.StringIO()):
            w.main(["mwl", "--host", "h", "--port", "1", "--called-aet", "PEER", "--calling-aet", "LIBREDVT",
                    f"--{field.replace('_', '-')}={value}", *extra])
        assert field in out, f"mwl: option for {field} sets no matching key"
    w._mwl_query, w._mwl_run = real, real_run
    return out


facts = {"requests": {
    "echo": run("echo"), "reject": run("reject"), "find": run("find", "--study", STUDY),
    "mwl": run("mwl", "--station-aet", "X"), "mpps": run("mpps", stdin=json.dumps(req)),
    "store": run("store", *FILES), "tls_reject": run("tls-probe", "--mode", "plaintext"),
}}
with tempfile.TemporaryDirectory() as d:
    facts["requests"]["move"] = run("move", "--dest-aet", "LIBREDVT", "--scp-port", "1", "--out", d, "--study", STUDY)
facts["acceptor"] = seen["acceptor"]
facts["application_context"] = w.APP_CONTEXT
facts["files"] = sorted({(p["sop_class_uid"], p["transfer_syntax_uid"]) for p in map(w.probe_one, FILES)})
facts["matching_keys"] = matching_keys()
facts["worklist"] = attributes(w._mwl_query({}))
facts["worklist_rad5"] = attributes(w._mwl_query({}, "ihe-rad-5"))
facts["mpps_create"] = attributes(w.mpps_create(req))
facts["mpps_create_no_codes"] = attributes(w.mpps_create({**req, "order": {**order, "requested_procedure_codes": []}}))
facts["mpps_final"] = attributes(w.mpps_final(req, "COMPLETED", series))
uids = {c["abstract"] for c in facts["acceptor"]["contexts"]} | {t for c in facts["acceptor"]["contexts"] for t in c["syntaxes"]}
for r in facts["requests"].values():
    uids |= {u for c in r["contexts"] for u in (c["abstract"], *c["syntaxes"])}
facts["names"] = {u: UID(u).name for u in sorted(uids)}
json.dump(facts, sys.stdout)
