// Package conformance locates the Unicode conformance data files for tests.
//
// The files (BidiTest.txt, BidiCharacterTest.txt, LineBreakTest.txt and the
// other break tests) are not stored in this repository. Tests find them in
// the directory named by ONEFONT_CONFORMANCE_DIR, which holds the files
// side by side, or in a checkout of the onefont shared test data named by
// ONEFONT_TEST_DATA. Without either, the tests that need them are skipped.
package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Path returns the path of the named conformance file, or skips the test.
func Path(t testing.TB, name string) string {
	t.Helper()
	if d := os.Getenv("ONEFONT_CONFORMANCE_DIR"); d != "" {
		return filepath.Join(d, name)
	}
	if d := os.Getenv("ONEFONT_TEST_DATA"); d != "" {
		sub := "suites/segment/unicode"
		if strings.HasPrefix(name, "Bidi") {
			sub = "suites/bidi/unicode"
		}
		return filepath.Join(d, filepath.FromSlash(sub), name)
	}
	t.Skip("set ONEFONT_CONFORMANCE_DIR (or ONEFONT_TEST_DATA) to run the Unicode conformance files")
	return ""
}
