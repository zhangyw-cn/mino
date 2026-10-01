package prerender

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	stashPlaceholder = regexp.MustCompile("\x00P\\d+\x00")
	displayDollarRe  = regexp.MustCompile(`(?s)\$\$(.+?)\$\$`)
	displayBracketRe = regexp.MustCompile(`(?s)(^|\n)[ \t]*\\[[ \t]*\r?\n(.*?)\r?\n[ \t]*\\][ \t]*(\r?\n|$)`)
	inlineDollarRe   = regexp.MustCompile(`\$([^\s$](?:[^$\n]*[^\s$])?)\$`)
	inlineParenRe    = regexp.MustCompile(`(?s)\\\((.+?)\\\)`)
	unstashRe        = regexp.MustCompile("\x00P(\\d+)\x00")
)

var htmlEscape = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&#39;",
)

func escapeHTML(text string) string {
	return htmlEscape.Replace(text)
}

func escapeTex(tex string) string {
	s := escapeHTML(tex)
	var b strings.Builder
	b.Grow(len(s) + 16)
	for _, ch := range s {
		switch ch {
		case '_', '*', '`', '[', ']', '\\', '~':
			b.WriteString("&#")
			b.WriteString(strconv.Itoa(int(ch)))
			b.WriteString(";")
		default:
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func isFenceOpen(source string, i int) int {
	if i != 0 && source[i-1] != '\n' {
		return 0
	}
	pos := i
	indent := 0
	for pos < len(source) && indent < 4 && (source[pos] == ' ' || source[pos] == '\t') {
		if source[pos] == '\t' {
			indent += 4
		} else {
			indent++
		}
		pos++
	}
	if indent >= 4 {
		return 0
	}
	if pos >= len(source) {
		return 0
	}
	ch := source[pos]
	if ch != '`' && ch != '~' {
		return 0
	}
	length := 0
	for pos+length < len(source) && source[pos+length] == ch {
		length++
	}
	if length >= 3 {
		return pos - i + length
	}
	return 0
}

func findFenceClose(source string, from int, fenceChar byte, fenceLen int) int {
	i := from
	for i < len(source) {
		if i != from && source[i-1] != '\n' {
			i++
			continue
		}
		pos := i
		indent := 0
		for pos < len(source) && indent < 4 && (source[pos] == ' ' || source[pos] == '\t') {
			if source[pos] == '\t' {
				indent += 4
			} else {
				indent++
			}
			pos++
		}
		if indent >= 4 || pos >= len(source) || source[pos] != fenceChar {
			i++
			continue
		}
		length := 0
		for pos+length < len(source) && source[pos+length] == fenceChar {
			length++
		}
		if length < fenceLen {
			i++
			continue
		}
		end := pos + length
		for end < len(source) && source[end] != '\n' {
			if source[end] != ' ' && source[end] != '\t' {
				end = -1
				break
			}
			end++
		}
		if end == -1 {
			i++
			continue
		}
		if end < len(source) {
			return end + 1
		}
		return end
	}
	return len(source)
}

func lineIndent(source string, from int) int {
	pos := from
	indent := 0
	for pos < len(source) && indent < 4 && (source[pos] == ' ' || source[pos] == '\t') {
		if source[pos] == '\t' {
			indent += 4
		} else {
			indent++
		}
		pos++
	}
	return indent
}

func indentCodeExtent(source string, i int) int {
	if i != 0 && source[i-1] != '\n' {
		return 0
	}
	if lineIndent(source, i) < 4 {
		return 0
	}
	end := i
	for end < len(source) {
		if end > i && source[end-1] != '\n' {
			break
		}
		lineEnd := strings.IndexByte(source[end:], '\n')
		var next int
		if lineEnd == -1 {
			next = len(source)
		} else {
			next = end + lineEnd
		}
		line := source[end:next]
		if strings.TrimSpace(line) == "" {
			if next == len(source) {
				end = next
			} else {
				end = next + 1
			}
			continue
		}
		if lineIndent(source, end) < 4 {
			break
		}
		if next == len(source) {
			end = next
		} else {
			end = next + 1
		}
	}
	return end - i
}

func protectSegments(source string) (text string, stash []string) {
	protect := func(chunk string) string {
		key := "\x00P" + strconv.Itoa(len(stash)) + "\x00"
		stash = append(stash, chunk)
		return key
	}

	var out strings.Builder
	i := 0
	n := len(source)
	for i < n {
		fenceSkip := isFenceOpen(source, i)
		if fenceSkip != 0 {
			pos := i
			for source[pos] == ' ' || source[pos] == '\t' {
				pos++
			}
			fenceChar := source[pos]
			fenceLen := 0
			for source[pos+fenceLen] == fenceChar {
				fenceLen++
			}
			lineEnd := pos + fenceLen
			for lineEnd < n && source[lineEnd] != '\n' {
				lineEnd++
			}
			closeAt := lineEnd
			if lineEnd < n {
				closeAt = findFenceClose(source, lineEnd+1, fenceChar, fenceLen)
			} else {
				closeAt = findFenceClose(source, lineEnd, fenceChar, fenceLen)
			}
			out.WriteString(protect(source[i:closeAt]))
			i = closeAt
			continue
		}

		indentSkip := indentCodeExtent(source, i)
		if indentSkip != 0 {
			out.WriteString(protect(source[i : i+indentSkip]))
			i += indentSkip
			continue
		}

		if source[i] == '`' {
			ticks := 0
			for i+ticks < n && source[i+ticks] == '`' {
				ticks++
			}
			closer := strings.Index(source[i+ticks:], strings.Repeat("`", ticks))
			if closer != -1 {
				closer += i + ticks
				out.WriteString(protect(source[i : closer+ticks]))
				i = closer + ticks
				continue
			}
		}

		out.WriteByte(source[i])
		i++
	}
	return out.String(), stash
}

func wrapMath(tag, cls, match, tex string) string {
	if stashPlaceholder.MatchString(tex) {
		return match
	}
	return "<" + tag + ` class="` + cls + `">` + escapeTex(tex) + "</" + tag + ">"
}

// replaceDisplayBracket wraps \[ … \] blocks whose delimiters sit on their own
// lines. The trailing newline is matched to anchor the closing delimiter but
// left in the output, so adjacent blocks still see their leading newline. Each
// scan restarts on that newline, so the leading ^ alternative cannot match a
// mid-line position.
func replaceDisplayBracket(text string) string {
	var out strings.Builder
	pos := 0
	for pos < len(text) {
		loc := displayBracketRe.FindStringSubmatchIndex(text[pos:])
		if loc == nil {
			break
		}
		matchStart := pos + loc[0]
		lead := text[pos+loc[2] : pos+loc[3]]
		tex := text[pos+loc[4] : pos+loc[5]]
		trailStart := pos + loc[6]

		out.WriteString(text[pos:matchStart])
		if stashPlaceholder.MatchString(tex) {
			out.WriteString(text[matchStart:trailStart])
		} else {
			out.WriteString(lead)
			out.WriteString(`<div class="math-display">`)
			out.WriteString(escapeTex(tex))
			out.WriteString("</div>")
		}
		pos = trailStart
	}
	out.WriteString(text[pos:])
	return out.String()
}

func replaceMath(text string) string {
	text = displayDollarRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := displayDollarRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		return wrapMath("div", "math-display", match, sub[1])
	})
	text = replaceDisplayBracket(text)
	text = inlineDollarRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := inlineDollarRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		return wrapMath("span", "math-inline", match, sub[1])
	})
	text = inlineParenRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := inlineParenRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		return wrapMath("span", "math-inline", match, sub[1])
	})
	return text
}

// PreprocessMath wraps TeX delimiters in HTML and escapes content for safe Markdown parsing.
func PreprocessMath(source string) string {
	text, stash := protectSegments(source)
	text = replaceMath(text)
	return unstashRe.ReplaceAllStringFunc(text, func(ph string) string {
		sub := unstashRe.FindStringSubmatch(ph)
		if len(sub) < 2 {
			return ph
		}
		idx, err := strconv.Atoi(sub[1])
		if err != nil || idx < 0 || idx >= len(stash) {
			return ph
		}
		return stash[idx]
	})
}
