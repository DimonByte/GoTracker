package web

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

// assetVersion is the "?v=" on links to app.css, app.js, music.js, tv.js and share.js: the
// release plus a hash of their contents. Browsers keep those files for an
// hour, so with the release alone a rebuilt GoTracker could serve a new page
// with the old script (the player then had no controls until Shift+reload).
var assetVersion = sync.OnceValue(func() string {
	h := sha256.New()
	for _, name := range []string{"static/app.css", "static/app.js", "static/music.js", "static/tv.js", "static/share.js"} {
		if b, err := staticFS.ReadFile(name); err == nil {
			h.Write(b)
		}
	}
	return Version + "-" + hex.EncodeToString(h.Sum(nil))[:10]
})
