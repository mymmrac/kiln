package kiln

import (
	"fmt"
	"strconv"
	"strings"
)

// Find returns the index of the first occurrence of needle in text.
func Find(text, needle string) int {
	return strings.Index(text, needle)
}

// FindEnd returns the index of the first occurrence of needle in text plus the length of needle.
func FindEnd(text, needle string) int {
	i := strings.Index(text, needle)
	if i < 0 {
		return i
	}
	return i + len(needle)
}

// Q returns a quoted string representation of the given arguments.
func Q(args ...any) string {
	return strconv.Quote(fmt.Sprint(args...))
}
