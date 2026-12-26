# SPDX-License-Identifier: Apache-2.0
"""Rule tests of the worker's Modality Worklist code (DVT-SRS-200..207, -192).

Standard library only: the rules work on bytes, and the message loop runs
against a scripted stand-in for the association. This does not test
pynetdicom, pydicom or a real peer; mwl_engines_test.go and the cross-check
do. Every value is synthetic.

    python3 -m unittest modules/dvt/worker/testdata/test_mwl.py
"""
import argparse
import collections
import importlib.util
import json
import os
import pathlib
import struct
import unittest

PATH = os.environ.get("MWL_WORKER") or pathlib.Path(__file__).parents[1] / "libredvt_worker.py"
_spec = importlib.util.spec_from_file_location("worker_under_test", PATH)
w = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(w)

ARC = "1.3.6.1.4.1.67686.9.3.1000"  # LibreDVT run-time synthetic data (QMS-REG-001)
LONG = ("SQ", "UN", "UT")
KEYS = {"ScheduledStationAETitle": "DVTMOD", "ScheduledProcedureStepStartDate": "20261223-20261224",
        "ScheduledProcedureStepStartTime": "080000-170000", "Modality": "CT", "PatientID": "LIBREDVT-1",
        "PatientName": "libredvt^te*", "ScheduledPerformingPhysicianName": "LIBREDVT^DOC?"}


def el(tag, vr, v=b"", explicit=True, undefined=False):
    """One element. v: bytes, str, or a list of items (each a list of elements as bytes)."""
    if isinstance(v, str):
        v = v.encode("ascii")
    if isinstance(v, list):
        v = b"".join(struct.pack("<HHI", 0xFFFE, 0xE000, 0xFFFFFFFF if undefined else len(i)) + i +
                     (struct.pack("<HHI", 0xFFFE, 0xE00D, 0) if undefined else b"") for i in v)
        n = 0xFFFFFFFF if undefined else len(v)
        v += struct.pack("<HHI", 0xFFFE, 0xE0DD, 0) if undefined else b""
    else:
        v += (b"\0" if vr == "UI" else b" ") * (len(v) % 2)
        n = len(v)
    head = struct.pack("<HH", tag >> 16, tag & 0xFFFF)
    if not explicit:
        return head + struct.pack("<I", n) + v
    if vr in LONG:
        return head + vr.encode() + b"\0\0" + struct.pack("<I", n) + v
    return head + vr.encode() + struct.pack("<H", n) + v


STEP = {0x00080060: ("CS", "CT"), 0x00400001: ("AE", "DVTMOD"), 0x00400002: ("DA", "20261223"),
        0x00400003: ("TM", "0900"), 0x00400006: ("PN", "LIBREDVT^DOC1"), 0x00400007: ("LO", "TEST STEP"),
        0x00400008: ("SQ", []), 0x00400009: ("SH", "SPS1"), 0x00400010: ("SH", ""), 0x00400011: ("SH", "")}
TOP = {0x00080050: ("SH", "LDVT1"), 0x00080090: ("PN", ""), 0x00081110: ("SQ", []), 0x00081120: ("SQ", []),
       0x00100010: ("PN", "LIBREDVT^TEST"), 0x00100020: ("LO", "LIBREDVT-1"), 0x00100030: ("DA", ""),
       0x00100040: ("CS", ""), 0x00101030: ("DS", ""), 0x00102000: ("LO", ""), 0x00102110: ("LO", ""),
       0x001021C0: ("US", b""), 0x0020000D: ("UI", ARC + ".1"), 0x00321032: ("PN", ""), 0x00321060: ("LO", "TEST"),
       0x00321064: ("SQ", []), 0x00380010: ("LO", ""), 0x00380050: ("LO", ""), 0x00380300: ("LO", ""),
       0x00380500: ("LO", ""), 0x00401001: ("SH", "RP1"), 0x00401003: ("SH", ""), 0x00401004: ("LO", ""),
       0x00403001: ("LO", "")}


