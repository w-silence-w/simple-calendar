package calendar

import (
	"container/list"
	"time"

	lunarcal "github.com/6tail/lunar-go/calendar"
	"jianli/internal/store"
)

type EventView struct {
	ID               string `json:"id"`
	SubscriptionID   string `json:"subscriptionId"`
	SubscriptionName string `json:"subscriptionName"`
	Color            string `json:"color"`
	Title            string `json:"title"`
	Description      string `json:"description,omitempty"`
	Location         string `json:"location,omitempty"`
	AllDay           bool   `json:"allDay"`
	StartTime        string `json:"startTime,omitempty"` // HH:MM
	EndTime          string `json:"endTime,omitempty"`   // HH:MM
	StartDate        string `json:"startDate"`
	EndDate          string `json:"endDate"`
	MultiDay         bool   `json:"multiDay,omitempty"`
}

type ShiChenInfo struct {
	Zhi      string `json:"zhi"`      // 子..亥
	GanZhi   string `json:"ganZhi"`   // e.g. 庚子
	Range    string `json:"range"`    // e.g. 23-1, 1-3 .. 21-23
	Luck     string `json:"luck"`     // 吉 / 凶
	TianShen string `json:"tianShen"` // e.g. 青龙
}

type AlmanacInfo struct {
	GanZhiMonth  string        `json:"ganZhiMonth"`
	GanZhiDay    string        `json:"ganZhiDay"`
	Yi           []string      `json:"yi,omitempty"`
	Ji           []string      `json:"ji,omitempty"`
	Chong        string        `json:"chong,omitempty"`
	Sha          string        `json:"sha,omitempty"`
	NaYin        string        `json:"naYin,omitempty"`
	ZhiXing      string        `json:"zhiXing,omitempty"`
	TianShen     string        `json:"tianShen,omitempty"`
	TianShenType string        `json:"tianShenType,omitempty"`
	TianShenLuck string        `json:"tianShenLuck,omitempty"`
	PosXi        string        `json:"posXi,omitempty"`
	PosCai       string        `json:"posCai,omitempty"`
	PosFu        string        `json:"posFu,omitempty"`
	ShuJiu       string        `json:"shuJiu,omitempty"`
	Fu           string        `json:"fu,omitempty"`
	XingZuo      string        `json:"xingZuo,omitempty"`
	WuHou        string        `json:"wuHou,omitempty"`
	PengZu       string        `json:"pengZu,omitempty"`
	ShiChen      []ShiChenInfo `json:"shiChen,omitempty"`
}

type DayView struct {
	Date       string       `json:"date"`
	Year       int          `json:"year"`
	Month      int          `json:"month"`
	Day        int          `json:"day"`
	Weekday    int          `json:"weekday"` // 1=Mon .. 7=Sun
	InMonth    bool         `json:"inMonth"`
	IsToday    bool         `json:"isToday"`
	IsWeekend  bool         `json:"isWeekend"`
	LunarMonth string       `json:"lunarMonth"`
	LunarDay   string       `json:"lunarDay"`
	GanZhiYear string       `json:"ganZhiYear"`
	ShengXiao  string       `json:"shengXiao"`
	JieQi      string       `json:"jieQi,omitempty"`
	Festivals  []string     `json:"festivals,omitempty"`
	Label      string       `json:"label"`
	LabelKind  string       `json:"labelKind"` // "festival" | "jieqi" | "holiday" | "lunar_month" | "lunar"
	Holiday    *HolidayDay  `json:"holiday,omitempty"`
	Almanac    *AlmanacInfo `json:"almanac,omitempty"`
	Events     []EventView  `json:"events,omitempty"`
	Todos      []store.Todo `json:"todos,omitempty"`
}

type MonthView struct {
	Year            int            `json:"year"`
	Month           int            `json:"month"`
	RangeStart      string         `json:"rangeStart"`
	RangeEnd        string         `json:"rangeEnd"`
	Days            []DayView      `json:"days"`
	Countdown       *CountdownInfo `json:"countdown,omitempty"`
	HolidayYears    []int          `json:"holidayYears"`
	HolidayYearSync bool           `json:"holidayYearMissing,omitempty"`
}

