package weather

import (
	"context"
	"strings"
	"testing"
	"time"

	"jianli/internal/store"
)

func TestNormalizeChineseCity(t *testing.T) {
	cases := map[string]string{
		"内江市":  "内江",
		"成都市":  "成都",
		"资中县":  "资中",
		"海淀区":  "海淀",
		"北京":   "北京",
		"四川省":  "四川",
	}
	for in, want := range cases {
		if got := NormalizeChineseCity(in); got != want {
			t.Fatalf("NormalizeChineseCity(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDescribeQQIcons(t *testing.T) {
	cases := map[string]string{
		"雨夹雪":  "sleet",
		"暴雨":   "heavy-rain",
		"大雨":   "heavy-rain",
		"沙尘暴":  "dust",
		"浮尘":   "dust",
		"雾霾":   "fog",
		"雷阵雨":  "thunder",
		"小雪":   "snow",
		"小雨":   "rain",
		"多云":   "partly",
		"阴":    "cloud",
		"晴":    "sun",
	}
	for in, want := range cases {
		if got := DescribeQQ(in); got != want {
			t.Fatalf("DescribeQQ(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQQWeatherSearchAndForecast(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	todayCompact := time.Now().Format("20060102")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")

	st, err := store.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	svc := NewService(st)
	svc.fetch = func(_ context.Context, rawURL string, _ int64) (int, []byte, error) {
		if strings.Contains(rawURL, "wis.qq.com/city/like") {
			return 200, []byte(`{"status":200,"message":"ok","data":{"101271201":"四川, 内江","101271204":"四川, 内江, 资中"}}`), nil
		}
		if strings.Contains(rawURL, "wis.qq.com/weather/common") {
			return 200, []byte(`{"status":200,"data":{
				"air":{"aqi":60,"aqi_level":2,"aqi_name":"良","pm25":"40"},
				"observe":{"degree":"8","humidity":"64","weather":"多云","weather_code":"01","wind_direction_name":"东北风","wind_power":"3-4"},
				"forecast_24h":{
					"1":{"time":"` + today + `","day_weather":"阴","day_weather_code":"02","min_degree":"4","max_degree":"9","aqi":60,"aqi_name":"良"},
					"2":{"time":"` + tomorrow + `","day_weather":"小雨","day_weather_code":"07","min_degree":"5","max_degree":"11","aqi":42,"aqi_name":"优"}
				},
				"rise":{
					"0":{"time":"` + todayCompact + `","sunrise":"07:57","sunset":"18:07"}
				}
			}}`), nil
		}
		return 404, nil, nil
	}

	cities, err := svc.SearchCities(context.Background(), "内江市")
	if err != nil {
		t.Fatalf("SearchCities failed: %v", err)
	}
	if len(cities) != 2 || cities[0].Name != "内江" || cities[0].Province != "四川" || cities[1].County != "资中" {
		t.Fatalf("unexpected cities: %+v", cities)
	}

	data, err := svc.SetCity(context.Background(), cities[0])
	if err != nil {
		t.Fatalf("SetCity failed: %v", err)
	}
	if data.City != "内江" || data.Temp != 8 || data.Icon != "partly" || data.AQI != 60 || data.AQIName != "良" || data.PM25 != 40 {
		t.Fatalf("unexpected weather data: %+v", data)
	}
	if data.Sunrise != "07:57" || data.Sunset != "18:07" {
		t.Fatalf("expected sunrise/sunset 07:57/18:07, got %q/%q", data.Sunrise, data.Sunset)
	}
	if data.FeelsLike >= data.Temp {
		t.Fatalf("expected windy 8C feelsLike < 8, got %v", data.FeelsLike)
	}
	if len(data.Daily) != 2 || data.Daily[1].Icon != "rain" || data.Daily[1].AQIName != "优" {
		t.Fatalf("unexpected daily forecast: %+v", data.Daily)
	}
}

func TestFeelsLikeAndWindHelpers(t *testing.T) {
	if got := WindPowerToMS("3-4"); got < 5.4 || got > 5.7 {
		t.Fatalf("WindPowerToMS(3-4) = %v, want ~5.55", got)
	}
	if got := WindPowerToMS("<3"); got != 1.5 {
		t.Fatalf("WindPowerToMS(<3) = %v, want 1.5", got)
	}
	if got := WindPowerToMS("微风"); got != 1.5 {
		t.Fatalf("WindPowerToMS(微风) = %v, want 1.5", got)
	}
	if got := WindPowerToMS("5"); got != 9.3 {
		t.Fatalf("WindPowerToMS(5) = %v, want 9.3", got)
	}
	if got := WindPowerToMS(""); got != 1.5 {
		t.Fatalf("WindPowerToMS('') = %v, want 1.5", got)
	}

	if cold := CalcFeelsLike(6, 70, 5.55); cold >= 6 {
		t.Fatalf("expected cold windy feelsLike < 6, got %v", cold)
	}
	if hot := CalcFeelsLike(35, 70, 1.0); hot <= 35 {
		t.Fatalf("expected hot humid feelsLike > 35, got %v", hot)
	}

	if got := extractHHMM("07:57"); got != "07:57" {
		t.Fatalf("extractHHMM(07:57) = %q", got)
	}
	if got := extractHHMM("2026-12-22T18:07"); got != "18:07" {
		t.Fatalf("extractHHMM(ISO) = %q", got)
	}
}

func TestQQWeatherAlarmsAndObserveTime(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	todayCompact := time.Now().Format("20060102")

	st, err := store.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	svc := NewService(st)

	var alarmJSON string
	svc.fetch = func(_ context.Context, rawURL string, _ int64) (int, []byte, error) {
		if strings.Contains(rawURL, "wis.qq.com/weather/common") {
			return 200, []byte(`{"status":200,"data":{
				"air":{"aqi":55,"aqi_level":2,"aqi_name":"良","pm25":"32"},
				"observe":{"degree":"37","humidity":"58","weather":"晴","weather_code":"00","wind_direction_name":"东南风","wind_power":"3-4","update_time":"202607201345"},
				"forecast_24h":{
					"1":{"time":"` + today + `","day_weather":"晴","day_weather_code":"00","min_degree":"28","max_degree":"39","aqi":65,"aqi_name":"良"}
				},
				"rise":{
					"0":{"time":"` + todayCompact + `","sunrise":"06:10","sunset":"20:05"}
				},
				"alarm":` + alarmJSON + `
			}}`), nil
		}
		return 404, nil, nil
	}

	// Map-format alarms with duplicate 高温橙色预警
	alarmJSON = `{
		"0":{"type_name":"高温橙色预警","level_name":"橙色","update_time":"2026-07-20 13:10:00","detail":"预计今日最高气温将升至37℃以上"},
		"1":{"type_name":"台风","level_name":"红色","title":"台风红色预警","update_time":"2026-07-20 12:30:00","detail":"台风即将登陆，请做好防台防汛准备"},
		"2":{"type_name":"大风","level_name":"蓝色","update_time":"202607201100","detail":"阵风可达7级"},
		"3":{"type_name":"高温","level_name":"橙色","update_time":"2026-07-20 13:20:00","detail":"最新高温橙色预警详情"}
	}`
	data, err := svc.SetCity(context.Background(), CityOption{Source: "qq", Name: "深圳", Province: "广东", City: "深圳"})
	if err != nil {
		t.Fatalf("SetCity failed: %v", err)
	}
	if data.ObserveTime != "2026-07-20 13:45" {
		t.Fatalf("expected observeTime 2026-07-20 13:45, got %q", data.ObserveTime)
	}
	if len(data.Alerts) != 3 {
		t.Fatalf("expected 3 deduplicated alerts, got %d: %+v", len(data.Alerts), data.Alerts)
	}
	if data.Alerts[0].Level != "red" || data.Alerts[0].Type != "台风" || data.Alerts[0].Title != "台风红色预警" {
		t.Fatalf("unexpected alert[0]: %+v", data.Alerts[0])
	}
	if data.Alerts[1].Level != "orange" || data.Alerts[1].Type != "高温" || data.Alerts[1].UpdateTime != "2026-07-20 13:20" || data.Alerts[1].Detail != "最新高温橙色预警详情" {
		t.Fatalf("unexpected alert[1]: %+v", data.Alerts[1])
	}
	if data.Alerts[2].Level != "blue" || data.Alerts[2].Type != "大风" || data.Alerts[2].UpdateTime != "2026-07-20 11:00" {
		t.Fatalf("unexpected alert[2]: %+v", data.Alerts[2])
	}

	// Empty array and empty object should return zero alerts cleanly
	for _, empty := range []string{`[]`, `{}`, `null`} {
		alarmJSON = empty
		data, err = svc.Refresh(context.Background())
		if err != nil {
			t.Fatalf("Refresh with alarm=%s failed: %v", empty, err)
		}
		if len(data.Alerts) != 0 {
			t.Fatalf("expected 0 alerts for alarm=%s, got %+v", empty, data.Alerts)
		}
	}
}
