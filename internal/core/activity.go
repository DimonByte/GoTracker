package core

import (
	"sync"
	"time"
)

// What GoTracker is busy with right now, for the activity window in the top
// bar: requests to metadata sites, pictures being downloaded, database
// backups… counted by kind (and by site, for requests).

var (
	actMu    sync.Mutex
	actKinds = map[string]int{}
	actHosts = map[string]int{}
	actLast  time.Time
)

// Begin counts one piece of work of a kind ("metadata", "pictures",
// "backup"…) as running; call the returned func when it ends. host may be "".
func Begin(kind, host string) func() {
	actMu.Lock()
	actKinds[kind]++
	if host != "" {
		actHosts[host]++
	}
	actLast = time.Now()
	actMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			actMu.Lock()
			if actKinds[kind]--; actKinds[kind] <= 0 {
				delete(actKinds, kind)
			}
			if host != "" {
				if actHosts[host]--; actHosts[host] <= 0 {
					delete(actHosts, host)
				}
			}
			actLast = time.Now()
			actMu.Unlock()
		})
	}
}

// ActivityNow is what's running: counts by kind, the sites being asked, and
// when that last changed.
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
