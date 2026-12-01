//go:build darwin && !ios

package fonts

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/ebitengine/purego"
)

const utf8Encoding = 0x08000100 // kCFStringEncodingUTF8

func platformFamilies() ([]string, error) {
	const frameworks = "/System/Library/Frameworks/"
	const flags = purego.RTLD_NOW | purego.RTLD_LOCAL
	ct, err := purego.Dlopen(frameworks+"CoreText.framework/CoreText", flags)
	if err != nil {
		return nil, fmt.Errorf("open CoreText: %w", err)
	}
	defer purego.Dlclose(ct)

	cf, err := purego.Dlopen(frameworks+"CoreFoundation.framework/CoreFoundation", flags)
	if err != nil {
		return nil, fmt.Errorf("open CoreFoundation: %w", err)
	}
	defer purego.Dlclose(cf)

	// CoreFoundation references are opaque pointers; CFIndex is a signed long
	// and Boolean is an unsigned char on macOS.
	var (
		copyFamilies  func() uintptr
		release       func(uintptr)
		arrayCount    func(uintptr) int
		arrayValue    func(uintptr, int) uintptr
		stringLength  func(uintptr) int
		maxStringSize func(int, uint32) int
		getCString    func(uintptr, *byte, int, uint32) uint8
	)
	for _, binding := range []struct {
		library uintptr
		name    string
		target  any
	}{
		{ct, "CTFontManagerCopyAvailableFontFamilyNames", &copyFamilies},
		{cf, "CFRelease", &release},
		{cf, "CFArrayGetCount", &arrayCount},
		{cf, "CFArrayGetValueAtIndex", &arrayValue},
		{cf, "CFStringGetLength", &stringLength},
		{cf, "CFStringGetMaximumSizeForEncoding", &maxStringSize},
		{cf, "CFStringGetCString", &getCString},
	} {
		symbol, err := purego.Dlsym(binding.library, binding.name)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", binding.name, err)
		}
		purego.RegisterFunc(binding.target, symbol)
	}

	array := copyFamilies()
	if array == 0 {
		return nil, fmt.Errorf("CoreText returned no font family array")
	}
	defer release(array)

	count := arrayCount(array)
	families := make([]string, 0, count)
	var buffer []byte
	for i := 0; i < count; i++ {
		// Array entries are borrowed and stay valid until the array is released.
		name := arrayValue(array, i)
		size := maxStringSize(stringLength(name), utf8Encoding) + 1 // NUL terminator
		if size <= 0 {
			return nil, fmt.Errorf("CoreFoundation could not size font family at index %d", i)
		}
		if len(buffer) < size {
			buffer = make([]byte, size)
		}
		if getCString(name, &buffer[0], len(buffer), utf8Encoding) == 0 {
			return nil, fmt.Errorf("CoreFoundation could not encode font family at index %d", i)
		}
		family, _, _ := bytes.Cut(buffer, []byte{0})
		if len(family) > 0 {
			families = append(families, string(family))
		}
	}

	slices.Sort(families)
	return slices.Compact(families), nil
}
