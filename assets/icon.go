// Package assets holds the app artwork used by native views.
package assets

import _ "embed"

// HeaderIcon is the original 128px PNG rendition (ic07) from app.icns.
//
//go:embed header-icon.png
var HeaderIcon []byte
