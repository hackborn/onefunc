package cfg

import (
	"os"
)

// SaveSettings saves the settings as JSON to the path.
// It will remove any private keys.
func SaveSettings(path string, s Settings) error {
	b, err := s.asJson()
	if err != nil {
		return err
	}
	err = os.WriteFile(path, b, 0644)
	return err
}

func WriteJson(s Settings) ([]byte, error) {
	return s.asJson()
}
