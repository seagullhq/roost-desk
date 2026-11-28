package auth

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const PwnedURL = "https://api.pwnedpasswords.com/range/"

// PwnedChecker asks Have I Been Pwned whether a password appears in known breaches.
// Only the first 5 characters of its SHA-1 leave the server: the service answers with
// every suffix of that range and the match is made here.
func PwnedChecker(base string) func(context.Context, string) (bool, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	return func(ctx context.Context, password string) (bool, error) {
		sum := sha1.Sum([]byte(password)) // required by the API, never stored
		digest := strings.ToUpper(hex.EncodeToString(sum[:]))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+digest[:5], nil)
		if err != nil {
			return false, err
		}
		req.Header.Set("User-Agent", "roost-desk")
		req.Header.Set("Add-Padding", "true") // the answer size doesn't reveal the range
		res, err := client.Do(req)
		if err != nil {
			return false, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return false, fmt.Errorf("breach check: %s", res.Status)
		}
		lines := bufio.NewScanner(io.LimitReader(res.Body, 1<<20))
		for lines.Scan() {
			suffix, count, _ := strings.Cut(strings.TrimSpace(lines.Text()), ":")
			// padding entries have count 0
			if suffix == digest[5:] && count != "0" {
				return true, nil
			}
		}
		return false, lines.Err()
	}
}
