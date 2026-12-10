package media

import (
	"bytes"
	"io"

	"github.com/cespare/xxhash/v2"
	"github.com/mr-tron/base58"
)

func DeterministicHashStringOf(data []byte) string {
	h := xxhash.New()
	_, _ = io.Copy(h, bytes.NewReader(data))
	return base58.Encode(h.Sum(nil))
}
