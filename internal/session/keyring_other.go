//go:build !windows && !linux

package session

func loadKeyringSecret() ([]byte, error) {
	return nil, errKeyringUnavailable
}

func storeKeyringSecret([]byte) error {
	return errKeyringUnavailable
}