def ds(elems, explicit=True, undefined=False):
    return b"".join(el(t, vr, v, explicit, undefined) for t, (vr, v) in sorted(elems.items()))


def build(top=None, step=None, steps=None, explicit=True, undefined=False):
    """A complete item with changes; None as a change leaves the element out."""
    def merged(base, ch):
        return {t: v for t, v in {**base, **(ch or {})}.items() if v is not None}
    one = ds(merged(STEP, step), explicit, undefined)
    t = merged({**TOP, 0x00400100: ("SQ", [one] if steps is None else steps)}, top)
    return ds(t, explicit, undefined)


def item(data, keys=KEYS, expect=(), mask=False, explicit=True, profile=""):
    return w.worklist_item(1, data, explicit, keys, list(expect), mask, profile)


def attr(it, name):
    return next(a for a in it["attributes"] if a["name"].split(".")[-1] == name)


def unmatched(it):
    return {a["name"].split(".")[-1] for a in it["attributes"] if a.get("matched") is False}


class Identifier(unittest.TestCase):
    def test_complete_item_in_every_encoding(self):
        for explicit in (True, False):
            for undefined in (True, False):
                it = item(build(explicit=explicit, undefined=undefined), explicit=explicit)
                self.assertEqual((it["identifier"], it["sps_count"], it["charset_errors"]), ("ok", 1, []))
                self.assertEqual(unmatched(it), set())
                self.assertEqual(sum("matched" in a for a in it["attributes"]), len(KEYS))
                self.assertTrue(all(a["present"] for a in it["attributes"]))
                self.assertEqual(attr(it, "PatientName")["value"], "LIBREDVT^TEST")

    def test_unreadable_identifiers(self):
        good = build()
        self.assertEqual(item(None)["identifier"], "missing")
        self.assertEqual(item(b"")["identifier"], "missing")
        self.assertEqual(item(b"\0" * (w.MWL_MAX_IDENTIFIER + 1))["identifier"], "too_large")
        for name, b in {"garbage": b"NOT A DATA SET..", "cut short": good[:-1],
                        "cut in a value": build(top={0x00403001: ("LO", "TEXT")})[:-1], "cut in header": good + b"\1\0",
                        "wrong syntax": build(explicit=False), "repeated element": good + el(0x00403001, "LO"),
                        "depth": self.nested(40)}.items():
            it = item(b)
            self.assertEqual(it, {"index": 1, "identifier": "undecodable"}, name)

    @staticmethod
    def nested(n):
        b = b""
        for _ in range(n):
            b = el(0x00081110, "SQ", [b])
        return b

    def test_sequence_cardinality_and_empty_forms(self):
        self.assertEqual(item(build(steps=[]))["sps_count"], 0)
        self.assertEqual(item(build(top={0x00400100: None}))["sps_count"], 0)
        self.assertEqual(item(build(steps=[ds(STEP), ds(STEP)]))["sps_count"], 2)
        for form in ([], [b""], [ds({0x00081150: ("UI", ""), 0x00081155: ("UI", "")})]):
            a = attr(item(build(top={0x00081110: ("SQ", form)})), "ReferencedStudySequence")
            self.assertEqual((a["present"], a["empty"]), (True, True), form)
        it = item(build(top={0x00081110: ("SQ", [ds({0x00081150: ("UI", "1.2")})])}))
        self.assertFalse(attr(it, "ReferencedStudySequence")["empty"])
        self.assertTrue(attr(it, "ReferencedSOPInstanceUID")["empty"])
        # A code sequence without a code has no value.
        for code, empty in (({0x00080104: ("LO", "MEANING")}, True), ({0x00080100: ("SH", "C1")}, False),
                            ({0x00080120: ("UR", "urn:x")}, False)):
            if 0x00080120 in code:
                b = struct.pack("<HH2sHI", 8, 0x120, b"UR", 0, 6) + b"urn:x "
            else:
                b = ds(code)
            a = attr(item(build(top={0x00321064: ("SQ", [b])})), "RequestedProcedureCodeSequence")
            self.assertEqual(a["empty"], empty, code)

    def test_absent_and_blank_return_keys(self):
        it = item(build(top={0x00100030: None, 0x0020000D: ("UI", "")}, step={0x00400009: ("SH", "  ")}))
        self.assertEqual(attr(it, "PatientBirthDate"), {"name": "PatientBirthDate", "present": False, "empty": True})
        for k in ("StudyInstanceUID", "ScheduledProcedureStepID"):
            self.assertEqual((attr(it, k)["present"], attr(it, k)["empty"]), (True, True))