var majorFestivals = map[string]bool{
	"春节": true, "除夕": true, "元宵节": true, "龙头节": true,
	"端午节": true, "七夕节": true, "中元节": true, "中秋节": true,
	"重阳节": true, "腊八节": true, "小年": true,
	"元旦节": true, "元旦": true, "情人节": true, "妇女节": true,
	"植树节": true, "劳动节": true, "青年节": true, "儿童节": true,
	"建党节": true, "建军节": true, "教师节": true, "国庆节": true,
	"圣诞节": true, "平安夜": true, "万圣节": true,
}

func listToStrings(l *list.List) []string {
	if l == nil || l.Len() == 0 {
		return nil
	}
	out := make([]string, 0, l.Len())
	for e := l.Front(); e != nil; e = e.Next() {
		if s, ok := e.Value.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func shortFestivalName(name string) string {
	switch name {
	case "元旦节":
		return "元旦"
	case "五一劳动节":
		return "劳动节"
	case "国庆节":
		return "国庆节"
	case "端午节":
		return "端午"
	case "中秋节":
		return "中秋"
	case "元宵节":
		return "元宵"
	case "重阳节":
		return "重阳"
	case "七夕节":
		return "七夕"
	case "腊八节":
		return "腊八"
	case "清明节":
		return "清明"
	case "圣诞节":
		return "圣诞"
	default:
		return name
	}
}

func GridRange(year, month int) (time.Time, time.Time) {
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	// Monday = 0 .. Sunday = 6
	offset := (int(first.Weekday()) + 6) % 7
	start := first.AddDate(0, 0, -offset)
	daysInMonth := first.AddDate(0, 1, -1).Day()
	totalCells := ((offset + daysInMonth + 6) / 7) * 7
	if totalCells < 35 {
		totalCells = 35
	}
	end := start.AddDate(0, 0, totalCells-1)
	return start, end
}

func BuildDayInfo(t time.Time, todayStr string, holidays *HolidayService) DayView {
	y, m, d := t.Year(), int(t.Month()), t.Day()
	dateStr := t.Format("2006-01-02")
	weekday := (int(t.Weekday())+6)%7 + 1 // 1=Mon..7=Sun

	solar := lunarcal.NewSolarFromYmd(y, m, d)
	lunar := solar.GetLunar()

	lunarMonth := lunar.GetMonthInChinese() + "月"
	lunarDay := lunar.GetDayInChinese()
	jieQi := lunar.GetJieQi()

	// Collect deduplicated festivals
	seen := make(map[string]bool)
	var festivals []string
	var firstMajor string
	addFest := func(items []string) {
		for _, f := range items {
			if seen[f] {
				continue
			}
			seen[f] = true
			festivals = append(festivals, f)
			if firstMajor == "" && majorFestivals[f] {
				firstMajor = f
			}
		}
	}
	addFest(listToStrings(lunar.GetFestivals()))
	addFest(listToStrings(solar.GetFestivals()))

	// Also detect 除夕 (next day is 春节)
	nextSolar := lunarcal.NewSolarFromDate(t.AddDate(0, 0, 1))
	nextLunar := nextSolar.GetLunar()
	if nextLunar.GetMonth() == 1 && nextLunar.GetDay() == 1 && !seen["除夕"] {
		seen["除夕"] = true
		festivals = append([]string{"除夕"}, festivals...)
		firstMajor = "除夕"
	}

	var hol *HolidayDay
	if holidays != nil {
		if h, ok := holidays.Lookup(dateStr); ok {
			hol = h
		}
	}

	// Smart bottom cell label priority
	label := lunarDay
	labelKind := "lunar"
	if firstMajor != "" {
		label = shortFestivalName(firstMajor)
		if hol != nil && hol.IsOffDay {
			labelKind = "holiday"
		} else {
			labelKind = "festival"
		}
	} else if jieQi != "" {
		label = jieQi
		labelKind = "jieqi"
	} else if hol != nil && hol.IsOffDay {
		prevStr := t.AddDate(0, 0, -1).Format("2006-01-02")
		prevHol, hasPrev := holidays.Lookup(prevStr)
		if !hasPrev || !prevHol.IsOffDay || prevHol.Name != hol.Name {
			label = shortFestivalName(hol.Name)
			labelKind = "holiday"
		}
	} else if lunarDay == "初一" {
		label = lunarMonth
		labelKind = "lunar_month"
	}

	alm := &AlmanacInfo{
		GanZhiMonth:  lunar.GetMonthInGanZhi(),
		GanZhiDay:    lunar.GetDayInGanZhi(),
		Yi:           listToStrings(lunar.GetDayYi()),
		Ji:           listToStrings(lunar.GetDayJi()),
		NaYin:        lunar.GetDayNaYin(),
		ZhiXing:      lunar.GetZhiXing(),
		TianShen:     lunar.GetDayTianShen(),
		TianShenType: lunar.GetDayTianShenType(),
		TianShenLuck: lunar.GetDayTianShenLuck(),
		PosXi:        lunar.GetDayPositionXiDesc(),
		PosCai:       lunar.GetDayPositionCaiDesc(),
		PosFu:        lunar.GetDayPositionFuDesc(),
		WuHou:        lunar.GetWuHou(),
	}
	if sx := lunar.GetDayChongShengXiao(); sx != "" {
		alm.Chong = "冲" + sx + "(" + lunar.GetDayChongGan() + lunar.GetDayChong() + ")"
	}
	if sha := lunar.GetDaySha(); sha != "" {
		alm.Sha = "煞" + sha
	}
	if sj := lunar.GetShuJiu(); sj != nil {
		alm.ShuJiu = sj.ToFullString()
	}
	if fu := lunar.GetFu(); fu != nil {
		alm.Fu = fu.ToFullString()
	}
	if xz := solar.GetXingZuo(); xz != "" {
		alm.XingZuo = xz + "座"
	}
	pzGan, pzZhi := lunar.GetPengZuGan(), lunar.GetPengZuZhi()
	switch {
	case pzGan != "" && pzZhi != "":
		alm.PengZu = pzGan + " · " + pzZhi
	case pzGan != "":
		alm.PengZu = pzGan
	default:
		alm.PengZu = pzZhi
	}
	shiChenRanges := [12]string{"23-1", "1-3", "3-5", "5-7", "7-9", "9-11", "11-13", "13-15", "15-17", "17-19", "19-21", "21-23"}
	if times := lunar.GetTimes(); len(times) > 0 {
		alm.ShiChen = make([]ShiChenInfo, 0, 12)
		for i := 0; i < 12 && i < len(times); i++ {
			lt := times[i]
			alm.ShiChen = append(alm.ShiChen, ShiChenInfo{
				Zhi:      lt.GetZhi(),
				GanZhi:   lt.GetGanZhi(),
				Range:    shiChenRanges[i],
				Luck:     lt.GetTianShenLuck(),
				TianShen: lt.GetTianShen(),
			})
		}
	}

	return DayView{
		Date:       dateStr,
		Year:       y,
		Month:      m,
		Day:        d,
		Weekday:    weekday,
		IsToday:    dateStr == todayStr,
		IsWeekend:  weekday >= 6,
		LunarMonth: lunarMonth,
		LunarDay:   lunarDay,
		GanZhiYear: lunar.GetYearInGanZhi(),
		ShengXiao:  lunar.GetYearShengXiao(),
		JieQi:      jieQi,
		Festivals:  festivals,
		Label:      label,
		LabelKind:  labelKind,
		Holiday:    hol,
		Almanac:    alm,
	}
}

func BuildMonth(
	year, month int,
	today time.Time,
	holidays *HolidayService,
	eventsByDate map[string][]EventView,
	todosByDate map[string][]store.Todo,
) MonthView {
	start, end := GridRange(year, month)
	todayStr := today.Format("2006-01-02")

	days := make([]DayView, 0, 42)
	for cur := start; !cur.After(end); cur = cur.AddDate(0, 0, 1) {
		dv := BuildDayInfo(cur, todayStr, holidays)
		dv.InMonth = cur.Year() == year && int(cur.Month()) == month
		if eventsByDate != nil {
			if evs, ok := eventsByDate[dv.Date]; ok {
				dv.Events = evs
			}
		}
		if todosByDate != nil {
			if tds, ok := todosByDate[dv.Date]; ok {
				dv.Todos = tds
			}
		}
		days = append(days, dv)
	}

	mv := MonthView{
		Year:       year,
		Month:      month,
		RangeStart: start.Format("2006-01-02"),
		RangeEnd:   end.Format("2006-01-02"),
		Days:       days,
	}
	if holidays != nil {
		mv.Countdown = holidays.NextCountdown(today)
		mv.HolidayYears = holidays.CachedYears()
		mv.HolidayYearSync = !holidays.HasYear(year)
	}
	return mv
}
