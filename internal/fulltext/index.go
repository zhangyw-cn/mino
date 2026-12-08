package fulltext

import (
	"context"
	"sort"
	"strings"
	"sync"
	"unicode"
)

const (
	maxResultFiles    = 20
	maxResultSnippets = 5
	snippetContext    = 40
)

// Limits bounds one document and the whole index.
type Limits struct {
	MaxFileBytes  int64
	MaxTotalBytes int64
}

// Entry is the freshness fingerprint of a stored document.
type Entry struct {
	SHA       string
	Renderer  string
	Truncated bool
}

// LineLoc identifies one extracted visible line and the hit ranges on that
// whole line. Ranges are UTF-16 code units into Text.
type LineLoc struct {
	Line   int      `json:"line"`
	Text   string   `json:"text"`
	Ranges [][2]int `json:"ranges"`
}

// Snippet is one highlighted line of context. Ranges are UTF-16 code-unit
// offsets into Text, so the browser can slice it directly.
type Snippet struct {
	Text   string   `json:"text"`
	Ranges [][2]int `json:"ranges"`
	Loc    LineLoc  `json:"loc"`
}

// FileResult is one file's worth of matches.
type FileResult struct {
	Path      string    `json:"path"`
	Matches   int       `json:"matches"`
	Truncated bool      `json:"truncated"`
	Snippets  []Snippet `json:"snippets"`
}

type doc struct {
	rel       string
	sha       string
	renderer  string
	truncated bool
	lines     []string
	terms     []string // distinct terms, kept so a removal can drop its postings
	bytes     int
}

type posting struct {
	doc   int32
	count int32
}

// span is a matched rune range inside one line.
type span struct {
	Start int
	End   int
}

// Index holds every document and the inverted table, all in memory.
type Index struct {
	mu      sync.RWMutex
	docs    []*doc
	byRel   map[string]int32
	inv     map[string][]posting
	total   int64
	skipped map[string]struct{}
	limits  Limits
}

func NewIndex(limits Limits) *Index {
	return &Index{
		byRel:   make(map[string]int32),
		inv:     make(map[string][]posting),
		skipped: make(map[string]struct{}),
		limits:  limits,
	}
}

func (x *Index) SetLimits(l Limits) {
	x.mu.Lock()
	x.limits = l
	x.mu.Unlock()
}

// Upsert stores a document. It returns false when the document would push the
// index past MaxTotalBytes; the path is then remembered in Skipped.
func (x *Index) Upsert(rel, sha, renderer string, truncated bool, lines []string) bool {
	terms := make(map[string]int32)
	nbytes := 0
	for _, line := range lines {
		// The +1 accounts for the line separator.
		nbytes += len(line) + 1
		for term, count := range CountTerms(line) {
			terms[term] += count
		}
	}

	x.mu.Lock()
	defer x.mu.Unlock()

	var old *doc
	if id, ok := x.byRel[rel]; ok {
		old = x.docs[id]
	}
	base := x.total
	if old != nil {
		base -= int64(old.bytes)
	}
	if base+int64(nbytes) > x.limits.MaxTotalBytes {
		// A replacement that no longer fits is dropped. Keeping the previous
		// text would keep stale content searchable after the cap was lowered.
		if old != nil {
			x.removeLocked(rel)
		}
		x.skipped[rel] = struct{}{}
		return false
	}

	if old != nil {
		x.removeLocked(rel)
	}
	uniq := make([]string, 0, len(terms))
	for term := range terms {
		uniq = append(uniq, term)
	}
	d := &doc{
		rel: rel, sha: sha, renderer: renderer, truncated: truncated,
		lines: lines, terms: uniq, bytes: nbytes,
	}
	id := int32(len(x.docs))
	x.docs = append(x.docs, d)
	x.byRel[rel] = id
	x.total += int64(nbytes)
	delete(x.skipped, rel)
	for term, count := range terms {
		x.inv[term] = append(x.inv[term], posting{doc: id, count: count})
	}
	return true
}

func (x *Index) Remove(rel string) {
	x.mu.Lock()
	x.removeLocked(rel)
	delete(x.skipped, rel)
	x.mu.Unlock()
}