class Matching(unittest.TestCase):
    def test_one_wrong_value_per_key(self):
        for name, ch in {
            "ScheduledStationAETitle": dict(step={0x00400001: ("AE", "OTHER")}),
            "Modality": dict(step={0x00080060: ("CS", "MR")}),
            "PatientID": dict(top={0x00100020: ("LO", "LIBREDVT-2")}),
            "PatientName": dict(top={0x00100010: ("PN", "OTHER^TEST")}),
            "ScheduledPerformingPhysicianName": dict(step={0x00400006: ("PN", "LIBREDVT^DOC12")}),
            "ScheduledProcedureStepStartTime": dict(step={0x00400003: ("TM", "0759")}),
        }.items():
            self.assertEqual(unmatched(item(build(**ch))), {name})

    def test_missing_value_never_matches(self):
        it = item(build(top={0x00100010: ("PN", ""), 0x00100020: None},
                        step={0x00400001: ("AE", ""), 0x00080060: None, 0x00400002: ("DA", ""), 0x00400006: None}))
        self.assertEqual(unmatched(it), set(KEYS))

    def test_station_may_have_several_values_and_spaces(self):
        self.assertEqual(unmatched(item(build(step={0x00400001: ("AE", "OTHER\\ DVTMOD ")}))), set())

    def test_date_and_time_are_one_period(self):
        def m(d, t, dk="20261223-20261224", tk="080000-170000"):
            return w.match_start(dk, tk, d, t)
        self.assertEqual(m("20261223", "030000"), (True, False))
        self.assertEqual(m("20261224", "030000"), (True, True))  # inside the period, outside the clock times
        self.assertEqual(m("20261224", "170001"), (True, False))
        self.assertEqual(m("20261224", "170000.5"), (True, True))
        self.assertEqual(m("20261222", "120000"), (False, False))
        self.assertEqual(m("20261225", "120000"), (False, False))
        self.assertEqual(m("20261223", "", tk=""), (True, True))
        self.assertEqual(m("20261224", "09", dk="20261224"), (True, True))
        for d, t in (("2026.12.24", "0900"), ("20261324", "0900"), ("20261224", "9:00"), ("20261224", "2500")):
            self.assertIn(False, m(d, t), (d, t))

    def test_names(self):
        for key, value, want in (("Doe^John", "DOE^JOHN^^", True), ("DOE*", "DOE^JOHN", True), ("DOE", "DOE^JOHN", False),
                                 ("D?E^JOHN", "DOE^JOHN", True), ("D.E^JOHN", "DOE^JOHN", False), ("A*", "", False),
                                 ("=山田*", "YAMADA^TARO=山田^太郎", True), ("山田*", "YAMADA^TARO=山田^太郎", False)):
            self.assertEqual(w.match_name(key, value), want, (key, value))

    def test_expected_items(self):
        exp = [("accession_number", "LDVT1"), ("sps_id", "SPS1"), ("accession_number", "SPS1"), ("sps_id", "LDVT1")]
        self.assertEqual(item(build(), expect=exp)["expected"], [0, 1])


