package ics

import (
	"strconv"
	"strings"
	"time"
)

type dstRule uint8

const (
	dstNone dstRule = iota
	dstUS           // 2nd Sun Mar 02:00 -> 1st Sun Nov 02:00 (+1h)
	dstEU           // last Sun Mar 01:00 UTC -> last Sun Oct 01:00 UTC (+1h)
	dstAU           // 1st Sun Oct 02:00 -> 1st Sun Apr 03:00 (+1h)
)

type zoneSpec struct {
	stdOffset int // seconds east of UTC
	dst       dstRule
}

// Compact built-in timezone table covering global sports, business, and common Windows/IANA TZIDs,
// eliminating the 1.37 MB Go time/tzdata dependency.
var builtinZones = map[string]zoneSpec{
	"UTC":                        {0, dstNone},
	"GMT":                        {0, dstNone},
	"Etc/UTC":                    {0, dstNone},
	"Etc/GMT":                    {0, dstNone},
	"Asia/Shanghai":              {8 * 3600, dstNone},
	"Asia/Chongqing":             {8 * 3600, dstNone},
	"Asia/Hong_Kong":             {8 * 3600, dstNone},
	"Asia/Macau":                 {8 * 3600, dstNone},
	"Asia/Taipei":                {8 * 3600, dstNone},
	"Asia/Singapore":             {8 * 3600, dstNone},
	"Asia/Kuala_Lumpur":          {8 * 3600, dstNone},
	"Asia/Manila":                {8 * 3600, dstNone},
	"Asia/Tokyo":                 {9 * 3600, dstNone},
	"Asia/Seoul":                 {9 * 3600, dstNone},
	"Asia/Bangkok":               {7 * 3600, dstNone},
	"Asia/Ho_Chi_Minh":           {7 * 3600, dstNone},
	"Asia/Jakarta":               {7 * 3600, dstNone},
	"Asia/Kolkata":               {5*3600 + 1800, dstNone},
	"Asia/Dubai":                 {4 * 3600, dstNone},
	"Asia/Riyadh":                {3 * 3600, dstNone},
	"Asia/Qatar":                 {3 * 3600, dstNone},
	"Asia/Doha":                  {3 * 3600, dstNone},
	"Asia/Tehran":                {3*3600 + 1800, dstNone},
	"Asia/Jerusalem":             {2 * 3600, dstEU},
	"Europe/London":              {0, dstEU},
	"Europe/Dublin":              {0, dstEU},
	"Europe/Lisbon":              {0, dstEU},
	"Europe/Paris":               {1 * 3600, dstEU},
	"Europe/Berlin":              {1 * 3600, dstEU},
	"Europe/Madrid":              {1 * 3600, dstEU},
	"Europe/Rome":                {1 * 3600, dstEU},
	"Europe/Amsterdam":           {1 * 3600, dstEU},
	"Europe/Brussels":            {1 * 3600, dstEU},
	"Europe/Zurich":              {1 * 3600, dstEU},
	"Europe/Vienna":              {1 * 3600, dstEU},
	"Europe/Stockholm":           {1 * 3600, dstEU},
	"Europe/Copenhagen":          {1 * 3600, dstEU},
	"Europe/Oslo":                {1 * 3600, dstEU},
	"Europe/Warsaw":              {1 * 3600, dstEU},
	"Europe/Prague":              {1 * 3600, dstEU},
	"Europe/Budapest":            {1 * 3600, dstEU},
	"Europe/Athens":              {2 * 3600, dstEU},
	"Europe/Helsinki":            {2 * 3600, dstEU},
	"Europe/Bucharest":           {2 * 3600, dstEU},
	"Europe/Istanbul":            {3 * 3600, dstNone},
	"Europe/Moscow":              {3 * 3600, dstNone},
	"America/New_York":           {-5 * 3600, dstUS},
	"America/Toronto":            {-5 * 3600, dstUS},
	"America/Miami":              {-5 * 3600, dstUS},
	"America/Boston":             {-5 * 3600, dstUS},
	"America/Atlanta":            {-5 * 3600, dstUS},
	"America/Philadelphia":       {-5 * 3600, dstUS},
	"America/Detroit":            {-5 * 3600, dstUS},
	"America/Chicago":            {-6 * 3600, dstUS},
	"America/Houston":            {-6 * 3600, dstUS},
	"America/Dallas":             {-6 * 3600, dstUS},
	"America/Kansas_City":        {-6 * 3600, dstUS},
	"America/Mexico_City":        {-6 * 3600, dstNone},
	"America/Monterrey":          {-6 * 3600, dstNone},
	"America/Guadalajara":        {-6 * 3600, dstNone},
	"America/Denver":             {-7 * 3600, dstUS},
	"America/Phoenix":            {-7 * 3600, dstNone},
	"America/Los_Angeles":        {-8 * 3600, dstUS},
	"America/Vancouver":          {-8 * 3600, dstUS},
	"America/Seattle":            {-8 * 3600, dstUS},
	"America/Anchorage":          {-9 * 3600, dstUS},
	"Pacific/Honolulu":           {-10 * 3600, dstNone},
	"America/Sao_Paulo":          {-3 * 3600, dstNone},
	"America/Argentina/Buenos_Aires": {-3 * 3600, dstNone},
	"America/Bogota":             {-5 * 3600, dstNone},
	"America/Lima":               {-5 * 3600, dstNone},
	"America/Santiago":           {-4 * 3600, dstNone},
	"Australia/Sydney":           {10 * 3600, dstAU},
	"Australia/Melbourne":        {10 * 3600, dstAU},
	"Australia/Brisbane":         {10 * 3600, dstNone},
	"Australia/Perth":            {8 * 3600, dstNone},
	"Pacific/Auckland":           {12 * 3600, dstAU},
	"Africa/Cairo":               {2 * 3600, dstNone},
	"Africa/Johannesburg":        {2 * 3600, dstNone},
	"Africa/Casablanca":          {1 * 3600, dstNone},
	"Africa/Lagos":               {1 * 3600, dstNone},
}

