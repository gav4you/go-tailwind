package cli

import (
	"cmp"
	"fmt"
	"io"
	"os"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/outfile"
	"github.com/gav4you/go4wind/internal/themeswitch"
)

// writeSwitch writes the script for a button that changes the theme of a page into a file, or
// prints it if that has no name. Then it says what else is missing.
func writeSwitch(o go4wind.Options, co go4wind.CheckOptions, file string, stdout, stderr io.Writer) error {
	if file == "" {
		_, err := io.WriteString(stdout, themeswitch.Script)
		return err
	}
	path := PathIn(cmp.Or(o.Dir, "."), file)
	wrote, err := outfile.Write(path, themeswitch.Script)
	switch {
	case err != nil:
		return err
	case !wrote:
		fmt.Fprintf(stderr, "%s: %s is up to date\n", command, file)
	default:
		fmt.Fprintf(stderr, "%s: wrote %s. It has to be in the <head> of your pages, without defer, and <button data-set-theme=\"light,dark\"> changes the theme. For more, see %[1]s docs themes#a-switch-for-the-theme\n", command, file)
	}
	// The classes with dark: go by the system until the project says otherwise. The check knows.
	res, err := go4wind.Check(o, co)
	if err != nil {
		return nil // there is no stylesheet, or it is not finished. The script needs none
	}
	script, err := os.Stat(path)
	if err != nil {
		return err
	}
	for _, p := range res.Problems {
		if at, err := os.Stat(PathIn(cmp.Or(o.Dir, "."), p.File)); err == nil && os.SameFile(script, at) {
			fmt.Fprintf(stderr, "%s: %s\n", command, p)
		}
	}
	return nil
}
