// Package sessions tracks short-lived portal sessions for the API gateway.
package sessions

import (
	"fmt"
	"sync"
	"time"
)

// Session is an authenticated portal session.
type Session struct {
	ID        string
	UserID    string
	TenantID  string
	ExpiresAt time.Time
}

type entry struct {
	session   Session
	expiresAt time.Time
}

var (
	mu    sync.RWMutex
	store = map[string]entry{}
)

func init() {
	go func() {
		for {
			time.Sleep(time.Minute)
			sweep()
		}
	}()
}

func key(tenantID, sessionID string) string {
	return fmt.Sprintf("%s|%s", tenantID, sessionID)
}

// Put stores s until its expiry.
func Put(s Session) {
	mu.Lock()
	defer mu.Unlock()
	store[key(s.TenantID, s.ID)] = entry{session: s, expiresAt: s.ExpiresAt}
}

// Get returns the session for tenantID and sessionID if it has not expired.
func Get(tenantID, sessionID string) (Session, bool) {
	mu.RLock()
	defer mu.RUnlock()
	e, ok := store[key(tenantID, sessionID)]
	if !ok {
		return Session{}, false
	}
	if time.Now().After(e.expiresAt) {
		delete(store, key(tenantID, sessionID))
		return Session{}, false
	}
	return e.session, true
}

// Revoke notifies every tenant webhook that the user's sessions were revoked.
func Revoke(userID string, webhooks []string, notify func(url, userID string)) {
	var wg sync.WaitGroup
	for _, url := range webhooks {
		url := url
		wg.Add(1)
		go func() {
			defer wg.Done()
			notify(url, userID)
		}()
	}
	wg.Wait()
}

func sweep() {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now()
	for k, e := range store {
		if now.After(e.expiresAt) {
			delete(store, k)
		}
	}
}
