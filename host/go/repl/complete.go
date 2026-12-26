package repl

import (
	"strings"
)

// Complete lists what line could go on with, line being the text up to
// the cursor: every candidate stands in place of line[start:]. At the
// start of a line that is a command they are the commands; anywhere else
// they are the names a program has that begin with the word the line ends
// in (host.Session.Complete). It is what a line editor's completion asks.
func (l *Loop) Complete(line string) (start int, candidates []string) {
	if name, _, isCommand := command(line); isCommand && strings.HasSuffix(line, name) {
		start = strings.IndexByte(line, '/')
		for _, c := range l.Commands() {
			if strings.HasPrefix(c.Name, name) {
				candidates = append(candidates, "/"+c.Name)
			}
		}
		return start, candidates
	}
	start = 1 + strings.LastIndexAny(line, " \t\n()[]{},:'\"`")
	return start, l.s.Complete(line[start:])
}