class CharacterSets(unittest.TestCase):
    CASES = {  # term: (encoded name, decoded name)
        "ISO_IR 100": ("LIBREDVT^J\u00f6rg".encode("latin-1"), "LIBREDVT^J\u00f6rg"),
        "ISO_IR 192": ("LIBREDVT^J\u00f6rg=\u5c71\u7530".encode(), "LIBREDVT^J\u00f6rg=\u5c71\u7530"),
        "ISO 2022 IR 100": ("LIBREDVT^J\u00f6rg".encode("latin-1"), "LIBREDVT^J\u00f6rg"),
        # PS3.5 H.3.1
        "\\ISO 2022 IR 87": (b"Yamada^Tarou=\x1b$B;3ED\x1b(B^\x1b$BB@O:\x1b(B=\x1b$B$d$^$@\x1b(B^\x1b$B$?$m$&\x1b(B",
                             "Yamada^Tarou=\u5c71\u7530^\u592a\u90ce=\u3084\u307e\u3060^\u305f\u308d\u3046"),
        # PS3.5 I.2
        "\\ISO 2022 IR 149": (b"Hong^Gildong=\x1b$)C\xfb\xf3^\x1b$)C\xd1\xce\xd4\xd7=\x1b$)C\xc8\xab^\x1b$)C\xb1\xe6\xb5\xbf",
                              "Hong^Gildong=\u6d2a^\u5409\u6d1e=\ud64d^\uae38\ub3d9"),
    }

    @staticmethod
    def named(term, name):
        ch = {0x00100010: ("PN", name)}
        if term is not None:
            ch[0x00080005] = ("CS", term)
        return item(build(top=ch), keys={})

    def test_declared_sets_decode(self):
        for term, (raw, text) in self.CASES.items():
            it = self.named(term, raw)
            self.assertEqual((it["charset_errors"], attr(it, "PatientName")["value"]), ([], text), term)

    def test_wrong_or_missing_set(self):
        latin, utf8, jp = (self.CASES[t][0] for t in ("ISO_IR 100", "ISO_IR 192", "\\ISO 2022 IR 87"))
        for term, raw, reason in ((None, latin, "missing"), ("", latin, "missing"), ("ISO_IR 192", latin, "undecodable"),
                                  ("ISO_IR 100", jp, "undecodable"), ("\\ISO 2022 IR 149", jp, "undecodable"),
                                  ("ISO_IR 100", "\u5c71\u7530".encode(), "undecodable"), ("NONSENSE", b"A", "undecodable"),
                                  ("\\ISO_IR 192", utf8, "undecodable"), ("ISO 2022 IR 100\\ISO 2022 IR 87", b"\x1b$B;", "undecodable")):
            self.assertIn({"name": "PatientName", "reason": reason}, self.named(term, raw)["charset_errors"], (term, raw))

    def test_item_level_set_and_ascii_attributes(self):
        o = "Unters\u00fcchung".encode("latin-1")
        self.assertEqual(item(build(step={0x00080005: ("CS", "ISO_IR 100"), 0x00400007: ("LO", o)}))["charset_errors"], [])
        self.assertEqual(item(build(top={0x00080005: ("CS", "ISO_IR 100")}, step={0x00400007: ("LO", o)}))["charset_errors"], [])
        self.assertEqual(item(build(top={0x00080005: ("CS", "ISO_IR 100")}, step={0x00400001: ("AE", o)}))["charset_errors"],
                         [{"name": "ScheduledStationAETitle", "reason": "undecodable"}])


