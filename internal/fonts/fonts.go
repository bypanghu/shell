// Package fonts lists the font families available for selection.
package fonts

// Families returns a sorted, duplicate-free list of font family names.
// On macOS it queries CoreText for the families available to the process.
// On other platforms it returns the generic "monospace" family without
// attempting to enumerate installed fonts.
func Families() ([]string, error) {
	return platformFamilies()
}
