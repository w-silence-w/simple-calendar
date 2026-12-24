package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"jianli/internal/netutil"
	"jianli/internal/store"
)

const (
	defaultProvince = "北京"
	defaultCity     = "北京"
)

type CityOption struct {
	Source   string  `json:"source"` // "qq" | "openmeteo"
	Name     string  `json:"name"`
	Province string  `json:"province,omitempty"`
	City     string  `json:"city,omitempty"`
	County   string  `json:"county,omitempty"`
	Admin1   string  `json:"admin1,omitempty"`
	Country  string  `json:"country,omitempty"`
	Lat      float64 `json:"lat,omitempty"`
	Lon      float64 `json:"lon,omitempty"`
}

type DailyForecast struct {
	Date        string  `json:"date"`
	WeatherCode int     `json:"weatherCode"`
	Text        string  `json:"text"`
	Icon        string  `json:"icon"`
	TempMax     float64 `json:"tempMax"`
	TempMin     float64 `json:"tempMin"`
	AQI         int     `json:"aqi,omitempty"`
	AQIName     string  `json:"aqiName,omitempty"`
}

type Alert struct {
	Type       string `json:"type"`
	Level      string `json:"level"`     // "blue" | "yellow" | "orange" | "red"
	LevelName  string `json:"levelName"` // "蓝色" | "黄色" | "橙色" | "红色"
	Severity   int    `json:"severity"`  // 1..4
	Title      string `json:"title"`
	Detail     string `json:"detail,omitempty"`
	UpdateTime string `json:"updateTime,omitempty"`
}

