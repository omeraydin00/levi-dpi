//go:build !darwin && !windows

package desktop

func processNames() []string  { return nil }
func leftoverTexts() []string { return nil }
