// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package subtitle

import (
	"strconv"
	"strings"
	"time"
)

// blocks splits text into blank-line separated blocks, with each block's lines
// trimmed of carriage returns.
func blocks(text string) [][]string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var out [][]string
	var cur []string
	for _, ln := range strings.Split(text, "\n") {
		if strings.TrimSpace(ln) == "" {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, ln)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// parseSRT reads SubRip blocks: an optional index line, a timing line with
// "-->", then the text lines.
func parseSRT(text string) []Cue {
	var cues []Cue
	for _, blk := range blocks(text) {
		timing := -1
		for i, ln := range blk {
			if strings.Contains(ln, "-->") {
				timing = i
				break
			}
		}
		if timing < 0 {
			continue
		}
		start, end, ok := parseTiming(blk[timing])
		if !ok {
			continue
		}
		lines := cleanLines(stripTags(blk[timing+1:]))
		if len(lines) == 0 {
			continue
		}
		cues = append(cues, Cue{Start: start, End: end, Lines: lines})
	}
	return cues
}

// parseVTT reads WebVTT blocks, skipping NOTE, STYLE and REGION sections and
// the optional cue identifier line before a timing line.
func parseVTT(text string) []Cue {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	trimmed := strings.TrimLeft(text, " \t\n")
	if strings.HasPrefix(strings.ToUpper(trimmed), "WEBVTT") {
		// The header line and its metadata end at the first blank line.
		if j := strings.Index(trimmed, "\n\n"); j >= 0 {
			text = trimmed[j+2:]
		} else {
			return nil
		}
	}
	var cues []Cue
	for _, blk := range blocks(text) {
		if len(blk) == 0 {
			continue
		}
		head := strings.ToUpper(strings.TrimSpace(blk[0]))
		if strings.HasPrefix(head, "NOTE") || strings.HasPrefix(head, "STYLE") || strings.HasPrefix(head, "REGION") {
			continue
		}
		timing := -1
		for i, ln := range blk {
			if strings.Contains(ln, "-->") {
				timing = i
				break
			}
		}
		if timing < 0 {
			continue
		}
		start, end, ok := parseTiming(blk[timing])
		if !ok {
			continue
		}
		lines := cleanLines(stripTags(decodeEntities(blk[timing+1:])))
		if len(lines) == 0 {
			continue
		}
		cues = append(cues, Cue{Start: start, End: end, Lines: lines})
	}
	return cues
}

// parseASS reads the [Events] section of an ASS/SSA script: the Format line
// names the fields, each Dialogue line fills them, and Text is the last field
// so commas inside it stay.
func parseASS(text string) []Cue {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	inEvents := false
	fields := []string{"layer", "start", "end", "style", "name", "marginl", "marginr", "marginv", "effect", "text"}
	var cues []Cue
	for _, raw := range strings.Split(text, "\n") {
		ln := strings.TrimSpace(raw)
		if strings.HasPrefix(ln, "[") && strings.HasSuffix(ln, "]") {
			inEvents = strings.EqualFold(ln, "[Events]")
			continue
		}
		if !inEvents {
			continue
		}
		lower := strings.ToLower(ln)
		switch {
		case strings.HasPrefix(lower, "format:"):
			var names []string
			for _, f := range strings.Split(ln[len("format:"):], ",") {
				names = append(names, strings.ToLower(strings.TrimSpace(f)))
			}
			if len(names) > 0 {
				fields = names
			}
		case strings.HasPrefix(lower, "dialogue:"):
			payload := ln[len("dialogue:"):]
			parts := strings.SplitN(payload, ",", len(fields))
			if len(parts) < len(fields) {
				continue
			}
			si, ei, ti := fieldIndex(fields, "start"), fieldIndex(fields, "end"), fieldIndex(fields, "text")
			if si < 0 || ei < 0 || ti < 0 {
				continue
			}
			start, ok1 := parseASSTime(strings.TrimSpace(parts[si]))
			end, ok2 := parseASSTime(strings.TrimSpace(parts[ei]))
			if !ok1 || !ok2 {
				continue
			}
			body := parts[ti]
			body = stripASSOverrides(body)
			body = strings.ReplaceAll(body, `\N`, "\n")
			body = strings.ReplaceAll(body, `\n`, "\n")
			body = strings.ReplaceAll(body, `\h`, " ")
			lines := cleanLines(strings.Split(body, "\n"))
			if len(lines) == 0 {
				continue
			}
			cues = append(cues, Cue{Start: start, End: end, Lines: lines})
		}
	}
	return cues
}

func fieldIndex(fields []string, name string) int {
	for i, f := range fields {
		if f == name {
			return i
		}
	}
	return -1
}

// parseTiming reads the two timestamps around "-->". Extra tokens after the
// end time (VTT cue settings, SRT coordinates) are ignored.
func parseTiming(line string) (start, end time.Duration, ok bool) {
	parts := strings.SplitN(line, "-->", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	left := strings.TrimSpace(parts[0])
	rightFields := strings.Fields(parts[1])
	if len(rightFields) == 0 {
		return 0, 0, false
	}
	start, ok = parseClock(left)
	if !ok {
		return 0, 0, false
	}
	end, ok = parseClock(rightFields[0])
	if !ok || end <= start {
		return 0, 0, false
	}
	return start, end, true
}

// parseClock parses hh:mm:ss,mmm, hh:mm:ss.mmm, mm:ss.mmm and their
// comma-decimal variants.
func parseClock(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	s = strings.Replace(s, ",", ".", 1)
	if s == "" {
		return 0, false
	}
	main, frac, hasFrac := strings.Cut(s, ".")
	parts := strings.Split(main, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return 0, false
		}
		nums[i] = n
	}
	var h, m, sec int
	if len(nums) == 3 {
		h, m, sec = nums[0], nums[1], nums[2]
	} else {
		m, sec = nums[0], nums[1]
	}
	if sec >= 60 || m >= 60 {
		return 0, false
	}
	d := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
	if hasFrac {
		frac = strings.TrimSpace(frac)
		if frac == "" || len(frac) > 9 {
			return 0, false
		}
		for _, c := range frac {
			if c < '0' || c > '9' {
				return 0, false
			}
		}
		// Normalise to nanoseconds: ".5" is half a second, ".050" is 50 ms.
		ns, err := strconv.Atoi(frac)
		if err != nil {
			return 0, false
		}
		for i := len(frac); i < 9; i++ {
			ns *= 10
		}
		d += time.Duration(ns)
	}
	return d, true
}

// parseASSTime parses h:mm:ss.cc (centiseconds) or h:mm:ss.mmm.
func parseASSTime(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	s = strings.Replace(s, ",", ".", 1)
	main, frac, hasFrac := strings.Cut(s, ".")
	parts := strings.Split(main, ":")
	if len(parts) != 3 {
		return 0, false
	}
	nums := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return 0, false
		}
		nums[i] = n
	}
	if nums[1] >= 60 || nums[2] >= 60 {
		return 0, false
	}
	d := time.Duration(nums[0])*time.Hour + time.Duration(nums[1])*time.Minute + time.Duration(nums[2])*time.Second
	if hasFrac && frac != "" {
		for _, c := range frac {
			if c < '0' || c > '9' {
				return 0, false
			}
		}
		if len(frac) <= 2 {
			// ASS counts centiseconds: ".05" is 50 ms.
			ns, err := strconv.Atoi(frac)
			if err != nil {
				return 0, false
			}
			for i := len(frac); i < 2; i++ {
				ns *= 10
			}
			d += time.Duration(ns) * 10 * time.Millisecond
		} else {
			ns, err := strconv.Atoi(frac[:3])
			if err != nil {
				return 0, false
			}
			d += time.Duration(ns) * time.Millisecond
		}
	}
	return d, true
}

