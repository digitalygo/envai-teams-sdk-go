package envai

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

// The shared waiter model and its checker are distributed byte-identically into
// every SDK repository. A drifted copy invalidates the shared evidence.
func TestWaiterModelDistributionDigests(t *testing.T) {
	for path, want := range map[string]string{
		"tools/waiter-model/SHA256SUMS.v3":            "2ae3d6277f72e3a0e97fbc8c1554048d73f51a90645849a62b3453a160fb7faf",
		"tools/waiter-model/README.v3.md":             "1a3f321b5b378cfee770c70e76b350ff0e0ae3f37032174fa1dd40082326f298",
		"tools/waiter-model/waiter_model_check_v3.py": "8133d72c7fd3620dca6a010eee52a514a2fbefad4ee10a9d61067d596a410b58",
		"tools/waiter-model/waiter-model.v3.json":     "20def64d01fa96113695c3ea83fbbb6eb1b7ac7a4d2e31db09bb525f59c93c1a",
		"tools/waiter-model/checker-report.v3.json":   "c13c710a58efd64b2a281b1c27c70abf5f25429193341c166461b1eb4c4cccb0",
		// The archived pair remains immutable.
		"tools/waiter-model/waiter_model_check.py": "070d03165011b0fe1ac24d36890910c62613505639a8af66bc4ad91f5c7ffb5d",
		"tools/waiter-model/waiter-model.v2.json":  "3ef96e4391ac8c27d528ad4c611a141032a6e0d917c97c24512a358fb1be8168",
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Fatalf("%s digest %s, want %s", path, got, want)
		}
	}
}