func (x *Index) removeLocked(rel string) {
	id, ok := x.byRel[rel]
	if !ok {
		return
	}
	d := x.docs[id]
	delete(x.byRel, rel)
	x.docs[id] = nil
	if d == nil {
		return
	}
	for _, term := range d.terms {
		list := x.inv[term]
		kept := list[:0]
		for _, p := range list {
			if p.doc != id {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 {
			delete(x.inv, term)
		} else {
			x.inv[term] = kept
		}
	}
	x.total -= int64(d.bytes)
}

func (x *Index) Entry(rel string) (Entry, bool) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	id, ok := x.byRel[rel]
	if !ok {
		return Entry{}, false
	}
	d := x.docs[id]
	if d == nil {
		return Entry{}, false
	}
	return Entry{SHA: d.sha, Renderer: d.renderer, Truncated: d.truncated}, true
}

// Stats reports the indexed document count and whether the total byte cap is
// currently holding anything back. Capped is derived from the skipped set, not
// sticky: raising the cap and re-indexing the rejects clears it again.
func (x *Index) Stats() (int, bool) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.byRel), len(x.skipped) > 0
}

// Truncated lists documents stored from a capped source, so a larger file
// limit can rebuild them.
func (x *Index) Truncated() []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := make([]string, 0)
	for rel, id := range x.byRel {
		d := x.docs[id]
		if d != nil && d.truncated {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

func (x *Index) Skipped() []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := make([]string, 0, len(x.skipped))
	for rel := range x.skipped {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

const (
	maxScanDocs     = 80
	maxPrefixExpand = 48
	maxQueryRunes   = 200
)

// Query returns the matching files, best first. Every group must be satisfied
// on the same line of the document.
func (x *Index) Query(groups [][]string) []FileResult {
	return x.query(context.Background(), groups)
}

// query is Query with cancellation between documents. A cancelled context
// returns whatever has been scored so far.
func (x *Index) query(ctx context.Context, groups [][]string) []FileResult {
	if len(groups) == 0 {
		return nil
	}
	x.mu.RLock()
	defer x.mu.RUnlock()

	queryTerms := make(map[string]struct{})
	docScore := make(map[int32]int32)
	var candidates map[int32]struct{}
	for _, group := range groups {
		list := x.postingsFor(group)
		if len(list) == 0 {
			return nil
		}
		for _, term := range group {
			queryTerms[term] = struct{}{}
		}
		set := make(map[int32]struct{}, len(list))
		for _, p := range list {
			set[p.doc] = struct{}{}
			docScore[p.doc] += p.count
		}
		if candidates == nil {
			candidates = set
			continue
		}
		for id := range candidates {
			if _, ok := set[id]; !ok {
				delete(candidates, id)
			}
		}
		if len(candidates) == 0 {
			return nil
		}
	}

	ids := make([]int32, 0, len(candidates))
	for id := range candidates {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if docScore[ids[i]] != docScore[ids[j]] {
			return docScore[ids[i]] > docScore[ids[j]]
		}
		return ids[i] < ids[j]
	})
	if len(ids) > maxScanDocs {
		ids = ids[:maxScanDocs]
	}

	type scored struct {
		res   FileResult
		score int
	}
	type lineHit struct {
		snippet Snippet
		count   int
	}

	out := make([]scored, 0, len(ids))
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		d := x.docs[id]
		if d == nil {
			continue
		}
		matched, occurrences := 0, 0
		hits := make([]lineHit, 0, 8)
		for lineIndex, line := range d.lines {
			spans, ok := matchLine(line, groups)
			if !ok {
				continue
			}
			matched++
			occurrences += len(spans)
			snippet := buildSnippet(line, spans)
			snippet.Loc = LineLoc{Line: lineIndex, Text: line, Ranges: utf16Spans(line, spans)}
			hits = append(hits, lineHit{snippet: snippet, count: len(spans)})
		}
		if matched == 0 {
			continue
		}
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].count > hits[j].count })
		snippets := make([]Snippet, 0, maxResultSnippets)
		for i := 0; i < len(hits) && i < maxResultSnippets; i++ {
			snippets = append(snippets, hits[i].snippet)
		}
		score := matched*3 + occurrences
		if pathMatches(d.rel, queryTerms) {
			score += 5
		}
		out = append(out, scored{
			res: FileResult{
				Path:      d.rel,
				Matches:   matched,
				Truncated: d.truncated,
				Snippets:  snippets,
			},
			score: score,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].res.Path < out[j].res.Path
	})
	if len(out) > maxResultFiles {
		out = out[:maxResultFiles]
	}
	results := make([]FileResult, len(out))
	for i, s := range out {
		results[i] = s.res
	}
	return results
}

