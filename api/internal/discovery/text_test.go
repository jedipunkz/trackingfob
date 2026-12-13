package discovery

import (
	"math"
	"slices"
	"testing"
)

func TestTerms(t *testing.T) {
	z, err := DefaultTokenizer()
	if err != nil {
		t.Fatal(err)
	}
	got := z.Terms("機械学習のモデルをRustで実装することについて。The quick Go compiler and the Rust borrow checker 2026")
	for _, want := range []string{"機械学習", "モデル", "実装", "rust", "go", "compiler", "borrow", "checker", "quick"} {
		if !slices.Contains(got, want) {
			t.Errorf("Terms lacks %q: %v", want, got)
		}
	}
	for _, bad := range []string{"the", "and", "こと", "2026", "の", "機械", "学習"} {
		if slices.Contains(got, bad) {
			t.Errorf("Terms contains %q: %v", bad, got)
		}
	}
}

func TestTFIDF(t *testing.T) {
	corpus := NewCorpus([][]string{{"go", "common"}, {"rust", "common"}, {"common"}, {"go"}})
	if corpus.N != 4 || corpus.DF["common"] != 3 || corpus.DF["go"] != 2 {
		t.Fatalf("corpus = %+v", corpus)
	}
	if got, want := corpus.IDF("unseen"), math.Log(5)+1; math.Abs(got-want) > 1e-9 {
		t.Errorf("IDF(unseen) = %v, want %v", got, want)
	}
	docs := []WeightedDoc{
		{Terms: []string{"go", "common", "common"}, Weight: 1.0},
		{Terms: []string{"rust"}, Weight: 3.0},
		{Terms: []string{"go"}, Weight: 1.5},
	}
	scores := TFIDF(docs, corpus)
	// rust: 3.0 * (ln(5/2)+1); go: 2.5 * (ln(5/3)+1); common: 2 * (ln(5/4)+1)
	if !(scores["rust"] > scores["go"] && scores["go"] > scores["common"]) {
		t.Fatalf("scores = %v", scores)
	}
	top := TopTerms(scores, 2)
	if len(top) != 2 || top[0].Term != "rust" || top[0].Score != 1 || top[1].Term != "go" || top[1].Score >= 1 {
		t.Fatalf("TopTerms = %+v", top)
	}
}
