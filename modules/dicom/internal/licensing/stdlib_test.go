package licensing

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The LibreKey client copy (third_party/librekey) uses only the Go standard
// library and its own packages: ML-DSA, ECDSA and SHA-512 come from Go 1.27,
// so licence verification adds no third-party code (SOUP) to LibreDCM.
func TestLibreKeyClientStandardLibraryOnly(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "third_party", "librekey")
	n := 0
	for _, pkg := range []string{"client", "license", "fingerprint", "request"} {
		files, err := filepath.Glob(filepath.Join(root, pkg, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no Go files (%v)", pkg, err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			af, err := parser.ParseFile(token.NewFileSet(), f, src, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range af.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				n++
				first := strings.SplitN(p, "/", 2)[0]
				if strings.Contains(first, ".") && !strings.HasPrefix(p, "github.com/mulcahyio/librekey/") {
					t.Errorf("%s imports %s: the LibreKey client must stay standard-library only", f, p)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no imports checked")
	}
}
