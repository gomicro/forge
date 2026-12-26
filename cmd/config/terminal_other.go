//go:build !linux && !darwin && !windows

package config

import "os"

func isTerminal(file *os.File) bool {
	return false
}
