//go:build !darwin

package workspace

// The menu bar icon is a macOS feature and its preference is offered only
// there: nothing shows or needs removing on other systems.
func (w *workspace) applyMenuBarIcon() error { return nil }

func (w *workspace) closeMenuBarIcon() {}
