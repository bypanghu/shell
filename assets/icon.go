// Package assets holds the app artwork used by native views.
package assets

import _ "embed"

// HeaderIcon is the original 128px PNG rendition (ic07) from app.icns.
//
//go:embed app.png
var HeaderIcon []byte

// MenuBarIcon is the 36px (18pt at 2x) template for the macOS menu bar:
// black on transparent, so the system tints it like its own icons.
//
//go:embed menubar.png
var MenuBarIcon []byte