type Data struct {
	Source      string          `json:"source,omitempty"` // "qq" | "openmeteo"
	Province    string          `json:"province,omitempty"`
	City        string          `json:"city"`
	County      string          `json:"county,omitempty"`
	Lat         float64         `json:"lat,omitempty"`
	Lon         float64         `json:"lon,omitempty"`
	Temp        float64         `json:"temp"`
	FeelsLike   float64         `json:"feelsLike"`
	Humidity    int             `json:"humidity"`
	WindSpeed   float64         `json:"windSpeed,omitempty"`
	WindDir     string          `json:"windDir,omitempty"`
	WindPower   string          `json:"windPower,omitempty"`
	WeatherCode int             `json:"weatherCode"`
	Text        string          `json:"text"`
	Icon        string          `json:"icon"`
	AQI         int             `json:"aqi,omitempty"`
	AQILevel    int             `json:"aqiLevel,omitempty"` // 1..6
	AQIName     string          `json:"aqiName,omitempty"`
	PM25        int             `json:"pm25,omitempty"`
	Sunrise     string          `json:"sunrise,omitempty"`
	Sunset      string          `json:"sunset,omitempty"`
	ObserveTime string          `json:"observeTime,omitempty"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	Alerts      []Alert         `json:"alerts,omitempty"`
	Daily       []DailyForecast `json:"daily,omitempty"`
}

var beaufortMidpoints = [13]float64{
	0.2, 1.0, 2.5, 4.4, 6.7, 9.3, 12.3, 15.5, 18.9, 22.6, 26.5, 30.5, 34.0,
}

// WindPowerToMS converts Chinese Beaufort wind power strings (e.g. "3-4", "<3", "微风", "3级") to m/s.
func WindPowerToMS(power string) float64 {
	s := strings.TrimSpace(power)
	if s == "" {
		return 1.5
	}
	s = strings.TrimSuffix(s, "级")
	s = strings.TrimSpace(s)
	if strings.Contains(s, "微风") || strings.Contains(s, "<3") || strings.Contains(s, "小于3") {
		return 1.5
	}
	lookup := func(n int) float64 {
		if n < 0 {
			n = 0
		}
		if n > 12 {
			n = 12
		}
		return beaufortMidpoints[n]
	}
	if idx := strings.IndexAny(s, "-~—–"); idx > 0 {
		a, err1 := strconv.Atoi(strings.TrimSpace(s[:idx]))
		b, err2 := strconv.Atoi(strings.TrimSpace(s[idx+1:]))
		if err1 == nil && err2 == nil {
			return (lookup(a) + lookup(b)) / 2.0
		}
	}
	if n, err := strconv.Atoi(strings.TrimLeft(s, "<>≥≤ ")); err == nil {
		return lookup(n)
	}
	return 1.5
}

// CalcFeelsLike computes Steadman apparent temperature (°C) from ambient temp (°C), RH (%), and wind speed (m/s).
func CalcFeelsLike(tempC float64, humidity int, windSpeedMS float64) float64 {
	rh := humidity
	if rh <= 0 {
		rh = 50
	} else if rh > 100 {
		rh = 100
	}
	v := windSpeedMS
	if v < 0.5 {
		v = 0.5
	} else if v > 25.0 {
		v = 25.0
	}
	e := (float64(rh) / 100.0) * 6.105 * math.Exp((17.27*tempC)/(237.7+tempC))
	at := tempC + 0.33*e - 0.70*v - 4.00
	return math.Round(at*10) / 10
}

func extractHHMM(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexByte(s, 'T'); idx >= 0 && idx+6 <= len(s) {
		return s[idx+1 : idx+6]
	}
	if len(s) >= 5 && s[2] == ':' {
		return s[:5]
	}
	return s
}

func normalizeCompactTime(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, layout := range []string{
		"20060102150405",
		"200601021504",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
	} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Format("2006-01-02 15:04")
		}
	}
	return s
}

func normalizeAlertLevel(levelName, levelCode string) (level, displayName string, severity int) {
	ln := strings.TrimSpace(levelName)
	lc := strings.ToLower(strings.TrimSpace(levelCode))
	switch {
	case strings.Contains(ln, "红") || lc == "04" || lc == "4" || lc == "red":
		return "red", "红色", 4
	case strings.Contains(ln, "橙") || lc == "03" || lc == "3" || lc == "orange":
		return "orange", "橙色", 3
	case strings.Contains(ln, "黄") || lc == "02" || lc == "2" || lc == "yellow":
		return "yellow", "黄色", 2
	case strings.Contains(ln, "蓝") || lc == "01" || lc == "1" || lc == "blue":
		return "blue", "蓝色", 1
	default:
		if ln != "" {
			return "yellow", ln, 2
		}
		return "yellow", "黄色", 2
	}
}

func cleanAlertType(typeName string) string {
	s := strings.TrimSpace(typeName)
	for _, suf := range []string{"红色预警", "橙色预警", "黄色预警", "蓝色预警", "预警信号", "预警"} {
		if strings.HasSuffix(s, suf) {
			s = strings.TrimSpace(strings.TrimSuffix(s, suf))
			break
		}
	}
	return s
}

type qqAlarmRaw struct {
	TypeName   string `json:"type_name"`
	TypeCode   string `json:"type_code"`
	LevelName  string `json:"level_name"`
	LevelCode  string `json:"level_code"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	UpdateTime string `json:"update_time"`
}

func parseQQAlarms(raw json.RawMessage) []Alert {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "[]" || s == "{}" {
		return nil
	}
	var items []qqAlarmRaw
	if err := json.Unmarshal(raw, &items); err != nil {
		var m map[string]qqAlarmRaw
		if err2 := json.Unmarshal(raw, &m); err2 != nil || len(m) == 0 {
			return nil
		}
		items = make([]qqAlarmRaw, 0, len(m))
		for _, v := range m {
			items = append(items, v)
		}
	}
	if len(items) == 0 {
		return nil
	}

	byKey := make(map[string]Alert, len(items))
	for _, it := range items {
		typ := cleanAlertType(it.TypeName)
		lvl, lvlName, sev := normalizeAlertLevel(it.LevelName, it.LevelCode)
		if typ == "" && strings.TrimSpace(it.Title) == "" && strings.TrimSpace(it.Detail) == "" {
			continue
		}
		title := strings.TrimSpace(it.Title)
		if title == "" {
			if typ != "" {
				title = typ + lvlName + "预警"
			} else {
				title = lvlName + "气象预警"
			}
		}
		if typ == "" {
			typ = cleanAlertType(title)
		}
		al := Alert{
			Type:       typ,
			Level:      lvl,
			LevelName:  lvlName,
			Severity:   sev,
			Title:      title,
			Detail:     strings.TrimSpace(it.Detail),
			UpdateTime: normalizeCompactTime(it.UpdateTime),
		}
		key := typ + "|" + lvl
		if existing, ok := byKey[key]; ok {
			if al.UpdateTime > existing.UpdateTime || (al.UpdateTime == existing.UpdateTime && len(al.Detail) > len(existing.Detail)) {
				byKey[key] = al
			}
			continue
		}
		byKey[key] = al
	}
	if len(byKey) == 0 {
		return nil
	}
	out := make([]Alert, 0, len(byKey))
	for _, al := range byKey {
		out = append(out, al)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return out[i].Severity > out[j].Severity
		}
		if out[i].UpdateTime != out[j].UpdateTime {
			return out[i].UpdateTime > out[j].UpdateTime
		}
		return out[i].Title < out[j].Title
	})
	return out
}

