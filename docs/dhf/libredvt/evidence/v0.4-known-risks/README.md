# Evidence: known-risks document and warning (0.4.0)

**Approved 2026-12-28** (PR #131, decision-log entry 86). Written 2026-12-28 by Claude. Source:
decision-log entry 85. Requirements DVT-SRS-280 to -283, hazard DVT-HAZ-020.

| Check | Result | File |
|---|---|---|
| Unit tests: document, page, warning, command, image build file | pass | `modules/dvt/**/*risks*_test.go` |
| Fault injection, 22 faults | 22 caught | `mutation.log`, `scripts/mutation.py` |
| Real browser (Chromium): focus starts in the warning, the Tab key stays in it, a click behind it is blocked, the document opens in a new tab and the warning stays; Close asks again at the next login, Accept does not; no browser error | as required | `browser.log`, `scripts/browser.js` |
| Pictures of the warning and the document | | `popup.png`, `document.png` |

The warning works without JavaScript, so the page's content security policy is
unchanged. Reports are unchanged: its styles are only in the web interface.

**Needed before a release:** rc.3. LibreDVT's web interface, command line and
image changed; the test engines, the plan runner and the Python worker did not.
