// Package auth handles personal-access-token validation and storage.
package auth

import (
	"fmt"
	"regexp"
)

// PATPattern is the canonical Finterion personal access token format.
//
//	ftn_pat_ + 32 chars in the base32 alphabet (lower-case, RFC 4648 minus
//	confusable digits 0/1/8/9).
var PATPattern = regexp.MustCompile(`^ftn_pat_[a-z2-7]{32}$`)

// ValidateFormat returns nil if the token matches the documented PAT format.
func ValidateFormat(token string) error {
	if !PATPattern.MatchString(token) {
		return fmt.Errorf("invalid token format (expected ftn_pat_ followed by 32 lower-case base32 chars)")
	}
	return nil
}

// Redact replaces a token in a string with a stable placeholder. Used in
// error messages and logs so we never leak secrets.
func Redact(s string) string {
	return regexp.MustCompile(`ftn_pat_[a-z2-7]{4,}`).ReplaceAllString(s, "ftn_pat_***")
}
