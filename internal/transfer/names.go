package transfer

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// validEntryName rejects names that cannot be represented safely as a single
// cloud entry or local path component. It is shared by local folder creation,
// trash handling, recycle restore and native copy.
func validEntryName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 1024 || !utf8.ValidString(name) || strings.ContainsAny(name, "/\\") {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