// postingsFor resolves one query group to the documents that could contain
// it. A single CJK character matches every bigram that contains it. A single
// Latin term of two or more characters also matches indexed terms it prefixes,
// capped so a very short stem cannot pull in the whole vocabulary.
func (x *Index) postingsFor(group []string) []posting {
	if len(group) == 1 && singleCJK(group[0]) {
		return x.postingsContaining(group[0])
	}
	if len(group) == 1 && latinStem(group[0]) {
		return x.postingsPrefixed(group[0])
	}
	if len(group) == 0 {
		return nil
	}
	// A phrase is the intersection of its terms; the caller intersects groups.
	// Returning only the first term's postings would drop the rest of the
	// phrase from the candidate filter, so fold them here.
	var acc map[int32]int32
	for _, term := range group {
		list := x.inv[term]
		if len(list) == 0 {
			return nil
		}
		if acc == nil {
			acc = make(map[int32]int32, len(list))
			for _, p := range list {
				acc[p.doc] = p.count
			}
			continue
		}
		next := make(map[int32]int32, len(acc))
		for _, p := range list {
			if c, ok := acc[p.doc]; ok {
				next[p.doc] = c + p.count
			}
		}
		if len(next) == 0 {
			return nil
		}
		acc = next
	}
	out := make([]posting, 0, len(acc))
	for id, count := range acc {
		out = append(out, posting{doc: id, count: count})
	}
	return out
}

