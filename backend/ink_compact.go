package main

import (
	"strconv"
	"strings"
)

const (
	inkSimplifyEpsMm       = 0.03
	inkFillEpsMm           = 0.1
	inkCompactTriggerBytes = 100_000
	inkCompactTargetBytes  = 180_000
)

func inkDashOK(dash string) bool {
	dash = strings.TrimSpace(dash)
	if dash == "" || len(dash) > 16 {
		return false
	}
	parts := strings.Fields(dash)
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || n <= 0 || n > 8 {
			return false
		}
	}
	return true
}

func simplifyInkPts(pts [][2]float64, eps float64) [][2]float64 {
	n := len(pts)
	if n <= 2 || eps <= 0 {
		out := make([][2]float64, n)
		copy(out, pts)
		return out
	}
	minStep := eps * 0.8
	minSq := minStep * minStep
	filtered := make([][2]float64, 0, n)
	filtered = append(filtered, pts[0])
	last := pts[0]
	for i := 1; i < n-1; i++ {
		dx := pts[i][0] - last[0]
		dy := pts[i][1] - last[1]
		if dx*dx+dy*dy >= minSq {
			filtered = append(filtered, pts[i])
			last = pts[i]
		}
	}
	filtered = append(filtered, pts[n-1])
	m := len(filtered)
	if m <= 2 {
		return filtered
	}
	keep := make([]bool, m)
	keep[0] = true
	keep[m-1] = true
	epsSq := eps * eps
	type seg struct{ lo, hi int }
	stack := make([]seg, 1, 64)
	stack[0] = seg{0, m - 1}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		lo, hi := top.lo, top.hi
		if hi-lo <= 1 {
			continue
		}
		ax, ay := filtered[lo][0], filtered[lo][1]
		bx, by := filtered[hi][0], filtered[hi][1]
		dx, dy := bx-ax, by-ay
		lenSq := dx*dx + dy*dy
		bestIdx := -1
		bestDistSq := -1.0
		for i := lo + 1; i < hi; i++ {
			px, py := filtered[i][0], filtered[i][1]
			var dSq float64
			if lenSq <= 1e-12 {
				ex, ey := px-ax, py-ay
				dSq = ex*ex + ey*ey
			} else {
				t := ((px-ax)*dx + (py-ay)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				ex := px - (ax + t*dx)
				ey := py - (ay + t*dy)
				dSq = ex*ex + ey*ey
			}
			if dSq > bestDistSq {
				bestDistSq = dSq
				bestIdx = i
			}
		}
		if bestIdx >= 0 && bestDistSq > epsSq {
			keep[bestIdx] = true
			stack = append(stack, seg{lo, bestIdx}, seg{bestIdx, hi})
		}
	}
	out := make([][2]float64, 0, m)
	for i := 0; i < m; i++ {
		if keep[i] {
			out = append(out, filtered[i])
		}
	}
	return out
}

func fmtInkNum(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	if strings.ContainsRune(s, '.') {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

func writeCompactPathD(b *strings.Builder, pts [][2]float64) {
	for i, pt := range pts {
		if i == 0 {
			b.WriteByte('M')
		} else {
			b.WriteByte('L')
		}
		b.WriteString(fmtInkNum(pt[0]))
		b.WriteByte(' ')
		b.WriteString(fmtInkNum(pt[1]))
	}
}

func compactInkSVG(raw string) string {
	if !homeworkInkHasPaths(raw) {
		return raw
	}
	out := compactInkSVGWithEps(raw, inkSimplifyEpsMm)
	if len(out) > inkCompactTargetBytes {
		second := compactInkSVGWithEps(out, 0.25)
		if homeworkInkHasPaths(second) && len(second) < len(out) {
			out = second
		}
	}
	if !homeworkInkHasPaths(out) {
		return raw
	}
	return out
}

func findNextPathTag(s string, from int) (int, int) {
	n := len(s)
	i := from
	for i < n {
		at := strings.IndexByte(s[i:], '<')
		if at < 0 {
			return -1, -1
		}
		pos := i + at
		if pos+5 < n &&
			(s[pos+1] == 'p' || s[pos+1] == 'P') &&
			(s[pos+2] == 'a' || s[pos+2] == 'A') &&
			(s[pos+3] == 't' || s[pos+3] == 'T') &&
			(s[pos+4] == 'h' || s[pos+4] == 'H') {
			next := s[pos+5]
			if next == ' ' || next == '\t' || next == '\n' || next == '\r' || next == '/' || next == '>' {
				end := findTagClose(s, pos+5)
				if end < 0 {
					return -1, -1
				}
				return pos, end
			}
		}
		i = pos + 1
	}
	return -1, -1
}

func findTagClose(s string, from int) int {
	var quote byte
	for i := from; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i
		}
	}
	return -1
}

