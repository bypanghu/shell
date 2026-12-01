//go:build darwin && !ios

package auth

import (
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// PromptPassword shows an AppKit sheet on the main thread. NSGo's development
// snapshots may expose its input values even when masked; NSSecureTextField
// intentionally keeps plaintext outside that view tree.
func PromptPassword(done func([]byte, error)) error {
	if objc.Send[bool](objc.ID(objc.GetClass("NSThread")), objc.RegisterName("isMainThread")) {
		return showPasswordSheet(done)
	}
	queue := objc.ID(objc.GetClass("NSOperationQueue")).Send(objc.RegisterName("mainQueue"))
	if queue == 0 {
		return ErrUnavailable
	}
	op := objc.NewBlock(func(_ objc.Block) {
		if err := showPasswordSheet(done); err != nil {
			done(nil, err)
		}
	})
	queue.Send(objc.RegisterName("addOperationWithBlock:"), op)
	op.Release()
	return nil
}

func showPasswordSheet(done func([]byte, error)) error {
	app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
	parent := app.Send(objc.RegisterName("keyWindow"))
	if parent == 0 || parent.Send(objc.RegisterName("attachedSheet")) != 0 {
		return ErrUnavailable
	}
	stringClass := objc.ID(objc.GetClass("NSString"))
	ns := func(s string) objc.ID {
		return stringClass.Send(objc.RegisterName("stringWithUTF8String:"), s)
	}
	alert := objc.ID(objc.GetClass("NSAlert")).Send(objc.RegisterName("new"))
	fieldClass := objc.ID(objc.GetClass("NSSecureTextField"))
	if alert == 0 || fieldClass == 0 {
		alert.Send(objc.RegisterName("release"))
		return ErrUnavailable
	}
	// NSRect is two consecutive pairs of CGFloat (double on macOS).
	type rect struct{ X, Y, Width, Height float64 }
	field := fieldClass.Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithFrame:"), rect{Width: 270, Height: 24})
	if field == 0 {
		alert.Send(objc.RegisterName("release"))
		return ErrUnavailable
	}
	defer field.Send(objc.RegisterName("release"))
	alert.Send(objc.RegisterName("setMessageText:"), ns("SSH 密码"))
	alert.Send(objc.RegisterName("setInformativeText:"), ns("保存主机时，密码只写入 macOS 钥匙串。"))
	field.Send(objc.RegisterName("setAccessibilityLabel:"), ns("SSH 密码"))
	alert.Send(objc.RegisterName("setAccessoryView:"), field)
	alert.Send(objc.RegisterName("addButtonWithTitle:"), ns("确定"))
	cancel := alert.Send(objc.RegisterName("addButtonWithTitle:"), ns("取消"))
	cancel.Send(objc.RegisterName("setKeyEquivalent:"), ns("\x1b"))
	alert.Send(objc.RegisterName("layout"))
	window := alert.Send(objc.RegisterName("window"))
	window.Send(objc.RegisterName("setInitialFirstResponder:"), field)
	window.Send(objc.RegisterName("makeFirstResponder:"), field)
	completion := objc.NewBlock(func(_ objc.Block, response int) {
		defer alert.Send(objc.RegisterName("release"))
		defer field.Send(objc.RegisterName("setStringValue:"), ns(""))
		const firstButton = 1000
		if response != firstButton {
			done(nil, nil)
			return
		}
		done(secureFieldBytes(field))
	})
	alert.Send(objc.RegisterName("beginSheetModalForWindow:completionHandler:"), parent, completion)
	completion.Release()
	return nil
}

func secureFieldBytes(field objc.ID) ([]byte, error) {
	v := field.Send(objc.RegisterName("stringValue"))
	const NSUTF8StringEncoding = 4
	n := objc.Send[uint](v, objc.RegisterName("lengthOfBytesUsingEncoding:"), uint(NSUTF8StringEncoding))
	if n == 0 || n > maxPasswordBytes {
		return nil, errPasswordLength
	}
	p := objc.Send[*byte](v, objc.RegisterName("UTF8String"))
	if p == nil {
		return nil, ErrUnavailable
	}
	return append([]byte(nil), unsafe.Slice(p, int(n))...), nil
}
