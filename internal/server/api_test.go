package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"jianli/internal/calendar"
	"jianli/internal/ics"
	"jianli/internal/netutil"
	"jianli/internal/store"
	"jianli/internal/updater"
)

func TestAPIAuthAndEndpoints(t *testing.T) {
	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	hs := calendar.NewHolidayService(st.CacheDir())
	mgr := ics.NewManager(st)
	srv, err := New(st, hs, mgr, nil, nil, nil, Callbacks{})
	if err != nil {
		t.Fatalf("New server failed: %v", err)
	}

	icsFeed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:e1\r\nDTSTART:20261222T120000Z\r\nDTEND:20261222T140000Z\r\nSUMMARY:测试赛程\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	}))
	defer icsFeed.Close()

	doReq := func(method, rawTarget, token string, body any) *Response {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		u, _ := url.Parse(rawTarget)
		hdrs := map[string]string{"content-type": "application/json"}
		if token != "" {
			hdrs["x-app-token"] = token
		}
		return srv.Dispatch(&Request{
			Method:   method,
			Path:     u.Path,
			RawQuery: u.RawQuery,
			Query:    u.Query(),
			Headers:  hdrs,
			Body:     b,
			Context:  context.Background(),
		})
	}

	if resp := doReq("GET", "/api/bootstrap", "", nil); resp.Status != 403 {
		t.Fatalf("expected 403 without token, got %d", resp.Status)
	}
	if resp := doReq("GET", "/api/bootstrap", "wrong", nil); resp.Status != 403 {
		t.Fatalf("expected 403 with bad token, got %d", resp.Status)
	}
	if resp := doReq("GET", "/api/bootstrap", srv.Token(), nil); resp.Status != 200 {
		t.Fatalf("expected 200 bootstrap, got %d: %s", resp.Status, string(resp.Body))
	}

	// Real TCP loopback verification via WinHTTP
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()
	if code, _, err := netutil.Fetch(context.Background(), addr+"api/bootstrap", 4096); err != nil || code != 403 {
		t.Fatalf("expected live TCP 403 without token, got code=%d err=%v", code, err)
	}

	// Todo create
	resp := doReq("POST", "/api/todos", srv.Token(), map[string]string{
		"date": "2026-12-22",
		"text": "吃汤圆",
		"time": "19:00",
	})
	if resp.Status != 201 {
		t.Fatalf("expected 201 create todo, got %d: %s", resp.Status, string(resp.Body))
	}
	var created store.Todo
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("decode todo failed: %v", err)
	}

	// Add subscription via real WinHTTP fetch
	respSub := doReq("POST", "/api/subscriptions", srv.Token(), map[string]string{
		"name":  "测试订阅",
		"url":   icsFeed.URL,
		"color": "#22C55E",
	})
	if respSub.Status != 201 {
		t.Fatalf("expected 201 create sub, got %d: %s", respSub.Status, string(respSub.Body))
	}

	// Month includes both todo & ICS event
	respM := doReq("GET", "/api/month?year=2026&month=12", srv.Token(), nil)
	if respM.Status != 200 {
		t.Fatalf("expected 200 month, got %d: %s", respM.Status, string(respM.Body))
	}
	var mv calendar.MonthView
	if err := json.Unmarshal(respM.Body, &mv); err != nil {
		t.Fatalf("decode month failed: %v", err)
	}
	found := false
	for _, d := range mv.Days {
		if d.Date == "2026-12-22" {
			found = true
			if len(d.Todos) != 1 || d.Todos[0].Text != "吃汤圆" {
				t.Fatalf("expected todo on 2026-12-22, got %+v", d.Todos)
			}
			if len(d.Events) != 1 || d.Events[0].Title != "测试赛程" {
				t.Fatalf("expected event on 2026-12-22, got %+v", d.Events)
			}
		}
	}
	if !found {
		t.Fatal("2026-12-22 missing in month response")
	}

	if del := doReq("DELETE", "/api/todos/"+created.ID, srv.Token(), nil); del.Status != 200 {
		t.Fatalf("expected 200 delete todo, got %d", del.Status)
	}
}