class Masking(unittest.TestCase):
    def test_no_returned_value_leaves_the_worker(self):
        secret = {t: (vr, "ZQX%d" % i) for i, (t, (vr, v)) in enumerate(TOP.items()) if vr not in ("SQ", "US")}
        step = {t: (vr, "ZQXS%d" % i) for i, (t, (vr, v)) in enumerate(STEP.items()) if vr != "SQ"}
        ref = ("SQ", [ds({0x00081150: ("UI", "ZQXR1"), 0x00081155: ("UI", "ZQXR2")})])
        bad = {0x00100010: ("PN", b"ZQX\xff"), 0x00080005: ("CS", "ZQXC")}
        for ch in ({}, {0x00081110: ref}, bad, {**bad, 0x00090010: ("LO", b"ZQX\xfe")}):
            for steps in (None, [], [ds(step), ds(step)]):
                b = build(top={**secret, **ch}, step=step, steps=steps)
                self.assertNotIn("ZQX", json.dumps(item(b, mask=True)))
                self.assertIn("ZQX", json.dumps(item(b)))  # the search finds unmasked values
        self.assertEqual(attr(item(build(top=secret), mask=True), "PatientID"),
                         {"name": "PatientID", "present": True, "empty": False, "matched": False})


class ProfileRAD5(unittest.TestCase):
    """The facts for ihe-rad-5 (DVT-SRS-207); the verdict is in Go."""
    CODE = {0x00080100: ("SH", "C1"), 0x00080102: ("SH", "99LDVT")}
    MEANING = {**CODE, 0x00080104: ("LO", "ZQXM")}

    @staticmethod
    def facts(mask=False, **ch):
        return item(build(**ch), mask=mask, profile="ihe-rad-5")["rad5"]

    def test_code_meaning_is_counted_per_sequence(self):
        none = {"items": 0, "with_meaning": 0}
        for key, tag, level in (("requested_procedure_codes", 0x00321064, "top"), ("protocol_codes", 0x00400008, "step"),
                                ("reason_codes", 0x0040100A, "top")):
            for items, want in (
                    (None, none), ([], none), ([b""], none), ([ds({0x00080100: ("SH", ""), 0x00080102: ("SH", "")})], none),
                    ([ds(self.MEANING)], {"items": 1, "with_meaning": 1}),
                    ([ds({**self.CODE, 0x00080104: ("LO", "")})], {"items": 1, "with_meaning": 1}),  # Type 2: may be empty
                    ([ds(self.CODE)], {"items": 1, "with_meaning": 0}),
                    ([ds(self.MEANING), ds(self.CODE)], {"items": 2, "with_meaning": 1})):
                f = self.facts(**{level: {tag: None if items is None else ("SQ", items)}})
                self.assertEqual(f[key], want, (key, items))
                for other in {"requested_procedure_codes", "protocol_codes", "reason_codes"} - {key}:
                    self.assertEqual(f[other], none, (key, items))

    def test_study_reference(self):
        def ref(uid):
            return ds({0x00081150: ("UI", "1.2.840.10008.3.1.2.3.1"), 0x00081155: ("UI", uid)})
        same, other = ref(ARC + ".1"), ref(ARC + ".2")
        for items, want in (([], (0, False)), ([b""], (0, False)), ([same], (1, True)), ([other], (1, False)),
                            ([same, same], (2, True)), ([same, other], (2, False)), ([ref("")], (1, False))):
            f = self.facts(top={0x00081110: ("SQ", items)})
            self.assertEqual((f["study_references"], f["study_reference_matches"]), want, items)
        f = self.facts(top={0x00081110: ("SQ", [ref("")]), 0x0020000D: ("UI", "")})  # two empty UIDs are no match
        self.assertFalse(f["study_reference_matches"])

    def test_only_with_the_profile_and_without_values(self):
        ch = dict(top={0x0040100A: ("SQ", [ds(self.MEANING)]), 0x00321064: ("SQ", [ds(self.MEANING)])})
        self.assertNotIn("rad5", item(build(**ch)))
        self.assertNotIn("rad5", item(b"NOT A DATA SET..", profile="ihe-rad-5"))
        self.assertNotIn("ZQX", json.dumps(item(build(**ch), mask=True, profile="ihe-rad-5")))


class Rsp(dict):
    """Stands in for a status data set."""
    def __getattr__(self, k):
        return self[k]


