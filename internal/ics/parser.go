package ics

import (
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"time"

	"jianli/internal/calendar"
)

// CachedEvent stores a single normalized occurrence spanning [StartDate, EndDate] inclusive.
type CachedEvent struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Location    string `json:"location,omitempty"`
	AllDay      bool   `json:"allDay"`
	StartTime   string `json:"startTime,omitempty"` // HH:MM in local tz
	EndTime     string `json:"endTime,omitempty"`   // HH:MM in local tz
	StartDate   string `json:"startDate"`           // YYYY-MM-DD in local tz
	EndDate     string `json:"endDate"`             // YYYY-MM-DD inclusive in local tz
}

const maxRecurInstances = 500

func unfoldLines(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	raw = strings.TrimPrefix(raw, "\uFEFF")
	parts := strings.Split(raw, "\n")
	lines := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) > 0 && (p[0] == ' ' || p[0] == '\t') {
			if len(lines) > 0 {
				lines[len(lines)-1] += p[1:]
			}
			continue
		}
		if p != "" {
			lines = append(lines, p)
		}
	}
	return lines
}

func unescapeText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			case ',':
				b.WriteByte(',')
			case ';':
				b.WriteByte(';')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

type prop struct {
	name   string
	params map[string]string
	value  string
}

func parseProperty(line string) (prop, bool) {
	// Split at first ':' outside quotes
	inQuote := false
	colon := -1
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '"' {
			inQuote = !inQuote
		} else if ch == ':' && !inQuote {
			colon = i
			break
		}
	}
	if colon <= 0 {
		return prop{}, false
	}
	left := line[:colon]
	val := line[colon+1:]

	// Split left by ';' outside quotes
	var segments []string
	start := 0
	inQuote = false
	for i := 0; i < len(left); i++ {
		ch := left[i]
		if ch == '"' {
			inQuote = !inQuote
		} else if ch == ';' && !inQuote {
			segments = append(segments, left[start:i])
			start = i + 1
		}
	}
	segments = append(segments, left[start:])
	name := strings.ToUpper(strings.TrimSpace(segments[0]))
	params := make(map[string]string)
	for _, seg := range segments[1:] {
		eq := strings.IndexByte(seg, '=')
		if eq <= 0 {
			continue
		}
		pk := strings.ToUpper(strings.TrimSpace(seg[:eq]))
		pv := strings.Trim(strings.TrimSpace(seg[eq+1:]), `"`)
		params[pk] = pv
	}
	return prop{name: name, params: params, value: val}, true
}

func parseICSDateTime(val string, params map[string]string, targetLoc *time.Location, vtz map[string]vtzRule) (time.Time, bool, error) {
	val = strings.TrimSpace(val)
	if strings.EqualFold(params["VALUE"], "DATE") || (len(val) == 8 && !strings.ContainsRune(val, 'T')) {
		t, err := time.ParseInLocation("20060102", val, targetLoc)
		if err != nil {
			return time.Time{}, true, err
		}
		return t, true, nil
	}
	if strings.HasSuffix(val, "Z") {
		t, err := time.Parse("20060102T150405Z", val)
		if err != nil {
			t, err = time.Parse("20060102T1504Z", val)
		}
		if err != nil {
			return time.Time{}, false, err
		}
		return t.In(targetLoc), false, nil
	}
	naive, err := time.Parse("20060102T150405", val)
	if err != nil {
		naive, err = time.Parse("20060102T1504", val)
	}
	if err != nil {
		return time.Time{}, false, err
	}
	loc := targetLoc
	if tzid, ok := params["TZID"]; ok && tzid != "" {
		if resolved, found := resolveZoneOffset(tzid, naive.Year(), naive.Month(), naive.Day(), naive.Hour(), vtz); found {
			loc = resolved
		}
	}
	t := time.Date(naive.Year(), naive.Month(), naive.Day(), naive.Hour(), naive.Minute(), naive.Second(), 0, loc)
	return t.In(targetLoc), false, nil
}

