package peerapi

import (
	"errors"
	"strings"

	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/users"
)

type StatusError struct {
	Host string
	Code int
	Msg  string
}

func (e *StatusError) Error() string { return e.Msg }

// parseAddr splits user@company-host and normalizes both parts.
func parseAddr(s string) (user, host string, err error) {
	i := strings.LastIndex(s, "@")
	if i <= 0 || i == len(s)-1 {
		return "", "", errors.New("address must look like user@company-host")
	}
	if user, err = users.NormalizeUsername(s[:i]); err != nil {
		return "", "", err
	}
	if host, err = peering.NormalizeHost(s[i+1:]); err != nil {
		return "", "", err
	}
	return user, host, nil
}
