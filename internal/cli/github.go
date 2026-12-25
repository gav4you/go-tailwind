package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
)

// mark has GitHub show the problems at their lines in a pull request, if this runs in
// one of its workflows.
//
// GitHub shows ten for each step. Those in Go files are left to the action setup-go,
// which has GitHub look for lines such as "home.go:12:20: message" on standard output:
// they would be there twice.
func mark(stderr io.Writer, problems []go4wind.Problem) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return
	}
	marked := 0
	for _, p := range problems {
		if marked == 10 {
			return
		}
		if filepath.Ext(p.File) == ".go" {
			continue
		}
		// A relative path would start in the top folder of the repository for GitHub,
		// also when the step has another working directory.
		file, err := filepath.Abs(p.File)
		if err != nil {
			return
		}
		fmt.Fprintf(stderr, "::error file=%s,line=%d,col=%d::%s\n", inProperty.Replace(file), p.Line, p.Column, inMessage.Replace(p.Message))
		marked++
	}
}

// How GitHub wants some characters in its commands.
var (
	inMessage  = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	inProperty = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
)

// hasPlace is an error such as "go4wind: /app/input.css:3:13: Cannot apply …".
var hasPlace = regexp.MustCompile(`^(?s:(?:go4wind: )?([^\n]+?):(\d+):(\d+): (.+))$`)

// markError does the same as mark for an error that says where it is.
func markError(stderr io.Writer, err error) {
	if m := hasPlace.FindStringSubmatch(err.Error()); m != nil {
		line, _ := strconv.Atoi(m[2])
		column, _ := strconv.Atoi(m[3])
		mark(stderr, []go4wind.Problem{{File: m[1], Line: line, Column: column, Message: m[4]}})
	}
}