// NormalizeChineseCity strips common administrative suffixes so QQ Weather's exact prefix search works cleanly.
func NormalizeChineseCity(q string) string {
	s := strings.TrimSpace(q)
	for _, suf := range []string{"特别行政区", "自治州", "自治县", "地区", "市", "县", "区", "州", "盟", "旗", "省"} {
		if strings.HasSuffix(s, suf) && len([]rune(s)) > len([]rune(suf))+1 {
			s = strings.TrimSuffix(s, suf)
			break
		}
	}
	return strings.TrimSpace(s)
}

func aqiLevelFromValue(aqi int) (level int, name string) {
	switch {
	case aqi <= 0:
		return 0, ""
	case aqi <= 50:
		return 1, "优"
	case aqi <= 100:
		return 2, "良"
	case aqi <= 150:
		return 3, "轻度污染"
	case aqi <= 200:
		return 4, "中度污染"
	case aqi <= 300:
		return 5, "重度污染"
	default:
		return 6, "严重污染"
	}
}

// DescribeQQ maps CMA/Tencent weather text & code to a clean icon key.
func DescribeQQ(weatherText string) string {
	switch {
	case strings.Contains(weatherText, "雷"):
		return "thunder"
	case strings.Contains(weatherText, "雨夹雪"):
		return "sleet"
	case strings.Contains(weatherText, "雪") || strings.Contains(weatherText, "冰雹"):
		return "snow"
	case strings.Contains(weatherText, "暴雨") || strings.Contains(weatherText, "大雨"):
		return "heavy-rain"
	case strings.Contains(weatherText, "雨"):
		return "rain"
	case strings.Contains(weatherText, "沙") || strings.Contains(weatherText, "尘"):
		return "dust"
	case strings.Contains(weatherText, "雾") || strings.Contains(weatherText, "霾"):
		return "fog"
	case strings.Contains(weatherText, "多云"):
		return "partly"
	case strings.Contains(weatherText, "阴"):
		return "cloud"
	case strings.Contains(weatherText, "晴"):
		return "sun"
	default:
		return "partly"
	}
}

// DescribeWMO maps Open-Meteo WMO codes to concise Chinese text and icon keys.
func DescribeWMO(code int) (text, icon string) {
	switch code {
	case 0:
		return "晴", "sun"
	case 1:
		return "晴朗", "sun"
	case 2:
		return "多云", "partly"
	case 3:
		return "阴", "cloud"
	case 45, 48:
		return "雾", "fog"
	case 51, 53, 55:
		return "毛毛雨", "rain"
	case 56, 57:
		return "冻毛毛雨", "rain"
	case 61:
		return "小雨", "rain"
	case 63:
		return "中雨", "rain"
	case 65:
		return "大雨", "heavy-rain"
	case 66, 67:
		return "冻雨", "sleet"
	case 71:
		return "小雪", "snow"
	case 73:
		return "中雪", "snow"
	case 75:
		return "大雪", "snow"
	case 77:
		return "米雪", "snow"
	case 80, 81, 82:
		return "阵雨", "rain"
	case 85, 86:
		return "阵雪", "snow"
	case 95:
		return "雷阵雨", "thunder"
	case 96, 99:
		return "雷雨冰雹", "thunder"
	default:
		return "多云", "partly"
	}
}

