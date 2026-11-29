// Package providers loads every data provider that lives in its own folder.
// Each sub-package registers itself with meta.Register in an init function;
// importing this package (the web server does) is all it takes.
//
// To add a provider, copy one of the folders (mangabaka is the smallest),
// change the Key/Name/Types and the two calls, and add its import below.
package providers

import (
	_ "gotracker/internal/providers/mangabaka" // manga
	_ "gotracker/internal/providers/trakt"     // movies, TV
)
