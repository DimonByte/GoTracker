package web

// What GoTracker keeps and sends, and the terms of each online service:
// shown on the first setup page and Settings → Privacy. A metadata provider
// that is off can only be turned on after its terms are agreed to (once per
// server for an admin, once per account for everyone else).

import (
	"strconv"
	"strings"
	"time"

	"gotracker/internal/meta"
)

// providerService maps a provider key to its name on the services list,
// where the two differ.
var providerService = map[string]string{"jikan": "Jikan"}

// serviceFor finds the services-list entry of a metadata provider (nil when
// it isn't an online service, such as a folder on this computer).
func serviceFor(key, name string) *dataService {
	if n, ok := providerService[key]; ok {
		name = n
	}
	for i := range dataServices {
		if strings.EqualFold(dataServices[i].Name, name) {
			return &dataServices[i]
		}
	}
	return nil
}

// termsFor is the template's way to it: by provider key.
func (s *Server) termsFor(key string) *dataService {
	for _, x := range meta.ExtraSources() {
		if x.Key == key {
			return serviceFor(key, x.Name)
		}
	}
	p := s.Reg.Get(key)
	if p == nil {
		return nil
	}
	if x, ok := p.(interface{ Local() string }); ok && x.Local() != "" {
		return nil
	}
	return serviceFor(key, p.Name())
}

// termsAgreedKey is where an agreement is kept: uid 0 is the server's (admins).
func termsAgreedKey(uid int64, key string) string {
	if uid == 0 {
		return "terms_agreed_" + key
	}
	return "terms_agreed_u" + strconv.FormatInt(uid, 10) + "_" + key
}

// siteKeys are the keys of every site with an on/off switch: the providers and
// the sites that only add something to titles.
func (s *Server) siteKeys() []string {
	var out []string
	for _, p := range s.Reg.All() {
		out = append(out, p.Key())
	}
	for _, x := range meta.ExtraSources() {
		out = append(out, x.Key)
	}
	return out
}

// mayTurnOn says whether a provider that is off may be turned on now: it has
// no terms to agree to, they were agreed to before, or the form says they
// were just now (and that's written down).
func (s *Server) mayTurnOn(uid int64, key string, agreed bool) bool {
	if s.termsFor(key) == nil {
		return true
	}
	k := termsAgreedKey(uid, key)
	if s.Store.GetSetting(k) != "" {
		return true
	}
	if !agreed {
		return false
	}
	_ = s.Store.SetSetting(k, time.Now().UTC().Format(time.RFC3339))
	return true
}

// licenceAccepted records that the first admin accepted GoTracker's licence.
func (s *Server) licenceAccepted() {
	_ = s.Store.SetSetting("license_accepted", Version+" "+time.Now().UTC().Format(time.RFC3339))
}
