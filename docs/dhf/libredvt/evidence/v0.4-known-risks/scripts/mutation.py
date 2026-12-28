#!/usr/bin/env python3
"""Puts one fault at a time into the known-risks code; a test must then fail.
Run it in a separate worktree: python3 mutation.py REPO"""
import pathlib, subprocess, sys
R = pathlib.Path(sys.argv[1]); W = "modules/dvt/internal/web/"; K = "modules/dvt/knownrisks.go"
M = [
 ("popup never shown", W + "server.go", 'name != "known-risks" && s.risksPending(r)', "false"),
 ("popup on the document page", W + "server.go", 'name != "known-risks" && s.risksPending(r)', "s.risksPending(r)"),
 ("answer not remembered in the session", W + "knownrisks.go", "ses.risksAnswered.Store(true)", "_ = ses"),
 ("close remembered like accept", W + "knownrisks.go", '	switch answer {\n	case "accept":', '	switch map[string]string{"accept": "accept", "close": "accept"}[answer] {\n	case "accept":'),
 ("acceptance ignored", W + "knownrisks.go", "return err != nil || c.Value != s.riskMark", "return err != nil || c.Value != \"\""),
 ("any acceptance counts", W + "knownrisks.go", "return err != nil || c.Value != s.riskMark", "return err != nil || c == nil"),
 ("mark without the version", W + "knownrisks.go", 'version + "\\n" + dvt', '"\\n" + dvt'),
 ("mark without the text", W + "knownrisks.go", 'version + "\\n" + dvt.KnownRisksText', 'version + "\\n" + dvt.KnownRisksText[:0]'),
 ("unknown answer accepted", W + "knownrisks.go", '	case "close":\n	default:', '	case "close":\n	case "never":'),
 ("page behind stays usable", W + "ui.html.tmpl", "<main{{if .Risks}} inert{{end}}>", "<main>"),
 ("document in the same tab", W + "ui.html.tmpl", ' href="/known-risks" target="_blank"', ' href="/known-risks"'),
 ("no link in the footer", W + "ui.html.tmpl", '<a href="/known-risks">Known risks</a>', "Known risks"),
 ("mitigation not shown", W + "ui.html.tmpl", "<td>{{.Mitigation}}</td>", "<td></td>"),
 ("release not checked", K, "m != nil && m[1] != d.Version", "m != nil && false"),
 ("release candidate not checked", K, r"(-rc\.\d+)?$", "$"),
 ("empty column accepted", K, 'if c[j] == "" {', "if false {"),
 ("any level accepted", K, 'if c[1] != "High" &&', 'if false && c[1] != "High" &&'),
 ("ID used twice accepted", K, "|| seen[c[0]]", ""),
 ("document without a risk accepted", K, "case len(seen) == 0:", "case false:"),
 ("check always succeeds", "modules/dvt/cmd/libredvt/risks.go", "		return 1\n", "		return 0\n"),
 ("image without the document", "deploy/docker/Dockerfile.dvt", "COPY modules/dvt/KNOWN-RISKS.md /opt/libredvt/KNOWN-RISKS.md\n", ""),
 ("image build without the check", "deploy/docker/Dockerfile.dvt", 'RUN ["/usr/local/bin/libredvt", "risks", "-check"]\n', ""),
]
killed = 0
for name, f, a, b in M:
    p = R / f; s = p.read_text()
    assert s.count(a) == 1, (name, s.count(a))
    p.write_text(s.replace(a, b))
    try:
        r = subprocess.run(["go", "test", "-count=1", "-run", "Risks", "./modules/dvt", "./modules/dvt/internal/web",
                            "./modules/dvt/cmd/libredvt"], cwd=R, capture_output=True, text=True)
    finally:
        p.write_text(s)
    out = r.stdout + r.stderr
    v = "NOT BUILT" if "build failed" in out else "killed" if r.returncode else "SURVIVED"
    killed += v == "killed"
    print(f"{name}: {v}", flush=True)
print(f"{killed} of {len(M)} killed")