func TestSystemClockFormatAPI(t *testing.T) {
	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	hs := calendar.NewHolidayService(st.CacheDir())
	mgr := ics.NewManager(st)
	curFmt := "yyyy/M/d"
	curSec := false
	restarted := false
	srv, err := New(st, hs, mgr, nil, nil, nil, Callbacks{
		GetClockFormat: func(savedOrig string) ClockFormatInfo {
			orig := savedOrig
			if orig == "" {
				orig = curFmt
			}
			preset := "default"
			if curFmt == "yyyy-MM-dd ddd" {
				preset = "weekday"
			}
			return ClockFormatInfo{
				Preset:               preset,
				ShortDate:            curFmt,
				OrigShortDate:        orig,
				Preview:              "2026-12-22 周二",
				ShowSeconds:          curSec,
				SecondsLiveSupported: false,
			}
		},
		ApplyClockPreset: func(preset, savedOrig string) (ClockFormatInfo, string, error) {
			orig := savedOrig
			if orig == "" {
				orig = curFmt
			}
			if preset == "weekday" {
				curFmt = "yyyy-MM-dd ddd"
			} else {
				curFmt = orig
			}
			return ClockFormatInfo{
				Preset:               preset,
				ShortDate:            curFmt,
				OrigShortDate:        orig,
				Preview:              "2026-12-22 周二",
				ShowSeconds:          curSec,
				SecondsLiveSupported: false,
			}, orig, nil
		},
		ApplyTaskbarSeconds: func(enabled bool, savedOrig string) (ClockFormatInfo, error) {
			curSec = enabled
			orig := savedOrig
			if orig == "" {
				orig = curFmt
			}
			return ClockFormatInfo{
				Preset:               "default",
				ShortDate:            curFmt,
				OrigShortDate:        orig,
				Preview:              "2026-12-22",
				ShowSeconds:          curSec,
				SecondsLiveSupported: false,
			}, nil
		},
		RestartExplorer: func() error {
			restarted = true
			return nil
		},
	})
	if err != nil {
		t.Fatalf("New server failed: %v", err)
	}

	doReq := func(method, rawTarget string, body any) *Response {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		u, _ := url.Parse(rawTarget)
		return srv.Dispatch(&Request{
			Method:   method,
			Path:     u.Path,
			RawQuery: u.RawQuery,
			Query:    u.Query(),
			Headers:  map[string]string{"content-type": "application/json", "x-app-token": srv.Token()},
			Body:     b,
			Context:  context.Background(),
		})
	}

	boot := doReq("GET", "/api/bootstrap", nil)
	if boot.Status != 200 {
		t.Fatalf("bootstrap failed: %d", boot.Status)
	}
	var bootData map[string]any
	if err := json.Unmarshal(boot.Body, &bootData); err != nil {
		t.Fatalf("decode bootstrap failed: %v", err)
	}
	if _, ok := bootData["clockFormat"]; !ok {
		t.Fatal("bootstrap missing clockFormat")
	}

	putResp := doReq("PUT", "/api/system/clock-format", map[string]string{"preset": "weekday"})
	if putResp.Status != 200 {
		t.Fatalf("PUT clock-format failed: %d %s", putResp.Status, string(putResp.Body))
	}
	var info ClockFormatInfo
	if err := json.Unmarshal(putResp.Body, &info); err != nil {
		t.Fatalf("decode clock-format failed: %v", err)
	}
	if info.Preset != "weekday" || info.OrigShortDate != "yyyy/M/d" {
		t.Fatalf("unexpected clock format info: %+v", info)
	}
	if got := st.GetSettings().TaskbarClockOrigDate; got != "yyyy/M/d" {
		t.Fatalf("expected persisted TaskbarClockOrigDate=yyyy/M/d, got %q", got)
	}

	getResp := doReq("GET", "/api/system/clock-format", nil)
	if getResp.Status != 200 {
		t.Fatalf("GET clock-format failed: %d", getResp.Status)
	}

	secResp := doReq("PUT", "/api/system/clock-seconds", map[string]bool{"showSeconds": true})
	if secResp.Status != 200 {
		t.Fatalf("PUT clock-seconds failed: %d %s", secResp.Status, string(secResp.Body))
	}
	var secInfo ClockFormatInfo
	if err := json.Unmarshal(secResp.Body, &secInfo); err != nil {
		t.Fatalf("decode clock-seconds failed: %v", err)
	}
	if !secInfo.ShowSeconds || secInfo.SecondsLiveSupported {
		t.Fatalf("unexpected clock-seconds info: %+v", secInfo)
	}

	secOffResp := doReq("PUT", "/api/system/clock-seconds", map[string]bool{"showSeconds": false})
	if secOffResp.Status != 200 {
		t.Fatalf("PUT clock-seconds false failed: %d %s", secOffResp.Status, string(secOffResp.Body))
	}
	if err := json.Unmarshal(secOffResp.Body, &secInfo); err != nil {
		t.Fatalf("decode clock-seconds off failed: %v", err)
	}
	if secInfo.ShowSeconds {
		t.Fatalf("expected showSeconds=false, got %+v", secInfo)
	}

	restartResp := doReq("POST", "/api/system/restart-explorer", nil)
	if restartResp.Status != 200 || !restarted {
		t.Fatalf("POST restart-explorer failed: status=%d restarted=%v body=%s", restartResp.Status, restarted, string(restartResp.Body))
	}
}

