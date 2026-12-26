package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/report"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// Verifies: DVT-SRS-226, DVT-SRS-228
func TestTestIDSettings(t *testing.T) {
	set := func(f func(*TestIDs)) TestIDs {
		c := DefaultTestIDs()
		f(&c)
		return c
	}
	prefix := func(p string) TestIDs { return set(func(c *TestIDs) { c.Prefix = p }) }
	pool := func(a, b Number) TestIDs { return set(func(c *TestIDs) { c.First, c.Last = a, b }) }
	arc := func(a string) TestIDs { return set(func(c *TestIDs) { c.UIDArc = a }) }
	for name, c := range map[string]struct {
		c    TestIDs
		want string // part of the error; "" is valid
	}{
		"defaults":                 {DefaultTestIDs(), ""},
		"letters and digits":       {prefix("Qa7_x-"), ""},
		"digits then a letter":     {prefix("9T"), ""},
		"16 characters":            {prefix("ABCDEFGH"), ""},
		"17 characters":            {prefix("ABCDEFGHI"), "17 characters"},
		"range makes it too long":  {set(func(c *TestIDs) { c.Last = 999999999999 }), "17 characters"},
		"no prefix":                {prefix(""), "must hold a letter"},
		"digits only":              {prefix("99"), "must hold a letter"},
		"wild card":                {prefix("T*"), "must hold a letter"},
		"value separator":          {prefix("T\\"), "must hold a letter"},
		"space":                    {prefix("T "), "must hold a letter"},
		"line end":                 {prefix("T\n"), "must hold a letter"},
		"umlaut":                   {prefix("TÜ"), "must hold a letter"},
		"starts with a dash":       {prefix("-T"), "must hold a letter"},
		"one number":               {pool(7, 7), ""},
		"zero":                     {pool(0, 7), "at least 1"},
		"backwards":                {pool(8, 7), "at least 1"},
		"own arc":                  {arc("1.2.826.0.1.3680043.10.99999"), ""},
		"below the default":        {arc(runtimeArc + ".5"), ""},
		"43 characters":            {arc("1.2." + strings.Repeat("9", 39)), ""},
		"44 characters":            {arc("1.2." + strings.Repeat("9", 40)), "44 characters"},
		"empty arc":                {arc(""), "not a UID arc"},
		"letters in the arc":       {arc("1.2.TEST"), "not a UID arc"},
		"leading zero":             {arc("1.2.03"), "not a UID arc"},
		"ends with a period":       {arc("1.2.3."), "not a UID arc"},
		"two numbers":              {arc("1.2"), "not a UID arc"},
		"first number 3":           {arc("3.2.1"), "not a UID arc"},
		"second number 40":         {arc("1.40.1"), "not a UID arc"},
		"second number 39":         {arc("1.39.1"), ""},
		"second number 40 under 2": {arc("2.40.1"), ""},
		"DICOM":                    {arc("1.2.840.10008"), "DICOM standard"},
		"below DICOM":              {arc("1.2.840.10008.5"), "DICOM standard"},
		"only looks like DICOM":    {arc("1.2.840.100085"), ""},
		"Libre Systems":            {arc("1.3.6.1.4.1.67686"), "belongs to Libre Systems"},
		"product UIDs":             {arc("1.3.6.1.4.1.67686.2.3"), "belongs to Libre Systems"},
		"next to the default":      {arc(runtimeArc + "1"), "belongs to Libre Systems"},
	} {
		err := c.c.Check()
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
		if err != nil {
			continue
		}
		if id, err := c.c.next(t.TempDir()); err != nil || len(id) > 16 || !strings.HasPrefix(id, c.c.Prefix) {
			t.Errorf("%s: %q %v", name, id, err)
		}
		a, b := c.c.newUID(), c.c.newUID()
		if a == b || !plan.ValidUID(a) || len(a) > 64 || !strings.HasPrefix(a, c.c.UIDArc+".") {
			t.Errorf("%s: UIDs %s %s", name, a, b)
		}
	}
	// Every fault is named at once.
	if err := (TestIDs{}).Check(); err == nil || strings.Count(err.Error(), "test_ids: ") != 3 {
		t.Errorf("%v", err)
	}
}

// Verifies: DVT-SRS-227
func TestTestIDsAreNeverReused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new") // made when it is not there
	take := func(prefix string, first, last Number) string {
		id, err := TestIDs{Prefix: prefix, First: first, Last: last}.next(dir)
		if err != nil {
			return err.Error()
		}
		return id
	}
	for i, c := range []struct {
		prefix      string
		first, last Number
		want        string
	}{
		{"T-", 5, 7, "T-5"},
		{"T-", 5, 7, "T-6"},
		{"T-", 9, 10, "T-09"}, // another range
		{"T-", 1, 20, "T-01"}, // a wider one goes round what is used
		{"T-", 5, 7, "T-7"},   // back in the first one
		{"T-", 5, 7, "no test ID: every number from T-5 to T-7 is used; set another range or prefix in test_ids"},
		{"T-", 5, 20, "T-08"}, // fills the gap
		{"T-", 5, 20, "T-10"}, // after 5-9
		{"U-", 5, 7, "U-5"},   // each prefix has its own numbers
		{"T-", 1, 20, "T-02"},
	} {
		if got := take(c.prefix, c.first, c.last); got != c.want {
			t.Errorf("%d: %q, want %q", i, got, c.want)
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, testIDFile))
	if string(b) != `{"T-":[{"from":1,"to":2},{"from":5,"to":10}],"U-":[{"from":5,"to":5}]}` {
		t.Errorf("%s", b)
	}
	// Runs at the same time never get the same number.
	var wg sync.WaitGroup
	var mu sync.Mutex
	seen := map[string]bool{}
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := TestIDs{Prefix: "P", First: 1, Last: 40}.next(dir)
			mu.Lock()
			defer mu.Unlock()
			if err != nil || seen[id] {
				t.Errorf("%q %v", id, err)
			}
			seen[id] = true
		}()
	}
	wg.Wait()
}

