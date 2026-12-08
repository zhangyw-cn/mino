package fulltext

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func newTestIndex() *Index {
	return NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 20})
}

func TestIndexAddChangeRemove(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "sha1", "", false, []string{"hello world"})
	if got := x.Query(Query("hello")); len(got) != 1 || got[0].Path != "a.md" {
		t.Fatalf("Query = %+v", got)
	}
	x.Upsert("a.md", "sha2", "", false, []string{"goodbye"})
	if got := x.Query(Query("hello")); len(got) != 0 {
		t.Fatalf("stale term still hits: %+v", got)
	}
	if got := x.Query(Query("goodbye")); len(got) != 1 {
		t.Fatalf("new term missing: %+v", got)
	}
	x.Remove("a.md")
	if got := x.Query(Query("goodbye")); len(got) != 0 {
		t.Fatalf("removed doc still hits: %+v", got)
	}
	if indexed, _ := x.Stats(); indexed != 0 {
		t.Fatalf("indexed = %d, want 0", indexed)
	}
}

func TestIndexAndAcrossTerms(t *testing.T) {
	x := newTestIndex()
	x.Upsert("both.md", "s", "", false, []string{"alpha beta"})
	x.Upsert("only-alpha.md", "s", "", false, []string{"alpha"})
	got := x.Query(Query("alpha beta"))
	if len(got) != 1 || got[0].Path != "both.md" {
		t.Fatalf("Query = %+v", got)
	}
}

func TestIndexPhraseRejectsGap(t *testing.T) {
	x := newTestIndex()
	x.Upsert("gap.md", "s", "", false, []string{"bar xx baz"})
	x.Upsert("exact.md", "s", "", false, []string{"bar baz"})
	got := x.Query(Query(`"bar baz"`))
	if len(got) != 1 || got[0].Path != "exact.md" {
		t.Fatalf("Query = %+v", got)
	}
}

func TestIndexBigramRecallIsWide(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"全文搜索"})
	if got := x.Query(Query("文搜")); len(got) != 1 {
		t.Fatalf("known behaviour: 文搜 matches 全文搜索, got %+v", got)
	}
}

func TestIndexSnippetRanges(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"前缀全文搜索后缀"})
	got := x.Query(Query("全文搜索"))
	if len(got) != 1 || len(got[0].Snippets) != 1 {
		t.Fatalf("Query = %+v", got)
	}
	sn := got[0].Snippets[0]
	runes := []rune(sn.Text)
	for _, r := range sn.Ranges {
		if r[0] < 0 || r[1] > len(runes) || r[0] >= r[1] {
			t.Fatalf("range %v out of %d runes", r, len(runes))
		}
	}
	if len(sn.Ranges) != 1 {
		t.Fatalf("ranges = %v, want the whole 全文搜索 span", sn.Ranges)
	}
	if got := string(runes[sn.Ranges[0][0]:sn.Ranges[0][1]]); got != "全文搜索" {
		t.Fatalf("highlighted = %q", got)
	}
}

func TestIndexSnippetRangesUseUTF16(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"😀全文搜索"})
	got := x.Query(Query("搜索"))
	sn := got[0].Snippets[0]
	// UTF-16 offsets: the emoji is two units, so 搜索 starts at 2+2=4.
	if len(sn.Ranges) != 1 {
		t.Fatalf("ranges = %v", sn.Ranges)
	}
	if sn.Ranges[0][0] != 4 || sn.Ranges[0][1] != 6 {
		t.Fatalf("range = %v, want [4 6]", sn.Ranges[0])
	}
}

func TestIndexSingleCJKAndLatinPrefix(t *testing.T) {
	x := newTestIndex()
	x.Upsert("db.md", "s", "", false, []string{"数据库连接池"})
	x.Upsert("code.md", "s", "", false, []string{"preview width"})
	if got := x.Query(Query("库")); len(got) != 1 || got[0].Path != "db.md" {
		t.Fatalf("single CJK = %+v", got)
	}
	if got := x.Query(Query("previ")); len(got) != 1 || got[0].Path != "code.md" {
		t.Fatalf("prefix = %+v", got)
	}
}

func TestIndexReplaceThatNoLongerFitsIsDropped(t *testing.T) {
	x := NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 6})
	if !x.Upsert("a.md", "s", "", false, []string{"aaaa"}) {
		t.Fatal("first insert rejected")
	}
	if x.Upsert("a.md", "s2", "", false, []string{strings.Repeat("b", 64)}) {
		t.Fatal("oversized replacement should be rejected")
	}
	if got := x.Query(Query("aaaa")); len(got) != 0 {
		t.Fatalf("stale text still searchable: %+v", got)
	}
	if skipped := x.Skipped(); len(skipped) != 1 || skipped[0] != "a.md" {
		t.Fatalf("Skipped = %v", skipped)
	}
}

func TestIndexSingleFileTruncated(t *testing.T) {
	x := newTestIndex()
	x.Upsert("big.html", "s", "", true, []string{"content"})
	got := x.Query(Query("content"))
	if !got[0].Truncated {
		t.Fatal("truncated flag not returned")
	}
}

