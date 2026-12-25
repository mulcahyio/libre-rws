#!/usr/bin/env python3
"""Mutation check of the profile ihe-rad-5 (DVT-SRS-207) and, because the
same code changed, of the whole mwl step again.

Uses the runner and the mutants of ../../v0.4-mwl/scripts/mutation-mwl.py.
G23 there (profile silently ignored) tested the refusal that this change
removes; P11 takes its place. Same modes and environment:

  ENGINES_IMG=<test image of this tree> python3 mutation-rad5.py rules|all
"""
import importlib.util
import pathlib

HERE = pathlib.Path(__file__).resolve()
spec = importlib.util.spec_from_file_location("mwl", HERE.parents[2] / "v0.4-mwl/scripts/mutation-mwl.py")
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
E, R, J, T = m.E, m.R, "modules/dvt/internal/report/evidence.go", "modules/dvt/internal/report/report.html.tmpl"

RULES = [
    ("Q01 every item counted as having a meaning", "sum(_MEANING[1] in it for it in items)", "len(items)"),
    ("Q02 one empty item counted as an item", 'return v if vr == "SQ" and any(_has_value(it, t) for it in v for t in it) else []', 'return v if vr == "SQ" else []'),
    ("Q03 one matching reference is enough", "all(_text(it, 0x00081155", "any(_text(it, 0x00081155"),
    ("Q04 study reference always matches", '"study_reference_matches": bool(study)', '"study_reference_matches": True or bool(study)'),
    ("Q05 two empty UIDs match", '"study_reference_matches": bool(study) and ', '"study_reference_matches": '),
    ("Q06 reason codes read from the scheduled step", "codes(top, RAD5_REASON[1])", "codes(step, RAD5_REASON[1])"),
    ("Q07 facts given without the profile", "if profile else {})", "if True else {})"),
]
ENGINES = [
    ("N07 Code Meaning not requested", "    code = _CODE + ((_MEANING,) if profile else ())", "    code = _CODE"),
    ("N08 reason code sequence not requested", "MWL_TOP + ((RAD5_REASON,) if profile else ())", "MWL_TOP"),
    ("N09 profile keys requested without the profile", "MWL_TOP + ((RAD5_REASON,) if profile else ())", "MWL_TOP + (RAD5_REASON,)"),
]
GO = [
    ("P01 empty accession number accepted", R, '\tif by["AccessionNumber"].Empty {', "\tif false {"),
    ("P02 absent Code Meaning accepted", R, "s.c.Items - s.c.WithMeaning; n > 0 {", "s.c.Items - s.c.WithMeaning; n > 0 && false {"),
    ("P03 procedure codes not judged", R, "f.RequestedProcedureCodes}", "engine.MwlCodes{}}"),
    ("P04 protocol codes not judged", R, "f.ProtocolCodes}", "engine.MwlCodes{}}"),
    ("P05 reason codes not judged", R, "f.ReasonCodes}", "engine.MwlCodes{}}"),
    ("P06 several study references accepted", R, "\tcase f.StudyReferences > 1:", "\tcase false:"),
    ("P07 reference to another study accepted", R, "\tcase f.StudyReferences == 1 && !f.StudyReferenceMatches:", "\tcase false:"),
    ("P08 result of the rules ignored", R, 'listOr(bad, "complete"), len(bad) == 0, engine.MwlRAD5Source)', 'listOr(bad, "complete"), true, engine.MwlRAD5Source)'),
    ("P09 rules not applied", R, "\tif it.RAD5 != nil {", "\tif it.RAD5 != nil && false {"),
    ("P10 revision not in the evidence", R, "\t\tev.Worklist.Profile = engine.MwlRAD5Source", "\t\tev.Worklist.Profile = q.Profile"),
    ("P11 profile silently ignored", R, "Profile: ps.Profile,", 'Profile: "",'),
    ("P12 profile not passed to the worker", E, '\tadd("--profile", q.Profile)\n', ""),
    ("P13 missing or unasked facts accepted", E, '\tif (it.RAD5 != nil) != (q.Profile != "") {', "\tif false {"),
    ("P14 impossible counts accepted", E, "\t\tif c.WithMeaning < 0 || c.WithMeaning > c.Items {", "\t\tif c.Items < 0 {"),
    ("P15 reference count that does not fit accepted", E, "a.Empty != (it.RAD5.StudyReferences == 0)", "false"),
    ("P16 facts of an unreadable item accepted", E, " || it.RAD5 != nil {", " {"),
    ("P17 revision not in JUnit", J, '\tif w.Profile != "" {', "\tif false {"),
    ("P18 revision not in HTML", T, "{{with .Profile}}<dt>Profile</dt><dd>{{.}}</dd>{{end}}", ""),
]

m.RULE_MUTANTS += RULES
m.ENGINE_MUTANTS += ENGINES
m.GO_MUTANTS[:] = [g for g in m.GO_MUTANTS if not g[0].startswith(("G05 ", "G23 "))] + [
    ("G05 guard: 8 days allowed", R, "mwlMaxProductionDays = 7", "mwlMaxProductionDays = 8")] + GO  # gofmt moved its text
if __name__ == "__main__":
    m.main()