// runIDs runs a plan with the given settings and data directory.
func runIDs(t *testing.T, src string, c TestIDs, dir string) (*result.Run, []engine.MppsRequest) {
	t.Helper()
	var qs []engine.MppsRequest
	f := &fake{mppsFn: func(q engine.MppsRequest) (engine.MppsResult, error) {
		qs = append(qs, q)
		return simulate(q, goodSCP), nil
	}}
	rn := &Runner{Engines: f, WorkDir: t.TempDir(), Version: "test", TestIDs: c, DataDir: dir}
	return rn.Run(context.Background(), "id", setup(t, src), lab(), nil), qs
}

// Verifies: DVT-SRS-227, DVT-SRS-228
func TestMppsUsesTestIDSettings(t *testing.T) {
	c := TestIDs{Prefix: "QA", First: 500, Last: 501, UIDArc: "1.2.826.0.1.3680043.10.99999"}
	dir := t.TempDir()
	r, qs := runIDs(t, mppsSrc("id: a, type: mpps, phase: start", "id: b, type: mpps, phase: finish, start: a"), c, dir)
	if r.Verdict != result.Pass || len(qs) != 2 {
		t.Fatalf("%s %+v", r.Verdict, qs)
	}
	for _, q := range qs { // both phases belong to one order, which takes one number
		if o := q.Order; o.PatientID != "QA500" || o.AccessionNumber != "QA500" || o.StudyID != "QA500" || !hasMarker(o.PatientName) {
			t.Errorf("%+v", o)
		}
		for _, u := range []string{q.UID, q.WrongUID, q.SeriesUID, q.Order.StudyInstanceUID} {
			if !strings.HasPrefix(u, c.UIDArc+".") {
				t.Error(u)
			}
		}
	}
	html, _ := report.HTML(r)
	junit, _ := report.JUnit(r)
	js, _ := json.Marshal(r)
	for name, b := range map[string][]byte{"HTML": html, "JUnit": junit, "JSON": js} {
		if !strings.Contains(string(b), "QA500") {
			t.Errorf("%s report lacks the test ID", name)
		}
	}
	// A stored study keeps its own Accession Number and Study ID.
	_, qs = runIDs(t, mppsSrc("id: st, type: store, files: [\"fx/*.dcm\"]", oneMPPS), c, dir)
	if o := qs[0].Order; o.PatientID != "QA501" || o.AccessionNumber != "" || o.StudyID != "" {
		t.Errorf("stored study: %+v", o)
	}
	damaged, blocked := t.TempDir(), filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(filepath.Join(damaged, testIDFile), []byte(`{"QA":[{"from"`), 0o600)
	_ = os.WriteFile(blocked, nil, 0o600)
	null := t.TempDir()
	_ = os.WriteFile(filepath.Join(null, testIDFile), []byte("null"), 0o600)
	bad := c
	bad.Prefix = "500"
	for name, x := range map[string]struct {
		c    TestIDs
		dir  string
		want string
	}{
		"used up":        {c, dir, "every number from QA500 to QA501 is used"},
		"damaged record": {c, damaged, "is damaged"},
		"empty record":   {c, null, "is damaged"},
		"no directory":   {c, blocked, "no test ID"},
		"bad settings":   {bad, t.TempDir(), "must hold a letter"},
		"no settings":    {TestIDs{}, t.TempDir(), "test_ids"},
	} {
		r, qs := runIDs(t, mppsSrc(oneMPPS), x.c, x.dir)
		s := r.Steps[0]
		if m := strings.Join(s.Messages, " "); len(qs) != 0 || s.Verdict != result.Fail || problemKinds(s.Evidence) != result.ProblemConfig ||
			!strings.Contains(m, "nothing was sent") || !strings.Contains(m, x.want) {
			t.Errorf("%s: %d calls, %s %v", name, len(qs), s.Verdict, s.Messages)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(damaged, testIDFile)); string(b) != `{"QA":[{"from"` {
		t.Errorf("the damaged record was changed: %s", b)
	}
}

// An order from the worklist keeps its own identifiers and takes no number.
// Verifies: DVT-SRS-227
func TestWorklistOrderTakesNoTestID(t *testing.T) {
	dir := t.TempDir()
	rn := &Runner{TestIDs: DefaultTestIDs(), DataDir: dir}
	st := &sent{orders: map[string][]engine.WorkOrder{"w": {{PatientName: "LIBREDVT^A", PatientID: "P1", StudyInstanceUID: "1.2.3", Modality: "CT"}}}}
	yes := true
	q, why := rn.mppsRequest(plan.Step{Phase: engine.MppsBoth, FromWorklist: "w", Refusals: &yes}, lab(), st)
	if why != "" || q.Order.PatientID != "P1" || q.Order.StudyID != "" || q.TestID != "" {
		t.Errorf("%q %+v", why, q)
	}
	if _, err := os.Stat(filepath.Join(dir, testIDFile)); !os.IsNotExist(err) {
		t.Error("a number was used")
	}
}
