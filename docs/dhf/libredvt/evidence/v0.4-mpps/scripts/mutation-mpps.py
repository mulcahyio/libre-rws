#!/usr/bin/env python3
"""Mutation check of the mpps step (DVT-SRS-190, -193, -194, -220..225).

Uses the runner of ../../v0.4-mwl/scripts/mutation-mwl.py: a mutant whose
text is not found exactly once, or that does not compile, is INVALID, never
killed. The mwl mutants run too, because the association code is now shared.

  ENGINES_IMG=<test image of this tree> python3 mutation-mpps.py all|mpps|rules
      all: mwl, profile and mpps mutants; mpps: only the ones listed here;
      rules: only the worker rules, without Docker
"""
import importlib.util
import pathlib
import subprocess
import sys
import types

HERE = pathlib.Path(__file__).resolve()
spec = importlib.util.spec_from_file_location("rad5", HERE.parents[2] / "v0.4-mwl-rad5/scripts/mutation-rad5.py")
rad5 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(rad5)
m = rad5.m
E, R, P = "modules/dvt/internal/engine/mpps.go", "modules/dvt/internal/runner/mpps.go", m.P
RR, EW = m.RR, m.E
S = "modules/dvt/internal/runner/synthetic.go"
J, T = rad5.J, rad5.T

ENGINES = [
    ("V01 duplicate N-CREATE not sent", '        if send("duplicate", "N-CREATE", mpps_create(req), uid) is None:\n            return\n', ""),
    ("V02 wrong N-CREATE sent as IN PROGRESS", 'mpps_create(req, "COMPLETED"), req["wrong_uid"]', 'mpps_create(req), req["wrong_uid"]'),
    ("V03 second N-SET with the same status", 'other = "DISCONTINUED" if final == "COMPLETED" else "COMPLETED"', "other = final"),
    ("V04 final status ignored", 'mpps_final(req, final, series), uid)) and', 'mpps_final(req, "COMPLETED", series), uid)) and'),
    ("V05 clean-up sets COMPLETED", 'mpps_final(req, "DISCONTINUED", series), u)', 'mpps_final(req, "COMPLETED", series), u)'),
    ("V06 Study ID left out", 'StudyID="", ', ""),
    ("V07 end date not created", '        PerformedProcedureStepEndDate="", PerformedProcedureStepEndTime="",\n', '        PerformedProcedureStepEndTime="",\n'),
    ("V08 end time not set", '        PerformedProcedureStepEndTime=req["time"],\n', ""),
    ("V09 every instance in one series", 's = series.setdefault(f["series"],', 's = series.setdefault("",'),
    ("V10 an instance left out", '        count += 1', '        count += 1\n        s["others"] = []'),
    ("V11 changed file accepted", '        if str(ds.get("SOPInstanceUID")) != f["instance"] or', "        if False and"),
    ("V12 answer to another message accepted", ' or r["MessageIDBeingRespondedTo"] != n or', " or"),
    ("V13 answer to another operation accepted", 'if r["CommandField"] != MPPS_RESPONSES[op] or', "if"),
    ("V14 no character set named", '        ds.SpecificCharacterSet = "ISO_IR 192"\n    return ds', "        pass\n    return ds"),
    ("V15 protocol codes not copied", 'ScheduledProtocolCodeSequence=_codes(o["protocol_codes"])', "ScheduledProtocolCodeSequence=_codes([])"),
    ("V16 study reference not copied", 'ReferencedStudySequence=_refs(o["referenced_study"])', "ReferencedStudySequence=_refs([])"),
    ("V17 timeout reported as a closed connection", "            if waited >= args.timeout - 0.05:", "            if False:"),
    ("V18 affected instance not reported", '"sop_instance_uid": str(r["AffectedSOPInstanceUID"] or "")', '"sop_instance_uid": uid'),
    ("V19 Error ID not reported", '            x["dimse"]["error_id"] = int(r["ErrorID"])', "            pass"),
    ("V20 performed procedure codes not copied", 'ProcedureCodeSequence=_codes(o["requested_procedure_codes"])', "ProcedureCodeSequence=_codes([])"),
]
GO = [
    ("M01 not lab-only", P, "Wado, Stow, MPPS:\n\t\treturn true", "Wado, Stow:\n\t\treturn true"),
    ("M02 warning counted as success", R, "\t\tif engine.Warning(m.Status) {", "\t\tif false {"),
    ("M03 warning not an accepted request", E, "(*st == 0 || Warning(st))", "*st == 0"),
    ("M04 other instance accepted", R, 'a.SOPInstanceUID != "" && a.SOPInstanceUID != m.UID', "false"),
    ("M05 other class accepted", R, 'a.SOPClassUID != "" && a.SOPClassUID != engine.MPPSClass', "false"),
    ("M06 accepted wrong request not reported", R, "\t\tcase !engine.Failure(m.Status):\n\t\t\tev.AssertIf(id, m.UID, want, got, false,", "\t\tcase !engine.Failure(m.Status):\n\t\t\tev.AssertIf(id, m.UID, want, got, true,"),
    ("M07 refusal credited without valid requests", R, "credit := valid[engine.MppsCreate] && valid[engine.MppsFinal] && engine.Failure(m.Status)", "credit := engine.Failure(m.Status)"),
    ("M08 credit without the final N-SET", R, "credit := valid[engine.MppsCreate] && valid[engine.MppsFinal] &&", "credit := valid[engine.MppsCreate] &&"),
    ("M09 any refusal is the expected one", R, "exact := m.Status != nil && *m.Status == rule.status &&", "exact := m.Status != nil &&"),
    ("M10 Error ID not looked at", R, "(m.Case != engine.MppsAfterFinal || isFinalRefusal(m))", "true"),
    ("M11 duplicate rule expects 0x0110", R, "{0x0111,", "{0x0110,"),
    ("M12 no clean-up", R, "len(open) > 0 {\n\t\trn.closeOpen(ctx, p, t, q, open, ev)", "len(open) > 0 {"),
    ("M13 no clean-up after a worker failure", R, "\t\trn.closeOpen(ctx, p, t, q, open, ev)\n\t\treturn\n", "\t\t_ = open\n\t\treturn\n"),
    ("M14 wrong instance not cleaned up", R, "\t\t\tif m.Status == nil || !engine.Failure(m.Status) {\n\t\t\t\topen", "\t\t\tif false {\n\t\t\t\topen"),
    ("M15 unanswered N-CREATE not cleaned up", R, "created = m.Status == nil || engine.Performed(m.Status)", "created = engine.Performed(m.Status)"),
    ("M16 instance left open not listed", R, "\t\tev.MPPS.LeftOpen = append(ev.MPPS.LeftOpen, uid)\n", ""),
    ("M17 refused clean-up counts as closed", R, "got, closed := \"no answer\", false", "got, closed := \"no answer\", true"),
    ("M18 unknown instance counts as left open", R, "\t\t\tcase *m.Status == 0x0112:", "\t\t\tcase *m.Status == 0x0113:"),
    ("M19 unfinished start not closed", RR, "\tif t != nil && len(st.open) > 0 {", "\tif false {"),
    ("M20 no clean-up after a cancelled run", R, "ctx = context.WithoutCancel(ctx)", "_ = ctx"),
    ("M21 refused start remembered as open", R, "len(ms) == 1 && engine.Performed(ms[0].Status) {", "len(ms) == 1 {"),
    ("M22 marker not looked at", R, "if hasMarker(o.PatientName) && (", "if ("),
    ("M23 first of several items taken", R, "\tcase len(found) > 1:", "\tcase false:"),
    ("M24 selector ignored", R, "(sel == nil ||", "(true || sel == nil ||"),
    ("M25 marker as part of a name", S, "strings.EqualFold(strings.TrimSpace(family), testMarker)", 'strings.Contains(strings.ToUpper(family), testMarker)'),
    ("M26 failed worklist used", RR, "\t\t\t\tdelete(st.orders, ps.ID)", "\t\t\t\t_ = ps.ID"),
    ("M27 stored instances not referenced", R, "if ps.Phase != engine.MppsStart && ps.FromStore {", "if false {"),
    ("M28 from_store: false ignored", R, "if ps.Phase != engine.MppsStart && ps.FromStore {", "if ps.Phase != engine.MppsStart {"),
    ("M29 UID outside the arc", S, 'runtimeArc = "1.3.6.1.4.1.67686.9.3.1000"', 'runtimeArc = "1.3.6.1.4.1.67686.9.3.1001"'),
    ("M30 few random digits", S, 'runtimeArc + "." + randomDigits(120)', 'runtimeArc + "." + randomDigits(8)'),
    ("M31 worker may leave out a request", E, '\tif kind, _, _ := q.want(ms); kind != ""', '\tif kind, _, _ := q.want(ms); false && kind != ""'),
    ("M32 worker may use another instance", E, "out.DIMSE.SOPInstanceUID != uid ||", "false ||"),
    ("M33 reference count not checked", E, "\tif r.References != len(q.Files) {", "\tif false {"),
    ("M34 worker's order missing accepted", EW, "\tif (it.Order != nil) != q.Orders {", "\tif false {"),
    ("M35 order nobody asked for accepted", EW, "(it.Order != nil) != q.Orders {", "it.Order == nil && q.Orders {"),
    ("M36 statement not in JUnit", J, '{"mpps.statement", result.MPPSStatement},', ""),
    ("M37 statement not in HTML", T, "{{mppsStatement}}", ""),
    ("M38 finish without its start accepted", P, 'x == nil || x.Type != MPPS || x.Phase != "start" {', "x == nil && false {"),
    ("M39 instance finished twice", P, 'x.Type == MPPS && x.Phase == "finish" && x.Start == s.Start', "false"),
    ("M40 from_worklist without an mwl step", P, "x == nil || x.Type != MWL {", "x == nil && false {"),
    ("M41 instances not referenced by default", P, '\tif !s.keys["from_store"] {\n\t\ts.FromStore = true', '\tif !s.keys["from_store"] {\n\t\ts.FromStore = false'),
]


