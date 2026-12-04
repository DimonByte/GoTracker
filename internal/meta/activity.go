package meta

import (
	"sync"
	"time"
)

// What GoTracker is fetching from the internet right now, for the activity
// icon in the top bar: requests to metadata sites and pictures being
// downloaded, by kind and by site.

var (
	actMu    sync.Mutex
	actKinds = map[string]int{}
	actHosts = map[string]int{}
	actLast  time.Time
)

// Begin counts one request as running; call the returned func when it ends.
func Begin(kind, host string) func() {
	actMu.Lock()
	actKinds[kind]++
	actHosts[host]++
	actLast = time.Now()
	actMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			actMu.Lock()
			if actKinds[kind]--; actKinds[kind] <= 0 {
				delete(actKinds, kind)
			}
			if actHosts[host]--; actHosts[host] <= 0 {
				delete(actHosts, host)
			}
			actLast = time.Now()
			actMu.Unlock()
		})
	}
}

// ActivityNow is what's running: counts by kind ("metadata", "pictures") and
// the sites being asked, and when that last changed.
func ActivityNow() (kinds map[string]int, hosts []string, last time.Time) {
	actMu.Lock()
	defer actMu.Unlock()
	kinds = map[string]int{}
	for k, v := range actKinds {
		kinds[k] = v
	}
	for h := range actHosts {
		hosts = append(hosts, h)
	}
	return kinds, hosts, actLast
}
