//go:build !darwin || ios

package fonts

func platformFamilies() ([]string, error) {
	return []string{"monospace"}, nil
}
