package onefont

import (
	"strings"
	"testing"
)

// A warm Shaper iterating the runs of a text over a chain allocates nothing:
// the run, the pieces and the splitting state are the Shaper's own.
func TestChainShapeRunsWarmDoesNotAllocate(t *testing.T) {
	chain := coverChain(t)
	text := strings.Repeat("ab \u05d0\u05d1 cd \u0663\u0664. ", 40)
	s := NewShaper()
	liga, _ := ParseFeature("liga")
	for name, fn := range map[string]func(){
		"ShapeRuns": func() {
			for sr, err := range chain.ShapeRuns(s, text, WithLanguage("en"), WithFeatures(liga)) {
				if err != nil || sr.Run.Len() == 0 {
					t.Fatal(err)
				}
			}
		},
	} {
		fn()
		if n := testing.AllocsPerRun(20, fn); n != 0 {
			t.Errorf("%s: %v allocations per call", name, n)
		}
	}
}

// ShapeRuns leaves the chain untouched, so one chain serves several Shapers.
func TestShapeRunsKeepsChainReadOnly(t *testing.T) {
	chain := coverChain(t)
	before := len(chain.cuts)
	for range chain.ShapeRuns(NewShaper(), "ab \u05d0\u05d1 cd") {
	}
	if len(chain.cuts) != before {
		t.Errorf("the chain's scratch was used")
	}
}

func BenchmarkChainShapeRuns(b *testing.B) {
	chain := coverChain(b)
	text := strings.Repeat("ab \u05d0\u05d1 cd \u0663\u0664. ", 40)
	s := NewShaper()
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		for range chain.ShapeRuns(s, text) {
		}
	}
}

func BenchmarkShaperShapeText(b *testing.B) {
	chain := coverChain(b)
	text := strings.Repeat("ab \u05d0\u05d1 cd \u0663\u0664. ", 40)
	s := NewShaper()
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		for range s.ShapeText(text, chain) {
		}
	}
}
