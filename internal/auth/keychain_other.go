//go:build !darwin || ios

package auth

import "cyros.com/shell/internal/config"

const Available = false

func SecurePromptAvailable() bool { return false }

func PromptPassword(func([]byte, error)) error           { return errSecurePromptUnavailable }
func PromptConfigPassword(func([]byte, error)) error     { return errSecurePromptUnavailable }
func PromptPassphrase(string, func([]byte, error)) error { return errSecurePromptUnavailable }
func PromptNewPassphrase(func([]byte, error)) error      { return errSecurePromptUnavailable }

func StorePassword(config.Profile, []byte) error  { return ErrUnavailable }
func ReadPassword(config.Profile) ([]byte, error) { return nil, ErrUnavailable }
func DeletePassword(config.Profile) error         { return ErrUnavailable }
