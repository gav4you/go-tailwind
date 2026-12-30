package cli

import (
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Flags are the options of a command. They are read as Tailwind's own commands
// read theirs, so that a project can run this one in place of them.
type Flags struct {
	// Unknown gets each option that there is none of, and Parse goes on. Without
	// it, that is an error.
	Unknown func(option string)
	// ReadsOn has Parse go on after two dashes that stand alone, as if they weren't there. Without it,
	// all that comes after them are words, also with a dash in front.
	ReadsOn bool
	// IsWord says of a word with a dash at its start that is no option, nor like one, whether it
	// is one of the words. It can be nil.
	IsWord func(word string) bool

	set   *flag.FlagSet
	names [][]string // of the options in the help, in order
}

// NewFlags returns the options of a command, which has none yet.
func NewFlags() *Flags { return &Flags{set: flag.NewFlagSet("", flag.ContinueOnError)} }

// String adds an option with a value. It can have more than one name, with
// commas between them. The word in `quotes` in the usage stands for the value.
// Without a usage the option is not in the help.
func (f *Flags) String(names, value, usage string) *string {
	p := new(string)
	f.add(names, usage, func(name string) { f.set.StringVar(p, name, value, usage) })
	return p
}

// Int adds an option with a number.
func (f *Flags) Int(names, usage string) *int {
	p := new(int)
	f.add(names, usage, func(name string) { f.set.IntVar(p, name, 0, usage) })
	return p
}

// Bool adds an option without a value.
func (f *Flags) Bool(names, usage string) *bool {
	p := new(bool)
	f.add(names, usage, func(name string) { f.set.BoolVar(p, name, false, usage) })
	return p
}

// Optional adds an option that can have a value, such as -watch=always. The
// value can also be the next word, if isValue is true for it.
func (f *Flags) Optional(names, usage string, isValue func(word string) bool) *Optional {
	o := &Optional{isValue: isValue}
	f.add(names, usage, func(name string) { f.set.Var(o, name, usage) })
	return o
}

func (f *Flags) add(names, usage string, define func(name string)) {
	list := strings.Split(names, ", ")
	for _, name := range list {
		define(name)
	}
	if usage != "" {
		f.names = append(f.names, list)
	}
}

// Optional is an option that can have a value.
type Optional struct {
	Given   bool
	Value   string // "" without one
	isValue func(word string) bool
}

func (o *Optional) String() string   { return o.Value }
func (o *Optional) IsBoolFlag() bool { return true }

func (o *Optional) Set(value string) error {
	if yes, err := strconv.ParseBool(value); err == nil {
		o.Given, o.Value = yes, ""
	} else {
		o.Given, o.Value = true, value
	}
	return nil
}

// Parse reads args and returns the words in them that are no options. An option
// has one dash or two, and its value follows a = or is the next word. One without
// a value can have no- in front, which switches it off. Those with one letter can
// share a dash, as in -mi in.css. The error is flag.ErrHelp if args ask for help.
func (f *Flags) Parse(args []string) (words []string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			if f.ReadsOn {
				continue
			}
			return append(words, args[i+1:]...), nil
		}
		if !isOption(arg) {
			words = append(words, arg)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg[1:], "-"), "=")
		if f.shareDash(arg, name) {
			// The same as each with a dash of its own
			args = append(splitDash(arg), args[i+1:]...)
			i = -1
			continue
		}
		next := "" // the word after it
		if i+1 < len(args) && !isOption(args[i+1]) && !hasValue {
			next = args[i+1]
		}
		option := f.set.Lookup(name)
		if off, ok := strings.CutPrefix(name, "no-"); ok && option == nil && !hasValue && f.set.Lookup(off) != nil && !f.takesValue(off) {
			name, option, value, hasValue = off, f.set.Lookup(off), "false", true
		}
		switch {
		case name == "h" || name == "help":
			return nil, flag.ErrHelp
		case option == nil:
			if like := f.like(name); like != "" {
				return nil, fmt.Errorf("there is no option %s; did you mean -%s?", arg, like)
			}
			if f.IsWord != nil && f.IsWord(arg) {
				words = append(words, arg)
				continue
			}
			if letter, file := arg[1:2], arg[2:]; f.takesValue(letter) && strings.ContainsAny(file, "./") {
				return nil, fmt.Errorf("there is no option %s; did you mean -%s %s?", arg, letter, file)
			}
			if f.Unknown == nil {
				return nil, fmt.Errorf("there is no option %s", arg)
			}
			if next != "" { // for Tailwind 4 that is its value
				arg += " " + next
				i++
			}
			f.Unknown(arg)
			continue
		case hasValue:
		case isBool(option):
			value = "true"
			if o, ok := option.Value.(*Optional); next == "true" || next == "false" || ok && next != "" && o.isValue(next) {
				value = next
				i++
			}
		case next == "":
			return nil, fmt.Errorf("the option %s needs a value", arg)
		default:
			value = next
			i++
		}
		if err := f.set.Set(name, value); err != nil {
			return nil, fmt.Errorf("the option %s can't be %q", arg, value)
		}
	}
	return words, nil
}

// isOption says whether a word is an option. A dash alone stands for standard
// input or output.
func isOption(word string) bool { return len(word) > 1 && word[0] == '-' }

// takesValue reports whether there is an option with that name that needs a value.
func (f *Flags) takesValue(name string) bool {
	option := f.set.Lookup(name)
	return option != nil && !isBool(option)
}

func isBool(option *flag.Flag) bool {
	b, ok := option.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// shareDash says whether a word has more than one option in it.
func (f *Flags) shareDash(arg, name string) bool {
	return len(name) > 1 && !strings.HasPrefix(arg, "--") && f.set.Lookup(name) == nil &&
		!strings.ContainsFunc(name, func(letter rune) bool { return f.set.Lookup(string(letter)) == nil })
}

func splitDash(arg string) (options []string) {
	letters, value, hasValue := strings.Cut(arg[1:], "=")
	for _, letter := range letters {
		options = append(options, "-"+string(letter))
	}
	if hasValue {
		options[len(options)-1] += "=" + value
	}
	return options
}

// isName is for IsWord. It reports whether a word can be the name of a class or of a variable, such
// as -mt-4 and --color-brand, because it has more dashes than those at its start.
func isName(word string) bool {
	name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
	return strings.Contains(name, "-")
}

// like returns the option that somebody who wrote name probably meant, or "".
func (f *Flags) like(name string) string {
	for _, names := range f.names {
		for _, option := range names {
			// Every short name is only a letter or two away
			if min(len(name), len(option)) > 3 && classcheck.Distance(name, option, 1) <= 1 {
				return option
			}
		}
	}
	return ""
}

var quoted = lazyregexp.New("`([^`]*)`")

// List prints the options, each with what it does.
func (f *Flags) List(w io.Writer) {
	for _, names := range f.names {
		usage := f.set.Lookup(names[0]).Usage
		value := ""
		if m := quoted.FindStringSubmatch(usage); m != nil {
			value = " " + m[1]
		}
		fmt.Fprintf(w, "  -%s%s\n", strings.Join(names, ", -"), value)
		line := "     "
		for _, word := range strings.Fields(quoted.ReplaceAllString(usage, "$1")) {
			if len(line)+1+len(word) > 80 {
				fmt.Fprintln(w, line)
				line = "     "
			}
			line += " " + word
		}
		fmt.Fprintln(w, line)
	}
}
