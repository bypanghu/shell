//go:build darwin && !ios

package auth

import (
	"errors"
	"unsafe"

	"cyros.com/shell/internal/config"
	"github.com/ebitengine/purego/objc"
)

func SecurePromptAvailable() bool { return true }

func PromptPassword(done func([]byte, error)) error {
	return promptSecret("SSH 密码", "保存主机时，密码只写入 macOS 钥匙串。", maxPasswordBytes, errPasswordLength, done)
}

func PromptConfigPassword(done func([]byte, error)) error {
	return promptSecret("SSH 密码", "保存主机时，密码加密后写入本机配置文件。", maxPasswordBytes, errPasswordLength, done)
}

func PromptPassphrase(endpoint string, done func([]byte, error)) error {
	return promptSecret("解锁 SSH 密码", "输入连接 "+endpoint+" 的加密口令。口令不会发送给服务器。", config.MaxPassphraseBytes, errPassphraseInput, done)
}

func PromptNewPassphrase(done func([]byte, error)) error {
	return promptSecret("设置加密口令", "请使用强口令，并与 SSH 密码区分。口令不会保存，遗失后不能恢复已加密的密码。", config.MaxPassphraseBytes, errPassphraseInput, done)
}

var errPassphraseInput = errors.New("请输入 1–4096 字节的加密口令")

// NSGo's development snapshots may expose input values even when masked;
// NSSecureTextField intentionally keeps plaintext outside that view tree.
// The callback owns the returned bytes; cancellation returns nil, nil.
func promptSecret(title, message string, maxBytes int, lengthError error, done func([]byte, error)) error {
	show := func() error { return showSecretSheet(title, message, maxBytes, lengthError, done) }
	if objc.Send[bool](objc.ID(objc.GetClass("NSThread")), objc.RegisterName("isMainThread")) {
		return show()
	}
	queue := objc.ID(objc.GetClass("NSOperationQueue")).Send(objc.RegisterName("mainQueue"))
	if queue == 0 {
		return errSecurePromptUnavailable
	}
	op := objc.NewBlock(func(_ objc.Block) {
		if err := show(); err != nil {
			done(nil, err)
		}
	})
	queue.Send(objc.RegisterName("addOperationWithBlock:"), op)
	op.Release()
	return nil
}

func showSecretSheet(title, message string, maxBytes int, lengthError error, done func([]byte, error)) error {
	app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
	parent := app.Send(objc.RegisterName("keyWindow"))
	if parent == 0 || parent.Send(objc.RegisterName("attachedSheet")) != 0 {
		return errSecurePromptUnavailable
	}
	stringClass := objc.ID(objc.GetClass("NSString"))
	ns := func(s string) objc.ID {
		return stringClass.Send(objc.RegisterName("stringWithUTF8String:"), s)
	}
	alert := objc.ID(objc.GetClass("NSAlert")).Send(objc.RegisterName("new"))
	fieldClass := objc.ID(objc.GetClass("NSSecureTextField"))
	if alert == 0 || fieldClass == 0 {
		alert.Send(objc.RegisterName("release"))
		return errSecurePromptUnavailable
	}
	// NSRect is two consecutive pairs of CGFloat (double on macOS).
	type rect struct{ X, Y, Width, Height float64 }
	field := fieldClass.Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithFrame:"), rect{Width: 270, Height: 24})
	if field == 0 {
		alert.Send(objc.RegisterName("release"))
		return errSecurePromptUnavailable
	}
	defer field.Send(objc.RegisterName("release"))
	alert.Send(objc.RegisterName("setMessageText:"), ns(title))
	alert.Send(objc.RegisterName("setInformativeText:"), ns(message))
	field.Send(objc.RegisterName("setAccessibilityLabel:"), ns(title))
	alert.Send(objc.RegisterName("setAccessoryView:"), field)
	alert.Send(objc.RegisterName("addButtonWithTitle:"), ns("确定"))
	cancel := alert.Send(objc.RegisterName("addButtonWithTitle:"), ns("取消"))
	cancel.Send(objc.RegisterName("setKeyEquivalent:"), ns("\x1b"))
	alert.Send(objc.RegisterName("layout"))
	window := alert.Send(objc.RegisterName("window"))
	window.Send(objc.RegisterName("setInitialFirstResponder:"), field)
	window.Send(objc.RegisterName("makeFirstResponder:"), field)
	completion := objc.NewBlock(func(_ objc.Block, response int) {
		const firstButton = 1000
		var secret []byte
		var err error
		if response == firstButton {
			secret, err = secureFieldBytes(field, maxBytes, lengthError)
		}
		field.Send(objc.RegisterName("setStringValue:"), ns(""))
		alert.Send(objc.RegisterName("release"))
		// Run the callback after AppKit finishes detaching the sheet so it
		// can open the next secure prompt (e.g., a new encryption passphrase).
		queue := objc.ID(objc.GetClass("NSOperationQueue")).Send(objc.RegisterName("mainQueue"))
		op := objc.NewBlock(func(_ objc.Block) { done(secret, err) })
		queue.Send(objc.RegisterName("addOperationWithBlock:"), op)
		op.Release()
	})
	alert.Send(objc.RegisterName("beginSheetModalForWindow:completionHandler:"), parent, completion)
	completion.Release()
	return nil
}

func secureFieldBytes(field objc.ID, maxBytes int, lengthError error) ([]byte, error) {
	v := field.Send(objc.RegisterName("stringValue"))
	const NSUTF8StringEncoding = 4
	n := objc.Send[uint](v, objc.RegisterName("lengthOfBytesUsingEncoding:"), uint(NSUTF8StringEncoding))
	if n == 0 || n > uint(maxBytes) {
		return nil, lengthError
	}
	p := objc.Send[*byte](v, objc.RegisterName("UTF8String"))
	if p == nil {
		return nil, errSecurePromptUnavailable
	}
	return append([]byte(nil), unsafe.Slice(p, int(n))...), nil
}
