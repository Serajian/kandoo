package core

import (
	"fmt"
	"strings"
	"unicode"
)

// MaxCommand is how long a command may be with all that follows it, in bytes.
const MaxCommand = 4000

// CommandNames are the commands that a first message starts in Claude Code. It
// runs every one of those that stand at the start, as in "/a /b text", so all
// of them count.
func CommandNames(text string) (names []string, err error) {
	if len(text) > MaxCommand {
		return nil, fmt.Errorf("a command can have %d bytes: %w", MaxCommand, ErrInvalid)
	}
	// What the user cannot see must not be in what they let run.
	if strings.ContainsFunc(text, unseen) {
		return nil, fmt.Errorf("a command is one line without hidden characters: %w", ErrInvalid)
	}
	for _, w := range strings.Fields(text) {
		if !strings.HasPrefix(w, "/") {
			break
		}
		names = append(names, w)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("a command begins with a slash: %w", ErrInvalid)
	}
	return names, nil
}

// unseen leaves the two joiners alone, Persian and emoji need them.
func unseen(r rune) bool {
	return r != '\u200c' && r != '\u200d' && unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}