func parseDuration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	sign := 1
	if s[0] == '-' {
		sign = -1
		s = s[1:]
	} else if s[0] == '+' {
		s = s[1:]
	}
	if !strings.HasPrefix(s, "P") {
		return 0, false
	}
	s = s[1:]
	var total time.Duration
	inTime := false
	num := 0
	hasNum := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			num = num*10 + int(c-'0')
			hasNum = true
			continue
		}
		if c == 'T' {
			inTime = true
			num = 0
			hasNum = false
			continue
		}
		if !hasNum {
			continue
		}
		switch c {
		case 'W':
			total += time.Duration(num) * 7 * 24 * time.Hour
		case 'D':
			total += time.Duration(num) * 24 * time.Hour
		case 'H':
			total += time.Duration(num) * time.Hour
		case 'M':
			if inTime {
				total += time.Duration(num) * time.Minute
			}
		case 'S':
			total += time.Duration(num) * time.Second
		}
		num = 0
		hasNum = false
	}
	if total == 0 {
		return 0, false
	}
	return time.Duration(sign) * total, true
}

type rawEvent struct {
	uid         string
	summary     string
	description string
	location    string
	status      string
	hasStart    bool
	start       time.Time
	allDay      bool
	hasEnd      bool
	end         time.Time
	endAllDay   bool
	duration    time.Duration
	hasDuration bool
	rrule       string
	exdates     map[string]bool
}

type rruleSpec struct {
	freq     string
	interval int
	count    int
	hasUntil bool
	until    time.Time
	byDay    []time.Weekday
}

func parseRRule(s string, targetLoc *time.Location) (rruleSpec, bool) {
	spec := rruleSpec{interval: 1}
	for _, part := range strings.Split(s, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToUpper(kv[0])
		v := strings.ToUpper(kv[1])
		switch k {
		case "FREQ":
			spec.freq = v
		case "INTERVAL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				spec.interval = n
			}
		case "COUNT":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				spec.count = n
			}
		case "UNTIL":
			if t, _, err := parseICSDateTime(v, nil, targetLoc, nil); err == nil {
				if len(v) == 8 {
					t = t.Add(24*time.Hour - time.Second)
				}
				spec.hasUntil = true
				spec.until = t
			}
		case "BYDAY":
			for _, d := range strings.Split(v, ",") {
				d = strings.TrimSpace(d)
				if len(d) >= 2 {
					code := d[len(d)-2:]
					switch code {
					case "SU":
						spec.byDay = append(spec.byDay, time.Sunday)
					case "MO":
						spec.byDay = append(spec.byDay, time.Monday)
					case "TU":
						spec.byDay = append(spec.byDay, time.Tuesday)
					case "WE":
						spec.byDay = append(spec.byDay, time.Wednesday)
					case "TH":
						spec.byDay = append(spec.byDay, time.Thursday)
					case "FR":
						spec.byDay = append(spec.byDay, time.Friday)
					case "SA":
						spec.byDay = append(spec.byDay, time.Saturday)
					}
				}
			}
		}
	}
	if spec.freq == "" {
		return spec, false
	}
	return spec, true
}

