package validator

import (
	"regexp"
	"strings"
)

const (
	// MaxOrderSantim caps a single price/amount at 5,000.00 ETB to prevent typos.
	MaxOrderSantim = 5_000_00
)

// PhoneRx matches Ethiopian mobile numbers: 09 or 07 followed by 8 digits.
var PhoneRx = regexp.MustCompile(`^0[79][0-9]{8}$`)

// NormalizePhone strips spaces and hyphens and rewrites a leading +251 as 0.
func NormalizePhone(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	if strings.HasPrefix(s, "+251") {
		s = "0" + strings.TrimPrefix(s, "+251")
	}
	return s
}