var windowsTZMap = map[string]string{
	"China Standard Time":            "Asia/Shanghai",
	"Taipei Standard Time":           "Asia/Taipei",
	"Tokyo Standard Time":            "Asia/Tokyo",
	"Korea Standard Time":            "Asia/Seoul",
	"Singapore Standard Time":        "Asia/Singapore",
	"Eastern Standard Time":          "America/New_York",
	"Central Standard Time":          "America/Chicago",
	"Mountain Standard Time":         "America/Denver",
	"US Mountain Standard Time":      "America/Phoenix",
	"Pacific Standard Time":          "America/Los_Angeles",
	"Central Standard Time (Mexico)": "America/Mexico_City",
	"E. South America Standard Time": "America/Sao_Paulo",
	"SA Eastern Standard Time":       "America/Argentina/Buenos_Aires",
	"GMT Standard Time":              "Europe/London",
	"W. Europe Standard Time":        "Europe/Berlin",
	"Central Europe Standard Time":   "Europe/Budapest",
	"Romance Standard Time":          "Europe/Paris",
	"Russian Standard Time":          "Europe/Moscow",
	"Turkey Standard Time":           "Europe/Istanbul",
	"Arab Standard Time":             "Asia/Riyadh",
	"Arabian Standard Time":          "Asia/Dubai",
	"India Standard Time":            "Asia/Kolkata",
	"AUS Eastern Standard Time":      "Australia/Sydney",
	"New Zealand Standard Time":      "Pacific/Auckland",
	"UTC":                            "UTC",
	"Coordinated Universal Time":     "UTC",
	"Greenwich Standard Time":        "UTC",
}

type vtzRule struct {
	hasStd    bool
	stdOffset int
	hasDst    bool
	dstOffset int
	stdMonth  time.Month
	dstMonth  time.Month
}

func parseUTCOffset(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 5 {
		return 0, false
	}
	sign := 1
	if s[0] == '-' {
		sign = -1
		s = s[1:]
	} else if s[0] == '+' {
		s = s[1:]
	}
	if len(s) < 4 {
		return 0, false
	}
	hh, err1 := strconv.Atoi(s[:2])
	mm, err2 := strconv.Atoi(s[2:4])
	if err1 != nil || err2 != nil {
		return 0, false
	}
	ss := 0
	if len(s) >= 6 {
		ss, _ = strconv.Atoi(s[4:6])
	}
	return sign * (hh*3600 + mm*60 + ss), true
}