type Service struct {
	mu    sync.RWMutex
	store *store.Store
	fetch netutil.FetchFunc
	data  *Data
}

func NewService(st *store.Store) *Service {
	s := &Service{
		store: st,
		fetch: netutil.Fetch,
	}
	s.loadCache()
	return s
}

func (s *Service) cachePath() string {
	return s.store.CachePath("weather.json")
}

func (s *Service) loadCache() {
	raw, err := os.ReadFile(s.cachePath())
	if err != nil {
		return
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err == nil && d.City != "" {
		s.data = &d
	}
}

func (s *Service) saveCache(d *Data) {
	if raw, err := json.Marshal(d); err == nil {
		_ = os.WriteFile(s.cachePath(), raw, 0o644)
	}
}

func (s *Service) Get() *Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data == nil {
		return nil
	}
	cp := *s.data
	if len(s.data.Daily) > 0 {
		cp.Daily = append([]DailyForecast(nil), s.data.Daily...)
	}
	if len(s.data.Alerts) > 0 {
		cp.Alerts = append([]Alert(nil), s.data.Alerts...)
	}
	return &cp
}

func (s *Service) searchQQCities(ctx context.Context, q string) ([]CityOption, error) {
	norm := NormalizeChineseCity(q)
	if norm == "" {
		return nil, nil
	}
	u := "https://wis.qq.com/city/like?source=pc&city=" + url.QueryEscape(norm)
	status, body, err := s.fetch(ctx, u, 128<<10)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, fmt.Errorf("city API HTTP %d", status)
	}
	var raw struct {
		Status int               `json:"status"`
		Data   map[string]string `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]CityOption, 0, len(raw.Data))
	for _, full := range raw.Data {
		parts := strings.Split(full, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if len(parts) < 2 {
			continue
		}
		opt := CityOption{
			Source:   "qq",
			Province: parts[0],
			City:     parts[1],
			Admin1:   parts[0],
			Country:  "中国",
			Name:     parts[1],
		}
		if len(parts) >= 3 && parts[2] != "" {
			opt.County = parts[2]
			opt.Name = parts[2]
			opt.Admin1 = parts[0] + " · " + parts[1]
		}
		out = append(out, opt)
	}
	// Sort: exact match first, prefecture-level before county-level, then alphabetical
	sort.Slice(out, func(i, j int) bool {
		ei := out[i].Name == norm
		ej := out[j].Name == norm
		if ei != ej {
			return ei
		}
		pi := out[i].County == ""
		pj := out[j].County == ""
		if pi != pj {
			return pi
		}
		return out[i].Province+out[i].City+out[i].County < out[j].Province+out[j].City+out[j].County
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out, nil
}

func (s *Service) searchOpenMeteo(ctx context.Context, q string) ([]CityOption, error) {
	u := fmt.Sprintf("https://geocoding-api.open-meteo.com/v1/search?name=%s&count=6&language=zh&format=json", url.QueryEscape(strings.TrimSpace(q)))
	status, body, err := s.fetch(ctx, u, 256<<10)
	if err != nil {
		return nil, fmt.Errorf("搜索城市失败: %w", err)
	}
	if status != 200 {
		return nil, fmt.Errorf("搜索服务返回 HTTP %d", status)
	}
	var raw struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]CityOption, 0, len(raw.Results))
	for _, r := range raw.Results {
		out = append(out, CityOption{
			Source:  "openmeteo",
			Name:    r.Name,
			City:    r.Name,
			Admin1:  r.Admin1,
			Country: r.Country,
			Lat:     r.Latitude,
			Lon:     r.Longitude,
		})
	}
	return out, nil
}

func (s *Service) SearchCities(ctx context.Context, query string) ([]CityOption, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []CityOption{}, nil
	}
	// Primary: fast Chinese CMA/Tencent city search (province/city/county)
	if list, err := s.searchQQCities(ctx, query); err == nil && len(list) > 0 {
		return list, nil
	}
	// Fallback: Open-Meteo for overseas cities
	return s.searchOpenMeteo(ctx, query)
}

func (s *Service) fetchQQWeather(ctx context.Context, province, city, county string) (*Data, error) {
	params := url.Values{}
	params.Set("source", "pc")
	params.Set("weather_type", "observe|air|forecast_24h|rise|alarm")
	params.Set("province", province)
	params.Set("city", city)
	if county != "" {
		params.Set("county", county)
	}
	apiURL := "https://wis.qq.com/weather/common?" + params.Encode()
	status, body, err := s.fetch(ctx, apiURL, 512<<10)
	if err != nil {
		return nil, fmt.Errorf("获取天气失败: %w", err)
	}
	if status != 200 {
		return nil, fmt.Errorf("天气服务返回 HTTP %d", status)
	}
	var raw struct {
		Status int `json:"status"`
		Data   struct {
			Observe struct {
				Degree     string `json:"degree"`
				Humidity   string `json:"humidity"`
				Weather    string `json:"weather"`
				Code       string `json:"weather_code"`
				WindDir    string `json:"wind_direction_name"`
				WindPwr    string `json:"wind_power"`
				UpdateTime string `json:"update_time"`
			} `json:"observe"`
			Air struct {
				AQI      int    `json:"aqi"`
				AQILevel int    `json:"aqi_level"`
				AQIName  string `json:"aqi_name"`
				PM25     any    `json:"pm25"`
			} `json:"air"`
			Forecast24h map[string]struct {
				Time       string `json:"time"`
				DayWeather string `json:"day_weather"`
				DayCode    string `json:"day_weather_code"`
				MinDegree  string `json:"min_degree"`
				MaxDegree  string `json:"max_degree"`
				AQI        int    `json:"aqi"`
				AQIName    string `json:"aqi_name"`
			} `json:"forecast_24h"`
			Rise map[string]struct {
				Time    string `json:"time"`
				Sunrise string `json:"sunrise"`
				Sunset  string `json:"sunset"`
			} `json:"rise"`
			Alarm json.RawMessage `json:"alarm"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("天气数据解析失败: %w", err)
	}
	if raw.Status != 200 || raw.Data.Observe.Degree == "" {
		return nil, errors.New("未返回有效天气数据")
	}

	temp, _ := strconv.ParseFloat(raw.Data.Observe.Degree, 64)
	hum, _ := strconv.Atoi(raw.Data.Observe.Humidity)
	codeInt, _ := strconv.Atoi(raw.Data.Observe.Code)

	pm25 := 0
	switch v := raw.Data.Air.PM25.(type) {
	case string:
		pm25, _ = strconv.Atoi(v)
	case float64:
		pm25 = int(v)
	}

	aqi := raw.Data.Air.AQI
	aqiLevel := raw.Data.Air.AQILevel
	aqiName := raw.Data.Air.AQIName
	if aqiLevel == 0 && aqi > 0 {
		aqiLevel, aqiName = aqiLevelFromValue(aqi)
	}

	displayCity := city
	if county != "" {
		displayCity = county
	}
	windMS := WindPowerToMS(raw.Data.Observe.WindPwr)
	feelsLike := CalcFeelsLike(temp, hum, windMS)

	todayCompact := time.Now().Format("20060102")
	var sunrise, sunset string
	for _, rItem := range raw.Data.Rise {
		if rItem.Time == todayCompact {
			sunrise = extractHHMM(rItem.Sunrise)
			sunset = extractHHMM(rItem.Sunset)
			break
		}
	}
	if sunrise == "" && sunset == "" {
		if r0, ok := raw.Data.Rise["0"]; ok {
			sunrise = extractHHMM(r0.Sunrise)
			sunset = extractHHMM(r0.Sunset)
		}
	}

	d := &Data{
		Source:      "qq",
		Province:    province,
		City:        displayCity,
		County:      county,
		Temp:        temp,
		FeelsLike:   feelsLike,
		Humidity:    hum,
		WindSpeed:   math.Round(windMS*3.6*10) / 10,
		WindDir:     raw.Data.Observe.WindDir,
		WindPower:   raw.Data.Observe.WindPwr,
		WeatherCode: codeInt,
		Text:        raw.Data.Observe.Weather,
		Icon:        DescribeQQ(raw.Data.Observe.Weather),
		AQI:         aqi,
		AQILevel:    aqiLevel,
		AQIName:     aqiName,
		PM25:        pm25,
		Sunrise:     sunrise,
		Sunset:      sunset,
		ObserveTime: normalizeCompactTime(raw.Data.Observe.UpdateTime),
		UpdatedAt:   time.Now(),
		Alerts:      parseQQAlarms(raw.Data.Alarm),
	}

	todayStr := time.Now().Format("2006-01-02")
	var items []DailyForecast
	for _, f := range raw.Data.Forecast24h {
		if f.Time == "" || f.Time < todayStr {
			continue
		}
		tmax, _ := strconv.ParseFloat(f.MaxDegree, 64)
		tmin, _ := strconv.ParseFloat(f.MinDegree, 64)
		dc, _ := strconv.Atoi(f.DayCode)
		items = append(items, DailyForecast{
			Date:        f.Time,
			WeatherCode: dc,
			Text:        f.DayWeather,
			Icon:        DescribeQQ(f.DayWeather),
			TempMax:     tmax,
			TempMin:     tmin,
			AQI:         f.AQI,
			AQIName:     f.AQIName,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Date < items[j].Date })
	if len(items) > 4 {
		items = items[:4]
	}
	d.Daily = items
	return d, nil
}