type parsedPathTag struct {
	dStart        int
	dEnd          int
	fill          string
	fillOpacity   string
	stroke        string
	strokeWidth   string
	strokeOpacity string
	strokeDash    string
	theme         string
	strokeID      string
	region        string
	filter        string
}

func scanPathAttrs(s string, from, to int) parsedPathTag {
	out := parsedPathTag{dStart: -1, dEnd: -1}
	i := from
	for i < to {
		for i < to && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '/') {
			i++
		}
		if i >= to {
			break
		}
		nameStart := i
		for i < to && s[i] != '=' && s[i] != ' ' && s[i] != '\t' && s[i] != '\n' && s[i] != '\r' && s[i] != '/' && s[i] != '>' {
			i++
		}
		name := s[nameStart:i]
		for i < to && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		if i >= to || s[i] != '=' {
			continue
		}
		i++
		for i < to && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		if i >= to || (s[i] != '"' && s[i] != '\'') {
			continue
		}
		q := s[i]
		i++
		valStart := i
		for i < to && s[i] != q {
			i++
		}
		valEnd := i
		if i < to {
			i++
		}
		switch name {
		case "d":
			out.dStart = valStart
			out.dEnd = valEnd
		case "fill":
			out.fill = s[valStart:valEnd]
		case "fill-opacity":
			out.fillOpacity = s[valStart:valEnd]
		case "stroke":
			out.stroke = s[valStart:valEnd]
		case "stroke-width":
			out.strokeWidth = s[valStart:valEnd]
		case "stroke-opacity":
			out.strokeOpacity = s[valStart:valEnd]
		case "stroke-dasharray":
			out.strokeDash = s[valStart:valEnd]
		case "data-theme":
			out.theme = s[valStart:valEnd]
		case "data-stroke":
			out.strokeID = s[valStart:valEnd]
		case "data-region":
			out.region = s[valStart:valEnd]
		case "filter":
			out.filter = s[valStart:valEnd]
		}
	}
	return out
}

func isSimplePolylineD(s string, from, to int) bool {
	if from < 0 || to <= from {
		return false
	}
	for i := from; i < to; i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			if c != 'M' && c != 'L' {
				return false
			}
		}
	}
	return true
}

func isSimpleFillD(s string, from, to int) bool {
	if from < 0 || to <= from {
		return false
	}
	moves := 0
	closed := false
	for i := from; i < to; i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ',' {
			continue
		}
		if closed {
			return false
		}
		switch {
		case c == 'M':
			if moves > 0 {
				return false
			}
			moves++
		case c == 'Z' || c == 'z':
			closed = true
		case c == 'L':
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			return false
		case moves == 0:
			return false
		}
	}
	return moves == 1
}