func exdateKey(t time.Time, allDay bool) string {
	if allDay {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02T15:04")
}

func expandOccurrences(ev rawEvent, winStart, winEnd time.Time, loc *time.Location) []time.Time {
	if ev.rrule == "" {
		return []time.Time{ev.start}
	}
	spec, ok := parseRRule(ev.rrule, loc)
	if !ok {
		return []time.Time{ev.start}
	}

	var out []time.Time
	emitted := 0
	withinLimit := func(t time.Time) bool {
		if spec.hasUntil && t.After(spec.until) {
			return false
		}
		if t.After(winEnd) {
			return false
		}
		if spec.count > 0 && emitted >= spec.count {
			return false
		}
		if len(out) >= maxRecurInstances {
			return false
		}
		return true
	}

	addIfValid := func(t time.Time) bool {
		if spec.hasUntil && t.After(spec.until) {
			return false
		}
		if t.Before(ev.start) {
			return true
		}
		if spec.count > 0 && emitted >= spec.count {
			return false
		}
		if t.After(winEnd) {
			return false
		}
		emitted++
		if ev.exdates[exdateKey(t, ev.allDay)] || ev.exdates[t.Format("2006-01-02")] {
			return true
		}
		if !t.Before(winStart) {
			out = append(out, t)
		}
		return len(out) < maxRecurInstances
	}

	cur := ev.start
	switch spec.freq {
	case "DAILY":
		for i := 0; i < 2000 && withinLimit(cur); i++ {
			if !addIfValid(cur) {
				break
			}
			cur = cur.AddDate(0, 0, spec.interval)
		}
	case "WEEKLY":
		if len(spec.byDay) > 0 {
			// Sort weekdays starting Monday
			daySet := make(map[time.Weekday]bool)
			for _, wd := range spec.byDay {
				daySet[wd] = true
			}
			weekStart := cur.AddDate(0, 0, -((int(cur.Weekday()) + 6) % 7))
			for w := 0; w < 600 && !weekStart.After(winEnd); w++ {
				if spec.hasUntil && weekStart.After(spec.until) {
					break
				}
				for d := 0; d < 7; d++ {
					cand := weekStart.AddDate(0, 0, d)
					if daySet[cand.Weekday()] {
						if !addIfValid(cand) {
							return out
						}
					}
				}
				weekStart = weekStart.AddDate(0, 0, 7*spec.interval)
			}
		} else {
			for i := 0; i < 1000 && withinLimit(cur); i++ {
				if !addIfValid(cur) {
					break
				}
				cur = cur.AddDate(0, 0, 7*spec.interval)
			}
		}
	case "MONTHLY":
		for i := 0; i < 240 && withinLimit(cur); i++ {
			cand := time.Date(ev.start.Year(), ev.start.Month()+time.Month(i*spec.interval), ev.start.Day(),
				ev.start.Hour(), ev.start.Minute(), ev.start.Second(), 0, ev.start.Location())
			// Skip months where day overflowed (e.g., 31st in Feb)
			if cand.Day() != ev.start.Day() {
				continue
			}
			if !addIfValid(cand) {
				break
			}
		}
	case "YEARLY":
		for i := 0; i < 50 && withinLimit(cur); i++ {
			cand := time.Date(ev.start.Year()+i*spec.interval, ev.start.Month(), ev.start.Day(),
				ev.start.Hour(), ev.start.Minute(), ev.start.Second(), 0, ev.start.Location())
			if !addIfValid(cand) {
				break
			}
		}
	default:
		out = append(out, ev.start)
	}
	return out
}

func makeEventID(uid string, start time.Time) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(uid))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(start.Format(time.RFC3339)))
	var sum [8]byte
	return hex.EncodeToString(h.Sum(sum[:0]))
}

// Parse parses an RFC 5545 iCalendar payload and normalizes events into local time.
func Parse(raw string, now time.Time) ([]CachedEvent, error) {
	return ParseInLocation(raw, now, time.Local)
}

func ParseInLocation(raw string, now time.Time, targetLoc *time.Location) ([]CachedEvent, error) {
	if targetLoc == nil {
		targetLoc = time.Local
	}
	lines := unfoldLines(raw)
	if len(lines) == 0 || !strings.Contains(strings.ToUpper(raw), "BEGIN:VCALENDAR") {
		return nil, fmt.Errorf("invalid iCalendar format: missing BEGIN:VCALENDAR")
	}

	vtz := parseVTimezones(lines)
	winStart := now.In(targetLoc).AddDate(-1, 0, 0)
	winEnd := now.In(targetLoc).AddDate(2, 0, 0)

	var events []CachedEvent
	var cur *rawEvent
	inEvent := false

	for _, line := range lines {
		upper := strings.ToUpper(strings.TrimSpace(line))
		if upper == "BEGIN:VEVENT" {
			inEvent = true
			cur = &rawEvent{exdates: make(map[string]bool)}
			continue
		}
		if upper == "END:VEVENT" {
			if inEvent && cur != nil {
				events = append(events, finalizeEvent(*cur, winStart, winEnd, targetLoc)...)
			}
			inEvent = false
			cur = nil
			continue
		}
		if !inEvent || cur == nil {
			continue
		}
		p, ok := parseProperty(line)
		if !ok {
			continue
		}
		switch p.name {
		case "UID":
			cur.uid = unescapeText(p.value)
		case "SUMMARY":
			cur.summary = strings.TrimSpace(unescapeText(p.value))
		case "DESCRIPTION":
			cur.description = strings.TrimSpace(unescapeText(p.value))
		case "LOCATION":
			cur.location = strings.TrimSpace(unescapeText(p.value))
		case "STATUS":
			cur.status = strings.ToUpper(strings.TrimSpace(p.value))
		case "DTSTART":
			if t, allDay, err := parseICSDateTime(p.value, p.params, targetLoc, vtz); err == nil {
				cur.hasStart = true
				cur.start = t
				cur.allDay = allDay
			}
		case "DTEND":
			if t, allDay, err := parseICSDateTime(p.value, p.params, targetLoc, vtz); err == nil {
				cur.hasEnd = true
				cur.end = t
				cur.endAllDay = allDay
			}
		case "DURATION":
			if d, ok := parseDuration(p.value); ok {
				cur.hasDuration = true
				cur.duration = d
			}
		case "RRULE":
			cur.rrule = strings.TrimSpace(p.value)
		case "EXDATE":
			for _, part := range strings.Split(p.value, ",") {
				if t, allDay, err := parseICSDateTime(part, p.params, targetLoc, vtz); err == nil {
					cur.exdates[exdateKey(t, allDay)] = true
				}
			}
		}
	}

	sort.Slice(events, func(i, j int) bool {
		if events[i].StartDate != events[j].StartDate {
			return events[i].StartDate < events[j].StartDate
		}
		if events[i].AllDay != events[j].AllDay {
			return events[i].AllDay
		}
		if events[i].StartTime != events[j].StartTime {
			return events[i].StartTime < events[j].StartTime
		}
		return events[i].Title < events[j].Title
	})
	return events, nil
}

