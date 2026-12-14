package task

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
)

// A task identifier is a short random string such as `k7f3a`. It is drawn at
// random rather than counted up because a backlog lives in git and is written
// on many branches at once: two branches that each take "the next number"
// both take the same one, and since their file names differ by slug, git
// merges the pair without a conflict and the clash goes unnoticed. A random
// identifier needs no shared counter, so parallel branches cannot collide in
// any realistic backlog.
//
// Backlogs written before the change carry legacy identifiers, positive
// integers named `NNN-slug.md`. They are still read, so an unmigrated backlog
// keeps working; `backlog migrate` replaces them with random ones. A legacy
// identifier is held in its canonical decimal form, "7" and never "007".

// IDLength is the length of a generated identifier.
const IDLength = 5

// idAlphabet is Crockford's base32 in lower case: digits and letters without
// i, l, o and u, which are easy to misread or to spell into a word.
const idAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// idLetters is the part of idAlphabet a generated identifier starts with. A
// leading letter keeps a new identifier from ever being all digits, which is
// what tells it apart from a legacy one, and keeps YAML from reading it as a
// number (`1e234`, `0x1ab`).
const idLetters = "abcdefghjkmnpqrstvwxyz"

// NewID returns a fresh random identifier. It does not check that the
// identifier is unused; the store does that when it claims one.
func NewID() string { return newID() }

// newID is what NewID calls; tests swap it for a predictable sequence.
var newID = randomID

// SetIDGeneratorForTest makes NewID call f until the returned function is
// called. It is for tests only.
func SetIDGeneratorForTest(f func() string) (restore func()) {
	prev := newID
	newID = f
	return func() { newID = prev }
}

// UseSequentialIDsForTest makes NewID return t0001, t0002, ... until the
// returned function is called, so that a test can name the tasks it creates.
// The identifiers have the shape of random ones. It is for tests only.
func UseSequentialIDsForTest() (restore func()) {
	var n atomic.Int64
	return SetIDGeneratorForTest(func() string { return fmt.Sprintf("t%04d", n.Add(1)) })
}

func randomID() string {
	var buf [IDLength]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand does not fail on supported platforms; a backlog
		// without identifiers is not a state worth limping on in.
		panic("backlog: reading random bytes: " + err.Error())
	}
	out := make([]byte, IDLength)
	out[0] = idLetters[int(buf[0])%len(idLetters)]
	for i := 1; i < IDLength; i++ {
		out[i] = idAlphabet[int(buf[i])%len(idAlphabet)]
	}
	return string(out)
}

// NormalizeID returns the canonical form of an identifier as a person or a
// file wrote it, and whether it is one at all. A legacy identifier loses its
// zero padding (`007` is `7`); a random one is lower-cased, so `K7F3A` and
// `k7f3a` name the same task.
func NormalizeID(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", false
	}
	if allDigits(s) {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return "", false
		}
		return strconv.Itoa(n), true
	}
	if len(s) != IDLength || !strings.ContainsRune(idLetters, rune(s[0])) {
		return "", false
	}
	for i := 1; i < len(s); i++ {
		if !strings.ContainsRune(idAlphabet, rune(s[i])) {
			return "", false
		}
	}
	return s, true
}

// IsLegacyID reports whether id is a sequential number from a backlog that
// has not been migrated to random identifiers.
func IsLegacyID(id string) bool { return id != "" && allDigits(id) }

// CompareIDs orders identifiers deterministically: legacy numbers first, in
// numeric order, then random identifiers in lexical order. It returns a
// negative number, zero or a positive number like strings.Compare.
func CompareIDs(a, b string) int {
	la, lb := IsLegacyID(a), IsLegacyID(b)
	switch {
	case la && lb:
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	case la:
		return -1
	case lb:
		return 1
	}
	return strings.Compare(a, b)
}

// DisplayID renders an identifier as it appears in a file name and in the
// CLI's output: a legacy one is zero-padded to three digits as it always was,
// a random one is as is.
func DisplayID(id string) string {
	if IsLegacyID(id) {
		n, _ := strconv.Atoi(id)
		return fmt.Sprintf("%03d", n)
	}
	return id
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
