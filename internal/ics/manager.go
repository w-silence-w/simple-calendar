package ics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"jianli/internal/calendar"
	"jianli/internal/netutil"
	"jianli/internal/store"
)

const maxICSBytes = 10 << 20 // 10 MB

type Manager struct {
	mu     sync.RWMutex
	store  *store.Store
	events map[string][]CachedEvent // subID -> parsed events
	fetch  netutil.FetchFunc
}

func NewManager(st *store.Store) *Manager {
	m := &Manager{
		store:  st,
		events: make(map[string][]CachedEvent),
		fetch:  netutil.Fetch,
	}
	m.loadAllCaches()
	return m
}

func (m *Manager) loadAllCaches() {
	subs := m.store.ListSubscriptions()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, sub := range subs {
		data, err := os.ReadFile(m.store.CachePath("ics-" + sub.ID + ".json"))
		if err != nil {
			continue
		}
		var evs []CachedEvent
		if err := json.Unmarshal(data, &evs); err == nil {
			m.events[sub.ID] = evs
		}
	}
}

func (m *Manager) saveCache(subID string, evs []CachedEvent) {
	data, err := json.Marshal(evs)
	if err != nil {
		return
	}
	_ = os.WriteFile(m.store.CachePath("ics-"+subID+".json"), data, 0o644)
}

func NormalizeURL(raw string) (string, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false, errors.New("订阅链接不能为空")
	}
	wasWebcal := false
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "webcal://") {
		raw = "https://" + raw[len("webcal://"):]
		wasWebcal = true
	} else if strings.HasPrefix(lower, "webcals://") {
		raw = "https://" + raw[len("webcals://"):]
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false, errors.New("请输入有效的 http://、https:// 或 webcal:// 链接")
	}
	return u.String(), wasWebcal, nil
}

func (m *Manager) fetchAndParse(ctx context.Context, rawURL string) ([]CachedEvent, error) {
	normalized, wasWebcal, err := NormalizeURL(rawURL)
	if err != nil {
		return nil, err
	}
	evs, err := m.fetchSingle(ctx, normalized)
	if err != nil && wasWebcal && strings.HasPrefix(normalized, "https://") {
		// Fallback to http:// for legacy webcal:// feeds without TLS
		httpURL := "http://" + normalized[len("https://"):]
		if evs2, err2 := m.fetchSingle(ctx, httpURL); err2 == nil {
			return evs2, nil
		}
	}
	return evs, err
}

func (m *Manager) fetchSingle(ctx context.Context, targetURL string) ([]CachedEvent, error) {
	status, body, err := m.fetch(ctx, targetURL, maxICSBytes)
	if err != nil {
		return nil, fmt.Errorf("网络请求失败: %w", err)
	}
	if status != 200 {
		return nil, fmt.Errorf("服务器返回 HTTP %d", status)
	}
	evs, err := Parse(string(body), time.Now())
	if err != nil {
		return nil, fmt.Errorf("ICS 解析失败: %w", err)
	}
	return evs, nil
}

func (m *Manager) AddSubscription(ctx context.Context, name, rawURL, color string) (store.Subscription, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return store.Subscription{}, errors.New("订阅名称不能为空")
	}
	if _, _, err := NormalizeURL(rawURL); err != nil {
		return store.Subscription{}, err
	}
	if strings.TrimSpace(color) == "" {
		color = "#4F9DFF"
	}

	evs, err := m.fetchAndParse(ctx, rawURL)
	if err != nil {
		return store.Subscription{}, err
	}

	now := time.Now()
	sub, err := m.store.AddSubscription(store.Subscription{
		Name:       name,
		URL:        strings.TrimSpace(rawURL),
		Color:      strings.TrimSpace(color),
		Enabled:    true,
		LastSync:   &now,
		LastError:  "",
		EventCount: len(evs),
	})
	if err != nil {
		return store.Subscription{}, err
	}

	m.mu.Lock()
	m.events[sub.ID] = evs
	m.mu.Unlock()
	m.saveCache(sub.ID, evs)
	return sub, nil
}

func (m *Manager) UpdateSubscription(id string, patch store.SubscriptionPatch) (store.Subscription, error) {
	return m.store.UpdateSubscription(id, func(sub *store.Subscription) error {
		if patch.Name != nil {
			n := strings.TrimSpace(*patch.Name)
			if n == "" {
				return errors.New("订阅名称不能为空")
			}
			sub.Name = n
		}
		if patch.URL != nil {
			u := strings.TrimSpace(*patch.URL)
			if _, _, err := NormalizeURL(u); err != nil {
				return err
			}
			sub.URL = u
		}
		if patch.Color != nil && strings.TrimSpace(*patch.Color) != "" {
			sub.Color = strings.TrimSpace(*patch.Color)
		}
		if patch.Enabled != nil {
			sub.Enabled = *patch.Enabled
		}
		return nil
	})
}

func (m *Manager) DeleteSubscription(id string) error {
	if err := m.store.DeleteSubscription(id); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.events, id)
	m.mu.Unlock()
	return nil
}

func (m *Manager) SyncSubscription(ctx context.Context, id string) (store.Subscription, error) {
	sub, err := m.store.GetSubscription(id)
	if err != nil {
		return store.Subscription{}, err
	}
	evs, fetchErr := m.fetchAndParse(ctx, sub.URL)
	now := time.Now()
	if fetchErr != nil {
		updated, _ := m.store.UpdateSubscription(id, func(s *store.Subscription) error {
			s.LastError = fetchErr.Error()
			return nil
		})
		return updated, fetchErr
	}

	m.mu.Lock()
	m.events[id] = evs
	m.mu.Unlock()
	m.saveCache(id, evs)

	return m.store.UpdateSubscription(id, func(s *store.Subscription) error {
		s.LastSync = &now
		s.LastError = ""
		s.EventCount = len(evs)
		return nil
	})
}

func (m *Manager) SyncAll(ctx context.Context) (int, error) {
	subs := m.store.ListSubscriptions()
	synced := 0
	var firstErr error
	for _, sub := range subs {
		if !sub.Enabled {
			continue
		}
		if _, err := m.SyncSubscription(ctx, sub.ID); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			synced++
		}
	}
	return synced, firstErr
}

func (m *Manager) EventsForRange(startDate, endDate string) map[string][]calendar.EventView {
	subs := m.store.ListSubscriptions()
	out := make(map[string][]calendar.EventView)

	m.mu.RLock()
	for _, sub := range subs {
		if !sub.Enabled {
			continue
		}
		evs, ok := m.events[sub.ID]
		if !ok || len(evs) == 0 {
			continue
		}
		ExpandToDates(sub.Name, sub.ID, sub.Color, evs, startDate, endDate, out)
	}
	m.mu.RUnlock()

	for k := range out {
		evs := out[k]
		sort.SliceStable(evs, func(i, j int) bool {
			if evs[i].AllDay != evs[j].AllDay {
				return evs[i].AllDay
			}
			if evs[i].StartTime != evs[j].StartTime {
				return evs[i].StartTime < evs[j].StartTime
			}
			return evs[i].Title < evs[j].Title
		})
		out[k] = evs
	}
	return out
}