func TestIndexTotalCap(t *testing.T) {
	x := NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 16})
	x.Upsert("a.md", "s", "", false, []string{"aaaa"})
	if ok := x.Upsert("b.md", "s", "", false, []string{strings.Repeat("b", 64)}); ok {
		t.Fatal("second document should exceed the cap")
	}
	if _, capped := x.Stats(); !capped {
		t.Fatal("capped not reported")
	}
	if got := x.Skipped(); len(got) != 1 || got[0] != "b.md" {
		t.Fatalf("Skipped = %v", got)
	}
	// Rebuilding a stored document must still work under the cap.
	if ok := x.Upsert("a.md", "s2", "", false, []string{"cccc"}); !ok {
		t.Fatal("rebuild of an existing document was rejected")
	}
}

func TestIndexResultFileLimit(t *testing.T) {
	x := newTestIndex()
	for i := 0; i < 25; i++ {
		x.Upsert(fmt.Sprintf("f%02d.md", i), "s", "", false, []string{"needle"})
	}
	got := x.Query(Query("needle"))
	if len(got) != 20 {
		t.Fatalf("len = %d, want 20", len(got))
	}
}

func TestIndexReplaceAccountsForOldBytes(t *testing.T) {
	// Each document below counts as 5 bytes: len("aaaa")+1 for the separator.
	x := NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 6})
	if ok := x.Upsert("a.md", "sha1", "", false, []string{"aaaa"}); !ok {
		t.Fatal("first upsert rejected")
	}
	// Replacing must discount the old 5 bytes: a naive sum would be 10 > 6.
	if ok := x.Upsert("a.md", "sha2", "", false, []string{"bbbb"}); !ok {
		t.Fatal("second upsert rejected: old bytes not subtracted")
	}
	got := x.Query(Query("bbbb"))
	if len(got) != 1 || got[0].Path != "a.md" {
		t.Fatalf("Query = %+v", got)
	}
}

func TestIndexRemoveReleasesBytes(t *testing.T) {
	// Each document below counts as 5 bytes: len("aaaa")+1 for the separator.
	x := NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 6})
	if ok := x.Upsert("a.md", "sha1", "", false, []string{"aaaa"}); !ok {
		t.Fatal("first upsert rejected")
	}
	x.Remove("a.md")
	// Without the release in removeLocked, total stays at 5 and 5+5 > 6.
	if ok := x.Upsert("b.md", "sha1", "", false, []string{"aaaa"}); !ok {
		t.Fatal("upsert after remove rejected: bytes not released")
	}
	if got := x.Query(Query("aaaa")); len(got) != 1 || got[0].Path != "b.md" {
		t.Fatalf("Query = %+v", got)
	}
}

func TestIndexAccruesTotalBytes(t *testing.T) {
	// Each document below counts as 5 bytes: len("aaaa")+1 for the separator.
	x := NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 9})
	if ok := x.Upsert("a.md", "sha1", "", false, []string{"aaaa"}); !ok {
		t.Fatal("first upsert rejected")
	}
	// 5 + 5 = 10 > 9, so the second must be rejected. The base check alone
	// cannot catch it: only a running total makes the arithmetic bite.
	if ok := x.Upsert("b.md", "sha1", "", false, []string{"bbbb"}); ok {
		t.Fatal("second upsert accepted: running total not charged")
	}
	if _, capped := x.Stats(); !capped {
		t.Fatal("capped not reported")
	}
	if got := x.Skipped(); len(got) != 1 || got[0] != "b.md" {
		t.Fatalf("Skipped = %v", got)
	}
	if got := x.Query(Query("bbbb")); len(got) != 0 {
		t.Fatalf("rejected document still indexed: %+v", got)
	}
}

func TestIndexSnippetLengthCapped(t *testing.T) {
	// Two hits far apart on one line must not widen the window to the whole line.
	// The padding is punctuation so the two "needle" runs stay separate tokens.
	x := newTestIndex()
	line := "needle" + strings.Repeat("-", 600) + "needle"
	x.Upsert("a.md", "s", "", false, []string{line})
	got := x.Query(Query("needle"))
	if len(got) != 1 || len(got[0].Snippets) != 1 {
		t.Fatalf("Query = %+v", got)
	}
	sn := got[0].Snippets[0]
	runes := []rune(sn.Text)
	// 40 + hit(6) + 40, plus at most two ellipses.
	if len(runes) > 2*snippetContext+6+2 {
		t.Fatalf("snippet length = %d runes, want <= %d", len(runes), 2*snippetContext+6+2)
	}
	if len(sn.Ranges) != 1 {
		t.Fatalf("ranges = %v, want only the first hit", sn.Ranges)
	}
	if s := string(runes[sn.Ranges[0][0]:sn.Ranges[0][1]]); s != "needle" {
		t.Fatalf("highlighted = %q", s)
	}
	for _, r := range sn.Ranges {
		if r[0] < 0 || r[1] > len(runes) || r[0] >= r[1] {
			t.Fatalf("range %v out of %d runes", r, len(runes))
		}
	}
}

