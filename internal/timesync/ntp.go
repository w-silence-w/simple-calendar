package timesync

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

const (
	ntpEpochOffset      = 2208988800 // seconds between 1900-01-01 and 1970-01-01
	AutoSyncThresholdMs = 500        // only auto-adjust system clock when |offset| >= 500ms
)

// ShouldAutoApplyOffset reports whether an NTP offset is large enough to warrant an automatic clock adjustment.
func ShouldAutoApplyOffset(offsetMs int64) bool {
	return offsetMs >= AutoSyncThresholdMs || offsetMs <= -AutoSyncThresholdMs
}

var defaultServers = []string{
	"ntp.aliyun.com:123",
	"ntp.tencent.com:123",
	"cn.pool.ntp.org:123",
	"time.windows.com:123",
}

// Status describes the latest NTP check result.
type Status struct {
	Server            string    `json:"server,omitempty"`
	OffsetMs          int64     `json:"offsetMs"`
	RTTMs             int64     `json:"rttMs"`
	NetworkTime       time.Time `json:"networkTime,omitempty"`
	CheckedAt         time.Time `json:"checkedAt,omitempty"`
	Error             string    `json:"error,omitempty"`
	IsElevated        bool      `json:"isElevated"`
	AutoTaskInstalled bool      `json:"autoTaskInstalled"`
}

func toNTPTimestamp(t time.Time) (secs, frac uint32) {
	secs = uint32(t.Unix() + ntpEpochOffset)
	frac = uint32((uint64(t.Nanosecond()) << 32) / 1e9)
	return secs, frac
}

func fromNTPTimestamp(secs, frac uint32) time.Time {
	unixSecs := int64(secs) - ntpEpochOffset
	nanos := (int64(frac) * 1e9) >> 32
	return time.Unix(unixSecs, nanos).UTC()
}

// computeOffset calculates clock offset (network - local) and round-trip time from SNTP t1..t4.
func computeOffset(t1, t2, t3, t4 time.Time) (offset, rtt time.Duration) {
	offset = (t2.Sub(t1) + t3.Sub(t4)) / 2
	rtt = t4.Sub(t1) - t3.Sub(t2)
	if rtt < 0 {
		rtt = 0
	}
	return offset, rtt
}

func querySingle(ctx context.Context, addr string) (Status, error) {
	deadline := time.Now().Add(3 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.DialContext(ctx, "udp", addr)
	if err != nil {
		return Status{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)

	var req [48]byte
	req[0] = 0x1B // LI=0, VN=3, Mode=3 (Client)
	t1 := time.Now().UTC()
	s1, f1 := toNTPTimestamp(t1)
	binary.BigEndian.PutUint32(req[40:44], s1)
	binary.BigEndian.PutUint32(req[44:48], f1)

	if _, err := conn.Write(req[:]); err != nil {
		return Status{}, err
	}

	var resp [48]byte
	n, err := conn.Read(resp[:])
	t4 := time.Now().UTC()
	if err != nil {
		return Status{}, err
	}
	if n < 48 {
		return Status{}, errors.New("NTP 响应长度不足")
	}

	t2 := fromNTPTimestamp(binary.BigEndian.Uint32(resp[32:36]), binary.BigEndian.Uint32(resp[36:40]))
	t3 := fromNTPTimestamp(binary.BigEndian.Uint32(resp[40:44]), binary.BigEndian.Uint32(resp[44:48]))
	if binary.BigEndian.Uint32(resp[40:44]) == 0 {
		return Status{}, errors.New("NTP 响应时间戳无效")
	}
	offset, rtt := computeOffset(t1, t2, t3, t4)
	netNow := t4.Add(offset)
	return Status{
		Server:      addr,
		OffsetMs:    offset.Milliseconds(),
		RTTMs:       rtt.Milliseconds(),
		NetworkTime: netNow,
		CheckedAt:   time.Now(),
	}, nil
}

// Query tries default Chinese/global NTP servers in order and returns the first valid result.
func Query(ctx context.Context) (Status, error) {
	var lastErr error
	for _, srv := range defaultServers {
		select {
		case <-ctx.Done():
			return Status{Error: ctx.Err().Error()}, ctx.Err()
		default:
		}
		st, err := querySingle(ctx, srv)
		if err == nil {
			return st, nil
		}
		lastErr = err
	}
	return Status{Error: fmt.Sprintf("NTP 查询失败: %v", lastErr), CheckedAt: time.Now()}, lastErr
}

// Service caches the latest NTP status for fast UI reads.
type Service struct {
	mu                sync.RWMutex
	status            Status
	isElevated        bool
	autoTaskInstalled bool
}

func NewService() *Service {
	elevated := IsElevated()
	taskOK := IsAutoNTPTaskInstalled()
	return &Service{
		isElevated:        elevated,
		autoTaskInstalled: taskOK,
		status: Status{
			IsElevated:        elevated,
			AutoTaskInstalled: taskOK,
		},
	}
}

func (s *Service) decorateLocked(st Status) Status {
	st.IsElevated = s.isElevated
	st.AutoTaskInstalled = s.autoTaskInstalled
	return st
}

// RefreshPrivilegeState updates the cached elevation and scheduled task installation flags.
func (s *Service) RefreshPrivilegeState() {
	elevated := IsElevated()
	taskOK := IsAutoNTPTaskInstalled()
	s.mu.Lock()
	s.isElevated = elevated
	s.autoTaskInstalled = taskOK
	s.status = s.decorateLocked(s.status)
	s.mu.Unlock()
}

func (s *Service) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.decorateLocked(s.status)
}

func (s *Service) Check(ctx context.Context) (Status, error) {
	st, err := Query(ctx)
	s.mu.Lock()
	st = s.decorateLocked(st)
	s.status = st
	s.mu.Unlock()
	return st, err
}

func (s *Service) SyncSystemClock(ctx context.Context) (Status, error) {
	st, err := SyncSystemClockElevated(ctx)
	s.mu.Lock()
	if !st.CheckedAt.IsZero() {
		st = s.decorateLocked(st)
		s.status = st
	} else {
		st = s.decorateLocked(st)
	}
	s.mu.Unlock()
	return st, err
}

// AutoSyncIfNeeded queries NTP and silently adjusts the system clock if running elevated and |offset| >= AutoSyncThresholdMs.
func (s *Service) AutoSyncIfNeeded(ctx context.Context) (Status, bool, error) {
	st, err := Query(ctx)
	if err != nil {
		s.mu.Lock()
		st = s.decorateLocked(st)
		s.status = st
		s.mu.Unlock()
		return st, false, err
	}

	applied := false
	if IsElevated() && ShouldAutoApplyOffset(st.OffsetMs) {
		if applyErr := ApplySystemTime(st.NetworkTime.UTC()); applyErr == nil {
			applied = true
			if after, err2 := Query(ctx); err2 == nil {
				st = after
			} else {
				st.OffsetMs = 0
				st.Error = ""
				st.CheckedAt = time.Now()
			}
		}
	}

	s.mu.Lock()
	st = s.decorateLocked(st)
	s.status = st
	s.mu.Unlock()
	return st, applied, nil
}