func parseVTimezones(lines []string) map[string]vtzRule {
	out := make(map[string]vtzRule)
	var curID string
	var cur vtzRule
	inTZ := false
	mode := "" // "STANDARD" | "DAYLIGHT"

	for _, line := range lines {
		up := strings.ToUpper(strings.TrimSpace(line))
		switch up {
		case "BEGIN:VTIMEZONE":
			inTZ = true
			curID = ""
			cur = vtzRule{}
			mode = ""
			continue
		case "END:VTIMEZONE":
			if inTZ && curID != "" && (cur.hasStd || cur.hasDst) {
				out[curID] = cur
			}
			inTZ = false
			mode = ""
			continue
		case "BEGIN:STANDARD":
			if inTZ {
				mode = "STANDARD"
			}
			continue
		case "END:STANDARD", "END:DAYLIGHT":
			mode = ""
			continue
		case "BEGIN:DAYLIGHT":
			if inTZ {
				mode = "DAYLIGHT"
			}
			continue
		}
		if !inTZ {
			continue
		}
		p, ok := parseProperty(line)
		if !ok {
			continue
		}
		if mode == "" && p.name == "TZID" {
			curID = strings.Trim(strings.TrimSpace(p.value), `"`)
		} else if mode == "STANDARD" {
			if p.name == "TZOFFSETTO" {
				if off, ok := parseUTCOffset(p.value); ok {
					cur.hasStd = true
					cur.stdOffset = off
				}
			} else if p.name == "DTSTART" && len(p.value) >= 6 {
				if m, err := strconv.Atoi(p.value[4:6]); err == nil && m >= 1 && m <= 12 {
					cur.stdMonth = time.Month(m)
				}
			}
		} else if mode == "DAYLIGHT" {
			if p.name == "TZOFFSETTO" {
				if off, ok := parseUTCOffset(p.value); ok {
					cur.hasDst = true
					cur.dstOffset = off
				}
			} else if p.name == "DTSTART" && len(p.value) >= 6 {
				if m, err := strconv.Atoi(p.value[4:6]); err == nil && m >= 1 && m <= 12 {
					cur.dstMonth = time.Month(m)
				}
			}
		}
	}
	return out
}

func nthSundayOfMonth(year int, month time.Month, n int) int {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	offset := (7 - int(first.Weekday())) % 7
	return 1 + offset + (n-1)*7
}

func lastSundayOfMonth(year int, month time.Month) int {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
	return last.Day() - int(last.Weekday())
}

func isDSTActive(rule dstRule, y int, m time.Month, d, hour, stdOffset int) bool {
	switch rule {
	case dstUS:
		if m < time.March || m > time.November {
			return false
		}
		if m > time.March && m < time.November {
			return true
		}
		if m == time.March {
			sun := nthSundayOfMonth(y, time.March, 2)
			return d > sun || (d == sun && hour >= 2)
		}
		sun := nthSundayOfMonth(y, time.November, 1)
		return d < sun || (d == sun && hour < 2)

	case dstEU:
		if m < time.March || m > time.October {
			return false
		}
		if m > time.March && m < time.October {
			return true
		}
		stdHour := stdOffset / 3600
		if m == time.March {
			sun := lastSundayOfMonth(y, time.March)
			return d > sun || (d == sun && hour >= 1+stdHour)
		}
		sun := lastSundayOfMonth(y, time.October)
		return d < sun || (d == sun && hour < 2+stdHour)

	case dstAU:
		if m > time.April && m < time.October {
			return false
		}
		if m < time.April || m > time.October {
			return true
		}
		if m == time.October {
			sun := nthSundayOfMonth(y, time.October, 1)
			return d > sun || (d == sun && hour >= 2)
		}
		sun := nthSundayOfMonth(y, time.April, 1)
		return d < sun || (d == sun && hour < 3)
	}
	return false
}

// resolveZoneOffset resolves tzid for the given wall-clock date/time components.
func resolveZoneOffset(tzid string, y int, m time.Month, d, hour int, vtz map[string]vtzRule) (*time.Location, bool) {
	tzid = strings.Trim(strings.TrimSpace(tzid), `"`)
	if tzid == "" {
		return time.Local, false
	}
	if mapped, ok := windowsTZMap[tzid]; ok {
		tzid = mapped
	}
	if spec, ok := builtinZones[tzid]; ok {
		off := spec.stdOffset
		if isDSTActive(spec.dst, y, m, d, hour, spec.stdOffset) {
			off += 3600
		}
		return time.FixedZone(tzid, off), true
	}
	// Check suffix after ':' (e.g., "SomeProvider:America/New_York")
	if idx := strings.LastIndex(tzid, ":"); idx >= 0 {
		sub := strings.TrimSpace(tzid[idx+1:])
		if loc, ok := resolveZoneOffset(sub, y, m, d, hour, nil); ok {
			return loc, true
		}
	}
	// Check embedded VTIMEZONE definitions in the ICS file itself
	if vtz != nil {
		if r, ok := vtz[tzid]; ok {
			off := r.stdOffset
			if !r.hasStd && r.hasDst {
				off = r.dstOffset
			} else if r.hasDst && r.dstMonth != 0 && r.stdMonth != 0 {
				inDst := false
				if r.dstMonth < r.stdMonth {
					inDst = m >= r.dstMonth && m < r.stdMonth
				} else {
					inDst = m >= r.dstMonth || m < r.stdMonth
				}
				if inDst {
					off = r.dstOffset
				}
			}
			return time.FixedZone(tzid, off), true
		}
	}
	return time.Local, false
}
