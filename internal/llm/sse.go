package llm

import (
	"bufio"
	"strings"
)

type StreamEvent struct {
	Delta  string
	ErrMsg string
	Done   bool
}

type Upstream struct {
	Events <-chan StreamEvent
	Status int
}

// nextSSE reads one SSE event. Lines may be up to 1 MiB.
// A blank line ends the event. data lines join with "\n".
// "data:" with no text is an empty data line. The event name is kept.
func nextSSE(sc *bufio.Scanner) (event, data string, ok bool) {
	armSSE(sc)
	var dataLines []string
	var eventName string
	saw := false
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if !saw {
				continue
			}
			return eventName, strings.Join(dataLines, "\n"), true
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, found := strings.Cut(line, ":")
		if !found {
			value = ""
		} else if len(value) > 0 && value[0] == ' ' {
			value = value[1:]
		}
		switch field {
		case "data":
			saw = true
			dataLines = append(dataLines, value)
		case "event":
			saw = true
			eventName = value
		}
	}
	if sc.Err() == nil && saw {
		return eventName, strings.Join(dataLines, "\n"), true
	}
	return "", "", false
}

// armSSE raises the scanner limit to 1 MiB. Buffer panics after Scan,
// so later events keep the limit set on the first call.
func armSSE(sc *bufio.Scanner) {
	defer func() {
		recovered := recover()
		if recovered == nil || recovered == "Buffer called after Scan" {
			return
		}
		panic(recovered)
	}()
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
}
