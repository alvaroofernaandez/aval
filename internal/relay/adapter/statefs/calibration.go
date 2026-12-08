package statefs

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// calibrationFile holds the estimator's learned ratio per model.
const calibrationFile = "calibration.json"

// ReadCalibration returns the ratio per model. No file, or one that does not
// parse, is no calibration: a bad file never breaks the relay.
func (s Store) ReadCalibration() (map[string]float64, error) {
	b, err := os.ReadFile(filepath.Join(s.Dir, calibrationFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out map[string]float64
	if json.Unmarshal(b, &out) != nil {
		return nil, nil
	}
	return out, nil
}

// WriteCalibration replaces the ratio per model, atomically, mode 0600.
func (s Store) WriteCalibration(ratios map[string]float64) error {
	b, err := json.Marshal(ratios)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.Dir, calibrationFile), b)
}