func (s *Service) fetchOpenMeteoForecast(ctx context.Context, city string, lat, lon float64) (*Data, error) {
	apiURL := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m&daily=weather_code,temperature_2m_max,temperature_2m_min,sunrise,sunset&timezone=auto&forecast_days=4",
		lat, lon,
	)
	status, body, err := s.fetch(ctx, apiURL, 256<<10)
	if err != nil {
		return nil, fmt.Errorf("获取天气失败: %w", err)
	}
	if status != 200 {
		return nil, fmt.Errorf("天气服务返回 HTTP %d", status)
	}
	var raw struct {
		Current struct {
			Temp      float64 `json:"temperature_2m"`
			Humidity  int     `json:"relative_humidity_2m"`
			FeelsLike float64 `json:"apparent_temperature"`
			Code      int     `json:"weather_code"`
			WindSpeed float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Time    []string  `json:"time"`
			Code    []int     `json:"weather_code"`
			Max     []float64 `json:"temperature_2m_max"`
			Min     []float64 `json:"temperature_2m_min"`
			Sunrise []string  `json:"sunrise"`
			Sunset  []string  `json:"sunset"`
		} `json:"daily"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("天气数据解析失败: %w", err)
	}

	txt, icon := DescribeWMO(raw.Current.Code)
	var sunrise, sunset string
	if len(raw.Daily.Sunrise) > 0 {
		sunrise = extractHHMM(raw.Daily.Sunrise[0])
	}
	if len(raw.Daily.Sunset) > 0 {
		sunset = extractHHMM(raw.Daily.Sunset[0])
	}
	d := &Data{
		Source:      "openmeteo",
		City:        city,
		Lat:         lat,
		Lon:         lon,
		Temp:        raw.Current.Temp,
		FeelsLike:   raw.Current.FeelsLike,
		Humidity:    raw.Current.Humidity,
		WindSpeed:   raw.Current.WindSpeed,
		WeatherCode: raw.Current.Code,
		Text:        txt,
		Icon:        icon,
		Sunrise:     sunrise,
		Sunset:      sunset,
		UpdatedAt:   time.Now(),
	}

	// Best-effort AQI fetch from Open-Meteo Air Quality API
	aqiURL := fmt.Sprintf("https://air-quality-api.open-meteo.com/v1/air-quality?latitude=%.4f&longitude=%.4f&current=pm2_5,us_aqi&timezone=auto", lat, lon)
	if ast, abody, aerr := s.fetch(ctx, aqiURL, 64<<10); aerr == nil && ast == 200 {
		var ar struct {
			Current struct {
				PM25  float64 `json:"pm2_5"`
				USAQI int     `json:"us_aqi"`
			} `json:"current"`
		}
		if json.Unmarshal(abody, &ar) == nil && ar.Current.USAQI > 0 {
			d.AQI = ar.Current.USAQI
			d.PM25 = int(ar.Current.PM25 + 0.5)
			d.AQILevel, d.AQIName = aqiLevelFromValue(d.AQI)
		}
	}

	n := len(raw.Daily.Time)
	for i := 0; i < n; i++ {
		if i >= len(raw.Daily.Code) || i >= len(raw.Daily.Max) || i >= len(raw.Daily.Min) {
			break
		}
		dt, di := DescribeWMO(raw.Daily.Code[i])
		d.Daily = append(d.Daily, DailyForecast{
			Date:        raw.Daily.Time[i],
			WeatherCode: raw.Daily.Code[i],
			Text:        dt,
			Icon:        di,
			TempMax:     raw.Daily.Max[i],
			TempMin:     raw.Daily.Min[i],
		})
	}
	return d, nil
}

func (s *Service) Refresh(ctx context.Context) (*Data, error) {
	settings := s.store.GetSettings()
	prov := strings.TrimSpace(settings.WeatherProvince)
	city := strings.TrimSpace(settings.WeatherCity)
	county := strings.TrimSpace(settings.WeatherCounty)

	var d *Data
	var err error

	switch {
	case prov != "" && city != "":
		d, err = s.fetchQQWeather(ctx, prov, city, county)
	case city != "" && settings.WeatherLat == 0 && settings.WeatherLon == 0:
		// Legacy setting with only city name: resolve via Tencent city search
		if list, serr := s.searchQQCities(ctx, city); serr == nil && len(list) > 0 {
			opt := list[0]
			settings.WeatherProvince = opt.Province
			settings.WeatherCity = opt.City
			settings.WeatherCounty = opt.County
			_, _ = s.store.UpdateSettings(settings)
			d, err = s.fetchQQWeather(ctx, opt.Province, opt.City, opt.County)
		} else {
			d, err = s.fetchQQWeather(ctx, defaultProvince, defaultCity, "")
		}
	case settings.WeatherLat != 0 || settings.WeatherLon != 0:
		if prov == "" && city != "" {
			// Attempt auto-migration of Chinese city from older Open-Meteo setting
			if list, serr := s.searchQQCities(ctx, city); serr == nil && len(list) > 0 {
				opt := list[0]
				if opt.Name == NormalizeChineseCity(city) {
					settings.WeatherProvince = opt.Province
					settings.WeatherCity = opt.City
					settings.WeatherCounty = opt.County
					_, _ = s.store.UpdateSettings(settings)
					d, err = s.fetchQQWeather(ctx, opt.Province, opt.City, opt.County)
					break
				}
			}
		}
		if city == "" {
			city = defaultCity
		}
		d, err = s.fetchOpenMeteoForecast(ctx, city, settings.WeatherLat, settings.WeatherLon)
	default:
		// Default cleanly to Beijing/Beijing (avoids proxy IP mismatch like Los Angeles)
		d, err = s.fetchQQWeather(ctx, defaultProvince, defaultCity, "")
	}

	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.data = d
	s.mu.Unlock()
	s.saveCache(d)
	return s.Get(), nil
}

func (s *Service) SetCity(ctx context.Context, opt CityOption) (*Data, error) {
	if opt.Name == "" && opt.City == "" {
		return nil, errors.New("城市名称不能为空")
	}
	cur := s.store.GetSettings()
	if opt.Source == "qq" || opt.Province != "" {
		cur.WeatherProvince = strings.TrimSpace(opt.Province)
		cur.WeatherCity = strings.TrimSpace(opt.City)
		if cur.WeatherCity == "" {
			cur.WeatherCity = strings.TrimSpace(opt.Name)
		}
		cur.WeatherCounty = strings.TrimSpace(opt.County)
		cur.WeatherLat = 0
		cur.WeatherLon = 0
	} else {
		cur.WeatherProvince = ""
		cur.WeatherCounty = ""
		cur.WeatherCity = strings.TrimSpace(opt.Name)
		cur.WeatherLat = opt.Lat
		cur.WeatherLon = opt.Lon
	}
	if _, err := s.store.UpdateSettings(cur); err != nil {
		return nil, err
	}
	return s.Refresh(ctx)
}