class Assoc:
    """Stands in for a pynetdicom association: yields scripted responses."""

    def __init__(self, script, queue):
        self.script, self.queue, self.calls, self.dimse_timeout = script, queue, [], None

    def send_c_find(self, query, model, msg_id):
        self.calls.append("find")
        return self.replies()

    def replies(self):
        for r in self.script(self):
            if r is None:  # closed or timed out
                yield Rsp(), None
                return
            st, data = r[0], r[1]
            self.queue.append({"status": st, "to": r[2] if len(r) > 2 else 1, "has_data": data is not None,
                               "data": data or b"", "comment": "ZQX COMMENT"})
            yield Rsp(Status=st), None
            if st not in (0xFF00, 0xFF01):
                return

    def send_c_cancel(self, msg_id, query_model):
        self.calls.append("cancel")


def exchange(script, max_items=2, timeout=5, mask=False):
    q = collections.deque()
    a, xs = Assoc(script, q), w.Exchanges("h:104")
    doc = {"ended": "", "received": 0, "cancelled": False, "final_status": None, "final_identifier": False, "items": []}
    args = argparse.Namespace(timeout=timeout, max_items=max_items, mask_values=mask, profile="", orders=False)
    w._mwl_find(a, None, args, {}, [], True, q, xs, doc)
    doc["exchanges"] = xs.doc()
    return a, doc


class Loop(unittest.TestCase):
    def test_final_statuses_and_identifiers(self):
        a, d = exchange(lambda _: [(0xFF00, build()), (0xFF01, None), (0x0000, None)])
        self.assertEqual((d["ended"], d["final_status"], d["received"], d["final_identifier"]), ("final", 0, 2, False))
        self.assertEqual([i["identifier"] for i in d["items"]], ["ok", "missing"])
        self.assertEqual([x.get("dimse_status") for x in d["exchanges"]], [None, "0xFF00", "0xFF01", "0x0000"])
        self.assertEqual(a.calls, ["find"])
        self.assertTrue(exchange(lambda _: [(0x0000, build())])[1]["final_identifier"])
        for st in (0xA700, 0xA900, 0xC001, 0xFE00):
            self.assertEqual(exchange(lambda _: [(st, None)])[1]["final_status"], st)

    def test_closed_after_a_pending_response(self):
        _, d = exchange(lambda _: [(0xFF00, build()), None])
        self.assertEqual((d["ended"], d["final_status"], d["received"]), ("closed", None, 1))

    def test_response_to_another_message(self):
        _, d = exchange(lambda _: [(0x0000, None, 7)])
        self.assertEqual(d["exchanges"][-1]["error"]["kind"], "protocol")

    def test_limit_sends_one_cancel(self):
        def polite(a):
            while "cancel" not in a.calls:
                yield 0xFF00, build()
            yield 0xFE00, None
        a, d = exchange(polite)
        self.assertEqual(a.calls, ["find", "cancel"])
        self.assertEqual((d["cancelled"], d["received"], len(d["items"]), d["final_status"]), (True, 3, 2, 0xFE00))
        a, d = exchange(lambda _: [(0xFF00, build())] * 2 + [(0, None)])  # exactly the limit is allowed
        self.assertEqual((a.calls, d["cancelled"]), (["find"], False))

    def test_endless_peer_that_ignores_the_cancel(self):
        def endless(_):
            while True:
                yield 0xFF00, b""
        t0 = w.time.monotonic()
        a, d = exchange(endless, timeout=0.5)
        self.assertLess(w.time.monotonic() - t0, 2)
        self.assertEqual((a.calls, d["ended"]), (["find", "cancel"], "timeout"))
        self.assertEqual((len(d["items"]), len(d["exchanges"])), (2, 5))

    def test_masked_comment_is_dropped(self):
        for mask in (True, False):
            _, d = exchange(lambda _: [(0xFF00, build()), (0xA700, None)], mask=mask)
            self.assertEqual("ZQX" in json.dumps(d), not mask)


if __name__ == "__main__":
    unittest.main()