func (x *Index) postingsContaining(ch string) []posting {
	acc := make(map[int32]int32)
	runeCh := []rune(ch)
	if len(runeCh) != 1 {
		return x.inv[ch]
	}
	want := runeCh[0]
	for term, list := range x.inv {
		rs := []rune(term)
		hit := false
		for _, r := range rs {
			if r == want {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		for _, p := range list {
			acc[p.doc] += p.count
		}
	}
	out := make([]posting, 0, len(acc))
	for id, count := range acc {
		out = append(out, posting{doc: id, count: count})
	}
	return out
}

func (x *Index) postingsPrefixed(stem string) []posting {
	var keys []string
	for term := range x.inv {
		if strings.HasPrefix(term, stem) {
			keys = append(keys, term)
		}
	}
	if len(keys) > maxPrefixExpand {
		if _, ok := x.inv[stem]; ok {
			return x.inv[stem]
		}
		sort.Slice(keys, func(i, j int) bool {
			if len(keys[i]) != len(keys[j]) {
				return len(keys[i]) < len(keys[j])
			}
			return keys[i] < keys[j]
		})
		keys = keys[:maxPrefixExpand]
	}
	acc := make(map[int32]int32)
	for _, term := range keys {
		for _, p := range x.inv[term] {
			acc[p.doc] += p.count
		}
	}
	out := make([]posting, 0, len(acc))
	for id, count := range acc {
		out = append(out, posting{doc: id, count: count})
	}
	return out
}

func singleCJK(term string) bool {
	rs := []rune(term)
	return len(rs) == 1 && isCJK(rs[0])
}

func latinStem(term string) bool {
	rs := []rune(term)
	if len(rs) < 2 {
		return false
	}
	for _, r := range rs {
		if isCJK(r) || (!unicode.IsLetter(r) && !unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

func pathMatches(rel string, terms map[string]struct{}) bool {
	for _, tok := range Scan(rel) {
		if _, ok := terms[tok.Term]; ok {
			return true
		}
	}
	return false
}

// matchLine reports whether every group appears in the line and returns the
// merged matched ranges. Ordering applies within a group (a phrase must match
// consecutively); groups are independent and may appear in any order.
func matchLine(line string, groups [][]string) ([]span, bool) {
	toks := Scan(line)
	if len(toks) == 0 {
		return nil, false
	}
	terms := make([]string, len(toks))
	for i, tok := range toks {
		terms[i] = tok.Term
	}
	spans := make([]span, 0, 4)
	for _, group := range groups {
		if len(group) == 0 {
			continue
		}
		if len(group) == 1 && singleCJK(group[0]) {
			found := matchRune(line, []rune(group[0])[0])
			if len(found) == 0 {
				return nil, false
			}
			spans = append(spans, found...)
			continue
		}
		prefix := len(group) == 1 && latinStem(group[0])
		found := false
		for i := 0; i+len(group) <= len(toks); i++ {
			ok := true
			for k, want := range group {
				got := terms[i+k]
				if got == want {
					continue
				}
				if prefix && k == 0 && strings.HasPrefix(got, want) {
					continue
				}
				ok = false
				break
			}
			if ok {
				found = true
				spans = append(spans, span{Start: toks[i].Start, End: toks[i+len(group)-1].End})
			}
		}
		if !found {
			return nil, false
		}
	}
	return mergeSpans(spans), true
}

func matchRune(line string, ch rune) []span {
	var spans []span
	for i, r := range []rune(line) {
		if r == ch {
			spans = append(spans, span{Start: i, End: i + 1})
		}
	}
	return spans
}

func mergeSpans(spans []span) []span {
	if len(spans) <= 1 {
		return spans
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].Start != spans[j].Start {
			return spans[i].Start < spans[j].Start
		}
		return spans[i].End < spans[j].End
	})
	out := spans[:1]
	for _, s := range spans[1:] {
		last := &out[len(out)-1]
		if s.Start <= last.End {
			if s.End > last.End {
				last.End = s.End
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// buildSnippet cuts a window around the first matched span and converts the
// offsets to UTF-16 code units. The window is anchored on spans[0] only, so
// text is at most 2*snippetContext runes plus the hit itself and the two
// ellipses, even when the same line holds hits far apart. Spans outside the
// window are dropped; the ones straddling an edge are clipped so no range can
// point outside Text.
func buildSnippet(line string, spans []span) Snippet {
	if len(spans) == 0 {
		return Snippet{}
	}
	runes := []rune(line)
	ws := spans[0].Start - snippetContext
	if ws < 0 {
		ws = 0
	}
	we := spans[0].End + snippetContext
	if we > len(runes) {
		we = len(runes)
	}
	head := ws > 0
	tail := we < len(runes)

	out := make([]rune, 0, we-ws+2)
	if head {
		out = append(out, '…')
	}
	out = append(out, runes[ws:we]...)
	if tail {
		out = append(out, '…')
	}
	prefix := 0
	if head {
		prefix = 1
	}

	offsets := make([]int, len(out)+1)
	for i, r := range out {
		if r > 0xFFFF {
			offsets[i+1] = offsets[i] + 2
		} else {
			offsets[i+1] = offsets[i] + 1
		}
	}

	ranges := make([][2]int, 0, len(spans))
	for _, s := range spans {
		// Clip the span to the window; drop it entirely if it falls outside.
		start := s.Start
		if start < ws {
			start = ws
		}
		end := s.End
		if end > we {
			end = we
		}
		if end <= start {
			continue
		}
		ranges = append(ranges, [2]int{offsets[start-ws+prefix], offsets[end-ws+prefix]})
	}
	return Snippet{Text: string(out), Ranges: ranges}
}

// utf16Spans converts rune spans into UTF-16 code-unit spans on the whole line.
// A rune above U+FFFF takes two units. The result is never nil.
func utf16Spans(line string, spans []span) [][2]int {
	runes := []rune(line)
	offsets := make([]int, len(runes)+1)
	for i, r := range runes {
		step := 1
		if r > 0xFFFF {
			step = 2
		}
		offsets[i+1] = offsets[i] + step
	}
	out := make([][2]int, 0, len(spans))
	for _, s := range spans {
		if s.Start < 0 || s.End > len(runes) || s.End <= s.Start {
			continue
		}
		out = append(out, [2]int{offsets[s.Start], offsets[s.End]})
	}
	return out
}
