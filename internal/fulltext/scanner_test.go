package fulltext

import (
	"slices"
	"testing"
)

func TestTermsLatin(t *testing.T) {
	got := Terms("Hello-World_2")
	want := []string{"2", "hello", "world"}
	if !slices.Equal(got, want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
}

func TestTermsCJKBigrams(t *testing.T) {
	got := Terms("全文搜索")
	want := []string{"全文", "文搜", "搜索"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
}

func TestTermsSingleCJK(t *testing.T) {
	got := Terms("搜")
	if !slices.Equal(got, []string{"搜"}) {
		t.Fatalf("Terms = %v", got)
	}
}

func TestTermsMixedRun(t *testing.T) {
	got := Terms("搜索HTML")
	want := []string{"html", "搜索"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
}

func TestScanOffsets(t *testing.T) {
	toks := Scan("全文搜索")
	if len(toks) != 3 {
		t.Fatalf("len = %d, want 3", len(toks))
	}
	if toks[0].Term != "全文" || toks[0].Start != 0 || toks[0].End != 2 {
		t.Fatalf("tok0 = %+v", toks[0])
	}
	if toks[1].Term != "文搜" || toks[1].Start != 1 {
		t.Fatalf("tok1 = %+v", toks[1])
	}
}

func TestCountTerms(t *testing.T) {
	got := CountTerms("ab ab cd")
	if got["ab"] != 2 || got["cd"] != 1 {
		t.Fatalf("CountTerms = %v", got)
	}
}

func TestQueryGroups(t *testing.T) {
	got := Query(`foo "bar baz" qux`)
	want := [][]string{{"foo"}, {"bar", "baz"}, {"qux"}}
	if len(got) != len(want) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("group %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestQueryKeepsCJKOrder(t *testing.T) {
	got := Query("全文搜索")
	if len(got) != 1 {
		t.Fatalf("Query = %v, want one phrase group", got)
	}
	want := []string{"全文", "文搜", "搜索"}
	if !slices.Equal(got[0], want) {
		t.Fatalf("group = %v, want %v in original order", got[0], want)
	}
}

func TestQueryUnclosedQuote(t *testing.T) {
	// An unpaired quote is just a separator: the rest still becomes terms.
	got := Query(`foo "bar`)
	want := [][]string{{"foo"}, {"bar"}}
	if len(got) != len(want) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("group %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestQueryEmpty(t *testing.T) {
	if got := Query("   "); len(got) != 0 {
		t.Fatalf("Query = %v, want empty", got)
	}
}