func TestIndexSnippetLimit(t *testing.T) {
	x := newTestIndex()
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("needle %d", i)
	}
	x.Upsert("a.md", "s", "", false, lines)
	got := x.Query(Query("needle"))
	if len(got[0].Snippets) != 5 {
		t.Fatalf("snippets = %d, want 5", len(got[0].Snippets))
	}
	if got[0].Matches != 10 {
		t.Fatalf("matches = %d, want 10", got[0].Matches)
	}
}

func TestIndexPathBoost(t *testing.T) {
	x := newTestIndex()
	x.Upsert("needle.md", "s", "", false, []string{"needle"})
	x.Upsert("other.md", "s", "", false, []string{"needle"})
	got := x.Query(Query("needle"))
	if len(got) != 2 || got[0].Path != "needle.md" {
		t.Fatalf("Query order = %+v", got)
	}
}

func TestIndexSnippetLocKeepsExtractLine(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"same", "same"})
	got := x.Query(Query("same"))
	if len(got) != 1 || len(got[0].Snippets) != 2 {
		t.Fatalf("snippets = %+v", got)
	}
	if got[0].Snippets[0].Loc.Line != 0 || got[0].Snippets[1].Loc.Line != 1 {
		t.Fatalf("lines = %d %d", got[0].Snippets[0].Loc.Line, got[0].Snippets[1].Loc.Line)
	}
	if got[0].Snippets[0].Loc.Text != "same" || got[0].Snippets[1].Loc.Text != "same" {
		t.Fatalf("text = %#v", got[0].Snippets)
	}
}

func TestIndexSnippetLocSurvivesHitSort(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"needle", "needle needle"})
	got := x.Query(Query("needle"))
	if len(got) != 1 || len(got[0].Snippets) != 2 {
		t.Fatalf("snippets = %+v", got)
	}
	if got[0].Snippets[0].Loc.Line != 1 {
		t.Fatalf("first snippet line = %d, want 1", got[0].Snippets[0].Loc.Line)
	}
	if got[0].Snippets[1].Loc.Line != 0 {
		t.Fatalf("second snippet line = %d, want 0", got[0].Snippets[1].Loc.Line)
	}
}

func TestIndexSnippetLocKeepsFiveLineIndexes(t *testing.T) {
	x := newTestIndex()
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("needle %d", i)
	}
	x.Upsert("a.md", "s", "", false, lines)
	got := x.Query(Query("needle"))
	if len(got[0].Snippets) != 5 || got[0].Matches != 10 {
		t.Fatalf("snippets=%d matches=%d", len(got[0].Snippets), got[0].Matches)
	}
	for i, sn := range got[0].Snippets {
		if sn.Loc.Line != i {
			t.Fatalf("snippet %d line = %d", i, sn.Loc.Line)
		}
	}
}

func TestIndexSnippetLocRangesCoverWholeLine(t *testing.T) {
	x := newTestIndex()
	line := "needle" + strings.Repeat("-", 600) + "needle"
	x.Upsert("a.md", "s", "", false, []string{line})
	got := x.Query(Query("needle"))
	sn := got[0].Snippets[0]
	if len([]rune(sn.Text)) > 2*snippetContext+6+2 {
		t.Fatalf("window grew: %q", sn.Text)
	}
	if len(sn.Ranges) != 1 {
		t.Fatalf("window ranges = %v", sn.Ranges)
	}
	if sn.Loc.Text != line {
		t.Fatalf("loc text = %q", sn.Loc.Text)
	}
	if len(sn.Loc.Ranges) != 2 || sn.Loc.Ranges[0] != [2]int{0, 6} || sn.Loc.Ranges[1] != [2]int{606, 612} {
		t.Fatalf("loc ranges = %v", sn.Loc.Ranges)
	}
	if sn.Loc.Ranges == nil {
		t.Fatal("nil ranges marshal as null")
	}
}

func TestIndexSnippetLocUTF16AndPrefix(t *testing.T) {
	x := newTestIndex()
	x.Upsert("emoji.md", "s", "", false, []string{"😀全文搜索"})
	x.Upsert("code.md", "s", "", false, []string{"preview width"})
	x.Upsert("db.md", "s", "", false, []string{"数据库连接池"})
	emoji := x.Query(Query("搜索"))
	if emoji[0].Snippets[0].Loc.Ranges[0] != [2]int{4, 6} {
		t.Fatalf("emoji ranges = %v", emoji[0].Snippets[0].Loc.Ranges)
	}
	code := x.Query(Query("previ"))
	if code[0].Path != "code.md" || code[0].Snippets[0].Loc.Ranges[0] != [2]int{0, 7} {
		t.Fatalf("prefix = %+v", code)
	}
	db := x.Query(Query("库"))
	if db[0].Path != "db.md" || db[0].Snippets[0].Loc.Ranges[0] != [2]int{2, 3} {
		t.Fatalf("single CJK = %+v", db[0].Snippets[0].Loc)
	}
}

func TestIndexSnippetLocJSONKeepsZero(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"same"})
	got := x.Query(Query("same"))
	raw, err := json.Marshal(got[0].Snippets[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"line":0`)) {
		t.Fatalf("json = %s", raw)
	}
}
