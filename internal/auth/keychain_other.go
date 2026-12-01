//go:build !darwin || ios

package auth

import "cyros.com/shell/internal/config"

const Available = false

func PromptPassword(func([]byte, error)) error { return ErrUnavailable }

func StorePassword(config.Profile, []byte) error  { return ErrUnavailable }
func ReadPassword(config.Profile) ([]byte, error) { return nil, ErrUnavailable }
func DeletePassword(config.Profile) error         { return ErrUnavailable }