func finalizeEvent(ev rawEvent, winStart, winEnd time.Time, targetLoc *time.Location) []CachedEvent {
	if strings.EqualFold(ev.status, "CANCELLED") || !ev.hasStart {
		return nil
	}
	title := ev.summary
	if title == "" {
		title = "(无标题日程)"
	}

	// Compute duration of a single occurrence
	var dur time.Duration
	hasDur := false
	if ev.hasEnd && !ev.end.Before(ev.start) {
		dur = ev.end.Sub(ev.start)
		hasDur = true
	} else if ev.hasDuration && ev.duration > 0 {
		dur = ev.duration
		hasDur = true
	}

	occs := expandOccurrences(ev, winStart, winEnd, targetLoc)
	out := make([]CachedEvent, 0, len(occs))
	for _, st := range occs {
		ce := CachedEvent{
			ID:          makeEventID(ev.uid+title, st),
			Title:       title,
			Description: ev.description,
			Location:    ev.location,
			AllDay:      ev.allDay,
			StartDate:   st.Format("2006-01-02"),
			EndDate:     st.Format("2006-01-02"),
		}
		if ev.allDay {
			if hasDur && dur > 24*time.Hour {
				// RFC 5545 DTEND for VALUE=DATE is exclusive
				endIncl := st.Add(dur).AddDate(0, 0, -1)
				if !endIncl.Before(st) {
					ce.EndDate = endIncl.Format("2006-01-02")
				}
			}
		} else {
			ce.StartTime = st.Format("15:04")
			if hasDur && dur > 0 {
				en := st.Add(dur)
				// If event ends right at 00:00 of the next day, treat endDate as previous day
				if en.Hour() == 0 && en.Minute() == 0 && en.Second() == 0 && en.After(st) {
					ce.EndDate = en.AddDate(0, 0, -1).Format("2006-01-02")
					ce.EndTime = "24:00"
				} else {
					ce.EndDate = en.Format("2006-01-02")
					ce.EndTime = en.Format("15:04")
				}
			}
		}
		out = append(out, ce)
	}
	return out
}

// ExpandToDates maps cached events onto every local YYYY-MM-DD date within [rangeStart, rangeEnd].
func ExpandToDates(subName, subID, subColor string, events []CachedEvent, rangeStart, rangeEnd string, dst map[string][]calendar.EventView) {
	for _, ev := range events {
		if ev.EndDate < rangeStart || ev.StartDate > rangeEnd {
			continue
		}
		multi := ev.StartDate != ev.EndDate
		startStr := ev.StartDate
		if startStr < rangeStart {
			startStr = rangeStart
		}
		endStr := ev.EndDate
		if endStr > rangeEnd {
			endStr = rangeEnd
		}
		cur, err1 := time.Parse("2006-01-02", startStr)
		end, err2 := time.Parse("2006-01-02", endStr)
		if err1 != nil || err2 != nil {
			continue
		}
		for !cur.After(end) {
			ds := cur.Format("2006-01-02")
			view := calendar.EventView{
				ID:               ev.ID,
				SubscriptionID:   subID,
				SubscriptionName: subName,
				Color:            subColor,
				Title:            ev.Title,
				Description:      ev.Description,
				Location:         ev.Location,
				AllDay:           ev.AllDay,
				StartTime:        ev.StartTime,
				EndTime:          ev.EndTime,
				StartDate:        ev.StartDate,
				EndDate:          ev.EndDate,
				MultiDay:         multi,
			}
			dst[ds] = append(dst[ds], view)
			cur = cur.AddDate(0, 0, 1)
		}
	}
}
