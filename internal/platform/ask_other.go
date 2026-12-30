//go:build !windows

package platform

import "context"

// Ask: message boxes are Windows only.
func Ask(title, text string) bool { return false }

func Tell(title, text string) {}

// Working does the job; its dialog is Windows only.
func Working(title, heading, text string, job func(context.Context) error) error {
	return job(context.Background())
}
