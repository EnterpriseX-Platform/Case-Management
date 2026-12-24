// Package id generates collision-resistant CUID2-style identifiers
// (lower-case, starts with a letter, 24 chars). All public ids, including
// those used in URLs, are CUIDs.
package id

import (
	"crypto/rand"
	"crypto/sha3"
	"encoding/binary"
	"math/big"
	"strconv"
	"sync/atomic"
	"time"
)

var counter atomic.Uint64

func init() {
	var b [8]byte
	_, _ = rand.Read(b[:])
	counter.Store(binary.BigEndian.Uint64(b[:]) >> 16)
}

const length = 24

// Valid says whether s has the shape of an id of New.
func Valid(s string) bool {
	if len(s) != length || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < length; i++ {
		if c := s[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// Of is an id for something that has none of its own but always the same name:
// the same words give the same id, on every server and at any time.
func Of(words ...string) string {
	h := sha3.New512()
	for _, w := range words {
		h.Write([]byte(strconv.Itoa(len(w)) + ":" + w))
	}
	sum := h.Sum(nil)
	s := new(big.Int).SetBytes(append([]byte{1}, sum[1:]...)).Text(36)
	return string(rune('a'+int(sum[0])%26)) + s[len(s)-length+1:]
}

// New returns a new CUID2-style id.
func New() string {
	var salt [32]byte
	_, _ = rand.Read(salt[:])
	h := sha3.New512()
	h.Write([]byte(strconv.FormatInt(time.Now().UnixNano(), 36)))
	h.Write([]byte(strconv.FormatUint(counter.Add(1), 36)))
	h.Write(salt[:])
	s := new(big.Int).SetBytes(h.Sum(nil)).Text(36)
	var first [1]byte
	_, _ = rand.Read(first[:])
	return string(rune('a'+int(first[0])%26)) + s[1:length]
}
