package api

import (
	"sync"
	"time"
)

type rateEntry struct {
	times    []time.Time
	lastSeen time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	entries   map[string]*rateEntry
	maxKeys   int
	now       func() time.Time
	lastSweep time.Time
}

func newRateLimiter(maxKeys int) *rateLimiter {
	if maxKeys <= 0 {
		maxKeys = 10000
	}
	return &rateLimiter{
		entries: map[string]*rateEntry{},
		maxKeys: maxKeys,
		now:     time.Now,
	}
}

func (rl *rateLimiter) sweepLocked(cutoff time.Time) {
	for k, e := range rl.entries {
		if e.lastSeen.Before(cutoff) {
			delete(rl.entries, k)
		}
	}
}

func (rl *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	now := rl.now()
	cutoff := now.Add(-window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	if rl.lastSweep.IsZero() || now.Sub(rl.lastSweep) >= time.Minute {
		sweepCutoff := now.Add(-time.Hour)
		if window > time.Hour {
			sweepCutoff = now.Add(-window)
		}
		rl.sweepLocked(sweepCutoff)
		rl.lastSweep = now
	}

	e := rl.entries[key]
	if e == nil {
		if len(rl.entries) >= rl.maxKeys {
			rl.sweepLocked(cutoff)
		}
		if len(rl.entries) >= rl.maxKeys {
			// Still full: evict the least recently used key.
			var oldestKey string
			var oldest time.Time
			for k, v := range rl.entries {
				if oldestKey == "" || v.lastSeen.Before(oldest) {
					oldestKey = k
					oldest = v.lastSeen
				}
			}
			if oldestKey != "" {
				delete(rl.entries, oldestKey)
			}
		}
		e = &rateEntry{}
		rl.entries[key] = e
	}

	kept := e.times[:0]
	for _, t := range e.times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	e.lastSeen = now
	if len(kept) >= limit {
		e.times = kept
		return false
	}
	e.times = append(kept, now)
	return true
}

func (rl *rateLimiter) size() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.entries)
}
