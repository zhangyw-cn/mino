package prerender_test

import (
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/prerender"
)

func TestPreprocessMathFenceNotMath(t *testing.T) {
	src := "```js\nconst x = $foo$\n```"
	out := prerender.PreprocessMath(src)
	if out != src {
		t.Fatalf("fence altered:\n%s", out)
	}
	if strings.Contains(out, "math-inline") || strings.Contains(out, "math-display") {
		t.Fatal("unexpected math wrapper")
	}
}

func TestPreprocessMathAcademicBracket(t *testing.T) {
	src := "See \\[1\\] for details."
	out := prerender.PreprocessMath(src)
	if out != src || strings.Contains(out, "math-display") {
		t.Fatalf("got %q", out)
	}
}

func TestPreprocessMathDisplayBracket(t *testing.T) {
	src := "Before\n\\[\nE = mc^2\n\\]\nAfter"
	out := prerender.PreprocessMath(src)
	if !strings.Contains(out, `<div class="math-display">E = mc^2</div>`) {
		t.Fatalf("got %q", out)
	}
	// Closing delimiter at end of input, with no trailing newline.
	out = prerender.PreprocessMath("\\[\nE = mc^2\n\\]")
	if out != `<div class="math-display">E = mc^2</div>` {
		t.Fatalf("eof block: got %q", out)
	}
}

func TestPreprocessMathAdjacentDisplayBrackets(t *testing.T) {
	src := "\\[\na\n\\]\n\\[\nb\n\\]\n"
	out := prerender.PreprocessMath(src)
	if n := strings.Count(out, `class="math-display"`); n != 2 {
		t.Fatalf("want 2 display blocks, got %d: %q", n, out)
	}
	for _, want := range []string{`<div class="math-display">a</div>`, `<div class="math-display">b</div>`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s in %q", want, out)
		}
	}
	if strings.Contains(out, `\[`) || strings.Contains(out, `\]`) {
		t.Fatalf("delimiters left behind: %q", out)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("trailing newline consumed: %q", out)
	}
}

func TestPreprocessMathIndentedCodeNotMath(t *testing.T) {
	src := "text\n\n    const x = $foo$\n    \\(y\\)\n\nafter\n"
	out := prerender.PreprocessMath(src)
	if out != src {
		t.Fatalf("indented code altered:\n%q", out)
	}
}

func TestPreprocessMathBacktickNotMath(t *testing.T) {
	src := "Use `$x$` and ``$$y$$`` inline."
	out := prerender.PreprocessMath(src)
	if out != src {
		t.Fatalf("inline code altered: %q", out)
	}
}

func TestPreprocessMathInlineEscapes(t *testing.T) {
	out := prerender.PreprocessMath("$a < b$")
	if !strings.Contains(out, `<span class="math-inline">a &lt; b</span>`) {
		t.Fatalf("got %q", out)
	}
	if strings.Contains(out, "a < b") {
		t.Fatal("raw < leaked")
	}
}

func TestPreprocessMathCurrency(t *testing.T) {
	src := "Costs $5 and $10 total."
	out := prerender.PreprocessMath(src)
	if out != src {
		t.Fatalf("got %q", out)
	}
}

func TestPreprocessMathDisplayDollars(t *testing.T) {
	out := prerender.PreprocessMath("$$x_1$$")
	if !strings.Contains(out, `<div class="math-display">`) || !strings.Contains(out, "x&#95;1") {
		t.Fatalf("got %q", out)
	}
}
