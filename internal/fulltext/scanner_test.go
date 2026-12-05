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

func TestTermsDedupesRepeated(t *testing.T) {
	got := Terms("全文全文")
	want := []string{"全文", "文全"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
}

func TestScanOffsets(t *testing.T) {
	toks := Scan("全文搜索")
	want := []Token{
		{Term: "全文", Start: 0, End: 2},
		{Term: "文搜", Start: 1, End: 3},
		{Term: "搜索", Start: 2, End: 4},
	}
	if !slices.Equal(toks, want) {
		t.Fatalf("Scan(全文搜索) = %+v, want %+v", toks, want)
	}

	latin := Scan("Hello")
	wantLatin := []Token{{Term: "hello", Start: 0, End: 5}}
	if !slices.Equal(latin, wantLatin) {
		t.Fatalf("Scan(Hello) = %+v, want %+v", latin, wantLatin)
	}

	single := Scan("搜")
	wantSingle := []Token{{Term: "搜", Start: 0, End: 1}}
	if !slices.Equal(single, wantSingle) {
		t.Fatalf("Scan(搜) = %+v, want %+v", single, wantSingle)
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

func TestQueryKeepsRepeatedTerms(t *testing.T) {
	// A repeated term inside a phrase is meaningful: it must not be dropped.
	if got, want := Query(`"全文全文"`), [][]string{{"全文", "文全", "全文"}}; !equalGroups(got, want) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
	if got, want := Query(`"ab ab cd"`), [][]string{{"ab", "ab", "cd"}}; !equalGroups(got, want) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
	// An unquoted repeated word is still one group per word.
	if got, want := Query("ab ab"), [][]string{{"ab"}, {"ab"}}; !equalGroups(got, want) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
}

func equalGroups(got, want [][]string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			return false
		}
	}
	return true
}