def run(cmd, **kw):
    """The engines tests of both steps, not of mwl alone."""
    return subprocess.run(["TestRealM(wl|pps)" if c == "TestRealMwl" else c for c in cmd], **kw)


# The text of these two profile mutants moved when items got an order.
Q07 = ("Q07 facts given without the profile", "step, terms)} if profile else {}", "step, terms)} if True else {}")
P16 = ("P16 facts of an unreadable item accepted", EW, " || it.RAD5 != nil ||", " ||")


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in ("all", "mpps", "rules"):
        sys.exit(__doc__)
    if sys.argv[1] == "mpps":
        m.RULE_MUTANTS[:], m.ENGINE_MUTANTS[:], m.GO_MUTANTS[:] = m.RULE_MUTANTS[:1], [], []
        sys.argv[1] = "all"
    m.RULE_MUTANTS[:] = [Q07 if q[0] == Q07[0] else q for q in m.RULE_MUTANTS]
    m.GO_MUTANTS[:] = [P16 if g[0] == P16[0] else g for g in m.GO_MUTANTS]
    m.ENGINE_MUTANTS += ENGINES
    m.GO_MUTANTS += GO
    m.subprocess = types.SimpleNamespace(run=run, TimeoutExpired=subprocess.TimeoutExpired)
    m.main()


if __name__ == "__main__":
    main()
