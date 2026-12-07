package secrets

import (
	"crypto/rand"
	"math/big"
)

// GenAlphabet is what Generate draws from: safe unquoted in an env var, a
// shell argument and a URL.
const GenAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// Generate returns n characters of GenAlphabet drawn uniformly from crypto/rand.
func Generate(n int) (string, error) {
	b := make([]byte, n)
	size := big.NewInt(int64(len(GenAlphabet)))
	for i := range b {
		k, err := rand.Int(rand.Reader, size)
		if err != nil {
			return "", err
		}
		b[i] = GenAlphabet[k.Int64()]
	}
	return string(b), nil
}
