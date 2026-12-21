//go:build !linux

package sandbox

import "errors"

func confine(string) error { return errors.New("document engines require Linux Landlock") }
