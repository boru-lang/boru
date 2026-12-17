package modules

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// miniBfDefaultSteps is the default brainfuck execution budget — loud
// failure instead of a hang on a runaway program.
const miniBfDefaultSteps = 1_000_000

// bfPollEvery is how many steps of a brainfuck program pass between two
// looks at the run's context: the longest stretch runBrainfuck runs
// without one. A look is a select that does not wait, and a cancel ends
// the program well within a millisecond.
const bfPollEvery = 1 << 16

// miniBfHandler — args[0]=src, args[1]=opts, optional args[2]=input.
// Input precedence: stack input (3-arg form) > opts.in > "".
func miniBfHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_error", fmt.Sprintf("bf: src: %v", err), "lang_bf")
	}
	input := ""
	if len(args) == 3 {
		input, err = args[2].AsConcreteString()
		if err != nil {
			return nil, r.BoruError("mini_error", fmt.Sprintf("bf: input: %v", err), "lang_bf")
		}
	} else {
		input, err = miniOptString(args[1], "in")
		if err != nil {
			return nil, r.BoruError("mini_error", fmt.Sprintf("bf: %v", err), "lang_bf")
		}
	}
	steps, err := miniOptInt(args[1], "steps", miniBfDefaultSteps)
	if err != nil {
		return nil, r.BoruError("mini_error", fmt.Sprintf("bf: %v", err), "lang_bf")
	}

	out, bferr := runBrainfuck(r.RunContext().Done(), src, input, steps)
	if bferr != nil {
		// The run's context ended the program: the run's `cancelled`
		// error, as a word that waits returns it.
		if bferr.cancelled {
			return nil, r.RunCancelled()
		}
		code := "mini_eval_error"
		hint := "the program exceeded its limits — raise opts {steps:N} or fix the loop"
		if bferr.parse {
			code = "mini_parse_error"
			hint = "balance the [ ] brackets"
		}
		return nil, r.BoruErrorHint(code, fmt.Sprintf("bf: %s", bferr.msg), "lang_bf", hint)
	}
	return []core.Value{core.NewString(out)}, nil
}

type bfError struct {
	msg       string
	parse     bool
	cancelled bool // the run's context ended before the program did
}

// runBrainfuck interprets the eight-command language over a 30000-cell
// byte tape (cells wrap mod 256; the pointer does NOT wrap — leaving the
// tape is an error). `,` reads from input, yielding 0 at EOF. maxSteps
// bounds executed instructions, and done — the run's context's Done
// channel, nil for none — ends the program early: it is looked at every
// bfPollEvery steps, and once it is closed the answer is a cancelled
// bfError.
func runBrainfuck(done <-chan struct{}, prog, input string, maxSteps int64) (string, *bfError) {
	// Precompute the bracket jump table.
	jump := make(map[int]int)
	var stack []int
	for pc := 0; pc < len(prog); pc++ {
		switch prog[pc] {
		case '[':
			stack = append(stack, pc)
		case ']':
			if len(stack) == 0 {
				return "", &bfError{msg: fmt.Sprintf("unbalanced ']' at offset %d", pc), parse: true}
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			jump[open] = pc
			jump[pc] = open
		}
	}
	if len(stack) > 0 {
		return "", &bfError{msg: fmt.Sprintf("unbalanced '[' at offset %d", stack[len(stack)-1]), parse: true}
	}

	cells := make([]byte, 30000)
	ptr, in := 0, 0
	var out strings.Builder
	// The program runs in stretches of up to bfPollEvery steps, as far as
	// the budget allows, and the run's context is looked at between two.
	// The look stays out of a stretch's loop: inside it, even when made
	// once in 65,536 steps, it slowed every step by a tenth. As it is, a
	// program takes about a twentieth longer than with no look at all.
	var steps int64
	pc := 0
	for {
		stop := min(maxSteps, steps+bfPollEvery)
		for ; pc < len(prog) && steps < stop; pc++ {
			steps++
			switch prog[pc] {
			case '+':
				cells[ptr]++
			case '-':
				cells[ptr]--
			case '>':
				ptr++
				if ptr >= len(cells) {
					return "", &bfError{msg: fmt.Sprintf("pointer out of range at offset %d", pc)}
				}
			case '<':
				ptr--
				if ptr < 0 {
					return "", &bfError{msg: fmt.Sprintf("pointer out of range at offset %d", pc)}
				}
			case '.':
				out.WriteByte(cells[ptr])
			case ',':
				if in < len(input) {
					cells[ptr] = input[in]
					in++
				} else {
					cells[ptr] = 0
				}
			case '[':
				if cells[ptr] == 0 {
					pc = jump[pc]
				}
			case ']':
				if cells[ptr] != 0 {
					pc = jump[pc]
				}
			}
		}
		if pc >= len(prog) {
			return out.String(), nil
		}
		if steps >= maxSteps {
			return "", &bfError{msg: fmt.Sprintf("step budget %d exceeded", maxSteps)}
		}
		select {
		case <-done:
			return "", &bfError{msg: "the run's context ended", cancelled: true}
		default:
		}
	}
}
