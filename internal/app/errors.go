package app

import (
	"regexp"
	"strings"
)

var sixDigits = regexp.MustCompile(`[0-9]{6}`)

// Errors are bounded and single-line. Pairing secrets are never logged, even
// if a failed external tool happens to echo its input.
func safeError(err error) string {
	if err == nil {
		return ""
	}
	s := sixDigits.ReplaceAllString(err.Error(), "[已遮蔽]")
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)
	r := []rune(s)
	if len(r) > 768 {
		s = string(r[:768]) + "…"
	}
	return s
}