func TestAutoTimeSyncAPI(t *testing.T) {
	st, err := store.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	hs := calendar.NewHolidayService(st.CacheDir())
	mgr := ics.NewManager(st)
	failNext := true
	calledVal := false
	srv, err := New(st, hs, mgr, nil, nil, nil, Callbacks{
		SetAutoTimeSync: func(enabled bool) error {
			if failNext {
				return errors.New("已取消管理员授权")
			}
			calledVal = enabled
			return nil
		},
	})
	if err != nil {
		t.Fatalf("New server failed: %v", err)
	}

	doReq := func(method, rawTarget string, body any) *Response {
		b, _ := json.Marshal(body)
		u, _ := url.Parse(rawTarget)
		return srv.Dispatch(&Request{
			Method:   method,
			Path:     u.Path,
			RawQuery: u.RawQuery,
			Query:    u.Query(),
			Headers:  map[string]string{"content-type": "application/json", "x-app-token": srv.Token()},
			Body:     b,
			Context:  context.Background(),
		})
	}

	// Failure / cancel must not persist AutoTimeSync = true
	respFail := doReq("PUT", "/api/time/auto", map[string]bool{"enabled": true})
	if respFail.Status != 400 {
		t.Fatalf("expected 400 on cancel, got %d %s", respFail.Status, string(respFail.Body))
	}
	if st.GetSettings().AutoTimeSync {
		t.Fatal("expected AutoTimeSync to stay false after failure")
	}

	// Success persists AutoTimeSync = true
	failNext = false
	respOK := doReq("PUT", "/api/time/auto", map[string]bool{"enabled": true})
	if respOK.Status != 200 || !calledVal || !st.GetSettings().AutoTimeSync {
		t.Fatalf("expected 200 and AutoTimeSync=true, got status=%d called=%v saved=%v body=%s",
			respOK.Status, calledVal, st.GetSettings().AutoTimeSync, string(respOK.Body))
	}
}

func TestUpdaterAPI(t *testing.T) {
	st, err := store.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	hs := calendar.NewHolidayService(st.CacheDir())
	mgr := ics.NewManager(st)
	var openedURL string
	srv, err := New(st, hs, mgr, nil, nil, nil, Callbacks{
		OpenURL: func(rawURL string) error {
			openedURL = rawURL
			return nil
		},
	})
	if err != nil {
		t.Fatalf("New server failed: %v", err)
	}

	doReq := func(method, rawTarget string) *Response {
		u, _ := url.Parse(rawTarget)
		return srv.Dispatch(&Request{
			Method:  method,
			Path:    u.Path,
			Headers: map[string]string{"x-app-token": srv.Token()},
			Context: context.Background(),
		})
	}

	// Without updater service attached
	if resp := doReq("POST", "/api/update/check"); resp.Status != 500 {
		t.Fatalf("expected 500 when updater is nil, got %d", resp.Status)
	}

	srv.SetUpdater(updater.NewService(AppVersion, nil))

	respStatus := doReq("GET", "/api/update/status")
	if respStatus.Status != 200 {
		t.Fatalf("expected 200 /api/update/status, got %d", respStatus.Status)
	}
	var ust updater.Status
	if err := json.Unmarshal(respStatus.Body, &ust); err != nil {
		t.Fatalf("unmarshal update status failed: %v", err)
	}
	if ust.CurrentVersion != AppVersion || ust.State != "idle" {
		t.Fatalf("unexpected initial update status: %+v", ust)
	}

	// Bootstrap includes update object
	respBoot := doReq("GET", "/api/bootstrap")
	if respBoot.Status != 200 {
		t.Fatalf("expected 200 /api/bootstrap, got %d", respBoot.Status)
	}
	var boot map[string]any
	if err := json.Unmarshal(respBoot.Body, &boot); err != nil || boot["update"] == nil {
		t.Fatalf("expected bootstrap to include update field, err=%v", err)
	}

	// Apply without available update returns 400
	if resp := doReq("POST", "/api/update/apply"); resp.Status != 400 {
		t.Fatalf("expected 400 apply with no update, got %d: %s", resp.Status, string(resp.Body))
	}

	// Open release page delegates to OpenURL callback
	respOpen := doReq("POST", "/api/update/open-release")
	if respOpen.Status != 200 || openedURL != updater.ReleasesPageURL {
		t.Fatalf("expected 200 open-release to %s, got status=%d url=%q", updater.ReleasesPageURL, respOpen.Status, openedURL)
	}
}
