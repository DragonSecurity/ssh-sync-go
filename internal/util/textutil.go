package util

import (
	"bufio"
	"os"
	"strings"
)

// StringContainsLine checks if a line exactly matches in a multi-line string.
func StringContainsLine(s, needle string) bool {
	start := 0
	for start < len(s) {
		i := start
		for i < len(s) && s[i] != '\n' && s[i] != '\r' {
			i++
		}
		line := strings.TrimSpace(s[start:i])
		if line == needle {
			return true
		}
		for i < len(s) && (s[i] == '\n' || s[i] == '\r') {
			i++
		}
		start = i
	}
	return false
}

// EnsureRecipientInFile appends a line to path if not already present.
func EnsureRecipientInFile(rec, path string) error {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if StringContainsLine(string(b), rec) {
		return nil
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	if _, err := w.WriteString(rec + "\n"); err != nil {
		return err
	}
	return w.Flush()
}
