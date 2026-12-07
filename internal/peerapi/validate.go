package peerapi

// ValidateAddress checks that s looks like user@company-host.
func ValidateAddress(s string) error {
	_, _, err := parseAddr(s)
	return err
}

// ValidateFingerprint accepts an empty string or 32 hex characters (separators allowed).
func ValidateFingerprint(s string) error {
	_, err := normFingerprint(s)
	return err
}
