package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

func TestParse(t *testing.T) {
	for _, test := range []struct{ args, want string }{
		{"", ""},
		{"-i in.css -o out.css", "in=in.css out=out.css"},
		{"--input in.css --output=a=b", "in=in.css out=a=b"},
		{"build -i in.css more", "in=in.css words=build,more"},
		{"-m", "minify"},
		{"--minify=false -m=true", "minify"},
		{"-m false", ""},
		{"-m in.css", "minify words=in.css"},
		{"-mi in.css -wm", "in=in.css minify watch"},
		{"-mi=in.css", "in=in.css minify"},
		{"--mi in.css", "unknown=--mi in.css"},
		{"-im in.css", "the option -i needs a value"},
		{"-w -i in.css", "in=in.css watch"},
		{"-w always -i in.css", "in=in.css watch=always"},
		{"-watch=always", "watch=always"},
		{"-watch=forever", "watch=forever"},
		{"-watch in.css", "watch words=in.css"},
		{"-watch=false", ""},
		{"-n 4", "number=4"},
		{"-n four", `the option -n can't be "four"`},
		{"-i - -o -", "in=- out=-"},
		{"-i -o out.css", "the option -i needs a value"},
		{"-i=-o -m", "in=-o minify"},
		{"-o", "the option -o needs a value"},
		{"-- -i in.css", "words=-i,in.css"},
		{"-m --no-minify -w -no-watch -i in.css", "in=in.css"},
		{"--no-minify --minify", "minify"},
		{"--no-i --no-clean x -no-minify=true", "unknown=--no-i unknown=--no-clean x unknown=-no-minify=true"},
		{"--clean -i in.css", "in=in.css unknown=--clean"},
		{"--jobs 4 -v=2 x", "words=x unknown=--jobs 4 unknown=-v=2"},
		{"--minfy", "there is no option --minfy; did you mean -minify?"},
		{"-ouptut out.css", "there is no option -ouptut; did you mean -output?"},
		{"-wtch", "there is no option -wtch; did you mean -watch?"},
		{"-i in.css -oout.css", "there is no option -oout.css; did you mean -o out.css?"},
		{"-i./in.css", "there is no option -i./in.css; did you mean -i ./in.css?"},
		{"-out -i in.css", "in=in.css unknown=-out"},
		{"-i in.css -h", "help"},
		{"build --help", "help"},
	} {
		f := NewFlags()
		in, out := f.String("i, input", "", "`file`"), f.String("o, output", "", "`file`")
		minify, number := f.Bool("m, minify", "small"), f.Int("n", "`number`")
		watch := f.Optional("w, watch", "again", isAlways)
		unknown := ""
		f.Unknown = func(option string) { unknown += " unknown=" + option }
		words, err := f.Parse(strings.Fields(test.args))
		got := ""
		add := func(is bool, text string) {
			if is {
				got += " " + text
			}
		}
		add(*in != "", "in="+*in)
		add(*out != "", "out="+*out)
		add(*minify, "minify")
		add(*number != 0, fmt.Sprint("number=", *number))
		add(watch.Given, strings.TrimSuffix("watch="+watch.Value, "="))
		add(words != nil, "words="+strings.Join(words, ","))
		if got = strings.TrimSpace(got + unknown); err == flag.ErrHelp {
			got = "help"
		} else if err != nil {
			got = err.Error()
		}
		if got != test.want {
			t.Errorf("%s\ngot  %s\nwant %s", test.args, got, test.want)
		}
	}
	f := NewFlags()
	f.ReadsOn = true
	minify := f.Bool("m, minify", "small")
	if words, err := f.Parse([]string{"in.css", "--", "-m", "--", "more"}); err != nil || !*minify || strings.Join(words, ",") != "in.css,more" {
		t.Errorf("after two dashes: %v, %v, %v", *minify, words, err)
	}
	if _, err := NewFlags().Parse([]string{"--clean"}); err == nil || err.Error() != "there is no option --clean" {
		t.Errorf("without Unknown: %v", err)
	}
}

// The words can be names with a dash at their start.
func TestParseNames(t *testing.T) {
	for _, test := range []struct{ args, want string }{
		{"-mt-4 -i in.css p-4 -translate-x-1/2", "-mt-4 p-4 -translate-x-1/2"},
		{"-inset-0.5 -my-[calc(1px-2px)]", "-inset-0.5 -my-[calc(1px-2px)]"}, // no -i with a file
		{"--color-brand -i=a-b.css -wrap-x=2", "--color-brand -wrap-x=2"},
		{"-stdin-file x", "x"},
		{"-stdin-fil x", "there is no option -stdin-fil; did you mean -stdin-file?"},
		{"--spacing", "there is no option --spacing"},
		{"-mt", "there is no option -mt"},
		{"-i -mt-4", "the option -i needs a value"},
		{"-mt-4 --help", "flag: help requested"},
	} {
		f := NewFlags()
		f.String("i, input", "", "`file`")
		f.Bool("stdin-file", "read")
		f.IsWord = isName
		words, err := f.Parse(strings.Fields(test.args))
		got := strings.Join(words, " ")
		if err != nil {
			got = err.Error()
		}
		if got != test.want {
			t.Errorf("%s\ngot  %s\nwant %s", test.args, got, test.want)
		}
	}
}

func TestList(t *testing.T) {
	f := NewFlags()
	f.String("o, output", "", "output `file` with a text about it that is too long for just one line of the help")
	f.Bool("m", "small")
	f.Bool("hidden", "")
	var out strings.Builder
	f.List(&out)
	const want = `  -o, -output file
      output file with a text about it that is too long for just one line of the
      help
  -m
      small
`
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", &out, want)
	}
}

// TestHelpOptions looks for an option in the help of each command.
func TestHelpOptions(t *testing.T) {
	for _, tt := range []struct {
		name, text, option string
		run                func(o go4wind.Options, args []string, stdout, stderr io.Writer) int
	}{
		{"build", "Builds a project's stylesheet with", "-m, -minify", runBuild},
		{"check", "Reports misspelled and unknown classes", "-strict", runCheck},
		{"init", "Writes the files that a project needs", "-c, -config file", runInit},
		{"sort", "Puts class names in the order", "-w, -write", runSort},
		{"canonicalize", "Writes class names in their shortest form", "-rem pixels", runCanonicalize},
		{"upgrade", "Moves a project from Tailwind 3 to Tailwind 4", "-new-look", runUpgrade},
	} {
		var stdout, stderr strings.Builder
		status := tt.run(go4wind.Options{}, []string{"-h"}, &stdout, &stderr)
		if status != 0 || !strings.Contains(stdout.String(), "\n\n"+tt.text) || !strings.Contains(stdout.String(), "\n  "+tt.option+"\n      ") || stderr.Len() > 0 {
			t.Errorf("%s: status %d, stdout\n%s\nstderr\n%s", tt.name, status, &stdout, &stderr)
		}
	}
}

// TestHelpOnTerminal has no arguments at all. Then a person at a terminal gets the help, for
// which the null device passes here.
func TestHelpOnTerminal(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	var stderr strings.Builder
	if status := canonicalize(go4wind.Options{}, nil, strings.NewReader(""), false, null, &stderr); status != 0 || stderr.Len() > 0 {
		t.Errorf("canonicalize: status %d\n%s", status, &stderr)
	}
	stderr.Reset()
	if status := runBuild(go4wind.Options{}, nil, null, &stderr); status != 0 || stderr.Len() > 0 {
		t.Errorf("build: status %d\n%s", status, &stderr)
	}
}