// stripTags removes the simple markup SRT and VTT put around words (<i>,
// <font ...>, <c.cls>, <v Speaker>, <00:00:01.000>) and the ASS override
// blocks {\an8} that some SubRip files carry, leaving the text between.
func stripTags(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		out = append(out, stripOneLine(ln))
	}
	return out
}

func stripOneLine(ln string) string {
	var sb strings.Builder
	depthAngle, depthBrace := 0, 0
	for _, r := range ln {
		switch r {
		case '<':
			depthAngle++
			continue
		case '>':
			if depthAngle > 0 {
				depthAngle--
				continue
			}
		case '{':
			depthBrace++
			continue
		case '}':
			if depthBrace > 0 {
				depthBrace--
				continue
			}
		}
		if depthAngle == 0 && depthBrace == 0 {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// stripASSOverrides removes {\...} override blocks from ASS dialogue text.
func stripASSOverrides(s string) string {
	if !strings.ContainsRune(s, '{') {
		return s
	}
	var sb strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				sb.WriteRune(r)
			}
		}
	}
	return sb.String()
}

// decodeEntities replaces the handful of HTML entities VTT and SRT text uses.
func decodeEntities(lines []string) []string {
	out := make([]string, len(lines))
	for i, ln := range lines {
		ln = strings.ReplaceAll(ln, "&amp;", "&")
		ln = strings.ReplaceAll(ln, "&lt;", "<")
		ln = strings.ReplaceAll(ln, "&gt;", ">")
		ln = strings.ReplaceAll(ln, "&nbsp;", " ")
		ln = strings.ReplaceAll(ln, "&quot;", `"`)
		ln = strings.ReplaceAll(ln, "&#39;", "'")
		out[i] = ln
	}
	return out
}