func isHexInkColor(v string) bool {
	if len(v) != 4 && len(v) != 7 || v[0] != '#' {
		return false
	}
	for i := 1; i < len(v); i++ {
		c := v[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

func writeCompactFill(b *strings.Builder, pts [][2]float64, attrs parsedPathTag) {
	b.WriteString(`<path d="`)
	writeCompactPathD(b, pts)
	b.WriteString(`Z" fill="`)
	b.WriteString(attrs.fill)
	if op, err := strconv.ParseFloat(attrs.fillOpacity, 64); err == nil && op < 1 {
		if op < 0.01 {
			op = 0.01
		}
		b.WriteString(`" fill-opacity="`)
		b.WriteString(fmtInkNum(op))
	}
	b.WriteString(`" stroke="none"`)
	if attrs.theme == "dark" || attrs.theme == "light" {
		b.WriteString(` data-theme="`)
		b.WriteString(attrs.theme)
		b.WriteByte('"')
	}
	if attrs.region != "" {
		b.WriteString(` data-region="`)
		b.WriteString(attrs.region)
		b.WriteByte('"')
	}
	if attrs.strokeID != "" {
		b.WriteString(` data-stroke="`)
		b.WriteString(attrs.strokeID)
		b.WriteByte('"')
	}
	b.WriteString(`/>`)
}

func parseInkCoords(s string, from, to int) [][2]float64 {
	pts := make([][2]float64, 0, 32)
	i := from
	expectX := true
	var x float64
	for i < to {
		c := s[i]
		if c == '-' || c == '.' || (c >= '0' && c <= '9') {
			num, next := readFloatInline(s, i, to)
			i = next
			if expectX {
				x = num
				expectX = false
			} else {
				pts = append(pts, [2]float64{x, num})
				expectX = true
			}
		} else {
			i++
		}
	}
	return pts
}

func readFloatInline(s string, start, end int) (float64, int) {
	i := start
	sign := 1.0
	if i < end && s[i] == '-' {
		sign = -1.0
		i++
	}
	whole := 0.0
	frac := 0.0
	div := 1.0
	dot := false
	for i < end {
		c := s[i]
		if c >= '0' && c <= '9' {
			if !dot {
				whole = whole*10 + float64(c-'0')
			} else {
				div *= 10
				frac += float64(c-'0') / div
			}
			i++
		} else if c == '.' && !dot {
			dot = true
			i++
		} else {
			break
		}
	}
	return sign * (whole + frac), i
}

func stripDataSpine(tag string) string {
	idx := strings.Index(tag, ` data-spine="`)
	if idx < 0 {
		return tag
	}
	end := strings.IndexByte(tag[idx+13:], '"')
	if end < 0 {
		return tag
	}
	return tag[:idx] + tag[idx+13+end+1:]
}

func compactInkSVGWithEps(raw string, eps float64) string {
	var b strings.Builder
	capHint := len(raw) / 4
	if capHint < 1024 {
		capHint = len(raw)
	}
	b.Grow(capHint)
	cursor := 0
	for cursor < len(raw) {
		start, end := findNextPathTag(raw, cursor)
		if start < 0 {
			b.WriteString(raw[cursor:])
			break
		}
		b.WriteString(raw[cursor:start])
		attrs := scanPathAttrs(raw, start+5, end)
		if isHexInkColor(attrs.fill) && attrs.filter == "" &&
			(attrs.stroke == "" || strings.EqualFold(attrs.stroke, "none")) &&
			isSimpleFillD(raw, attrs.dStart, attrs.dEnd) {
			pts := parseInkCoords(raw, attrs.dStart, attrs.dEnd)
			if len(pts) >= 3 {
				if reduced := simplifyInkPts(pts, inkFillEpsMm); len(reduced) >= 3 {
					pts = reduced
				}
				writeCompactFill(&b, pts, attrs)
				cursor = end + 1
				continue
			}
		}
		simple := (attrs.fill == "" || strings.EqualFold(attrs.fill, "none")) &&
			isSimplePolylineD(raw, attrs.dStart, attrs.dEnd)
		if !simple {
			b.WriteString(stripDataSpine(raw[start : end+1]))
			cursor = end + 1
			continue
		}
		pts := parseInkCoords(raw, attrs.dStart, attrs.dEnd)
		if len(pts) == 0 {
			b.WriteString(stripDataSpine(raw[start : end+1]))
			cursor = end + 1
			continue
		}
		if len(pts) > 2 {
			pts = simplifyInkPts(pts, eps)
		}
		stroke := attrs.stroke
		if stroke == "" {
			stroke = "#444444"
		}
		width := attrs.strokeWidth
		if width == "" {
			width = "0.45"
		}
		b.WriteString(`<path d="`)
		writeCompactPathD(&b, pts)
		b.WriteString(`" fill="none" stroke="`)
		b.WriteString(stroke)
		if attrs.strokeOpacity != "" && attrs.strokeOpacity != "1" {
			b.WriteString(`" stroke-opacity="`)
			b.WriteString(attrs.strokeOpacity)
		}
		b.WriteString(`" stroke-width="`)
		b.WriteString(width)
		b.WriteString(`" stroke-linecap="round" stroke-linejoin="round"`)
		if inkDashOK(attrs.strokeDash) {
			b.WriteString(` stroke-dasharray="`)
			b.WriteString(attrs.strokeDash)
			b.WriteByte('"')
		}
		if attrs.theme == "dark" || attrs.theme == "light" {
			b.WriteString(` data-theme="`)
			b.WriteString(attrs.theme)
			b.WriteByte('"')
		}
		if attrs.region != "" {
			b.WriteString(` data-region="`)
			b.WriteString(attrs.region)
			b.WriteByte('"')
		}
		if attrs.strokeID != "" {
			b.WriteString(` data-stroke="`)
			b.WriteString(attrs.strokeID)
			b.WriteByte('"')
		}
		if attrs.filter != "" {
			b.WriteString(` filter="`)
			b.WriteString(attrs.filter)
			b.WriteByte('"')
		}
		b.WriteString(`/>`)
		cursor = end + 1
	}
	return b.String()
}

func dropStrokeLinear(svg, id string) string {
	if id == "" || !strings.Contains(svg, id) {
		return svg
	}
	mark := `data-stroke="` + id + `"`
	var b strings.Builder
	b.Grow(len(svg))
	cursor := 0
	for cursor < len(svg) {
		start, end := findNextPathTag(svg, cursor)
		if start < 0 {
			b.WriteString(svg[cursor:])
			break
		}
		b.WriteString(svg[cursor:start])
		if !strings.Contains(svg[start:end+1], mark) {
			b.WriteString(svg[start : end+1])
		}
		cursor = end + 1
	}
	return b.String()
}

func eraseNearLinear(svg string, pts [][2]float64, radius float64) string {
	if len(pts) == 0 || !homeworkInkHasPaths(svg) {
		return svg
	}
	limit := radius * radius
	var b strings.Builder
	b.Grow(len(svg))
	cursor := 0
	for cursor < len(svg) {
		start, end := findNextPathTag(svg, cursor)
		if start < 0 {
			b.WriteString(svg[cursor:])
			break
		}
		b.WriteString(svg[cursor:start])
		attrs := scanPathAttrs(svg, start+5, end)
		hit := false
		if attrs.dStart >= 0 && attrs.dEnd > attrs.dStart {
			hit = coordsNearPts(svg, attrs.dStart, attrs.dEnd, pts, limit)
		}
		if !hit {
			b.WriteString(svg[start : end+1])
		}
		cursor = end + 1
	}
	return b.String()
}

func coordsNearPts(s string, from, to int, pts [][2]float64, limit float64) bool {
	i := from
	expectX := true
	var x float64
	for i < to {
		c := s[i]
		if c == '-' || c == '.' || (c >= '0' && c <= '9') {
			num, next := readFloatInline(s, i, to)
			i = next
			if expectX {
				x = num
				expectX = false
			} else {
				y := num
				for _, pt := range pts {
					dx := x - pt[0]
					dy := y - pt[1]
					if dx*dx+dy*dy <= limit {
						return true
					}
				}
				expectX = true
			}
		} else {
			i++
		}
	}
	return false
}
