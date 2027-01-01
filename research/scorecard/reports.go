package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// A reportCase is the small input that shows a mistake somebody reported to
// Tailwind. They are in reports.json.
type reportCase struct {
	Report  int               `json:"report"` // its number in Tailwind's repository
	CSS     string            `json:"css"`
	Classes string            `json:"classes,omitempty"` // for page.html
	Files   map[string]string `json:"files,omitempty"`
}

// reports builds each case with both commands, and says where they differ. As
// long as they don't, go4wind has the mistake too, or neither has it any more.
// Where they do, look which of the two is right, and bring gaps.json up to date.
func reports(dir, tailwind, go4wind string) error {
	data, err := os.ReadFile(filepath.Join(dir, "reports.json"))
	if err != nil {
		return err
	}
	var cases []*reportCase
	if err := json.Unmarshal(data, &cases); err != nil {
		return fmt.Errorf("reports.json: %w", err)
	}
	for _, command := range []*string{&tailwind, &go4wind} {
		if *command, err = filepath.Abs(*command); err != nil {
			return err
		}
	}
	tmp, err := os.MkdirTemp("", "scorecard")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	// From npm the command is in node_modules/.bin, and looks for tailwindcss in
	// a node_modules above the stylesheet.
	if packages := filepath.Dir(filepath.Dir(tailwind)); filepath.Base(packages) == "node_modules" {
		if err := os.Symlink(packages, filepath.Join(tmp, "node_modules")); err != nil {
			return err
		}
	}

	found := make([]string, len(cases))
	errs := make([]error, len(cases))
	free := make(chan bool, 4)
	var wg sync.WaitGroup
	for i, c := range cases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			free <- true
			defer func() { <-free }()
			found[i], errs[i] = c.compare(filepath.Join(tmp, fmt.Sprint(i)), tailwind, go4wind)
		}()
	}
	wg.Wait()
	for i, c := range cases {
		if found[i] != "" {
			fmt.Printf("%d  %s\n", c.Report, found[i])
		}
	}
	return errors.Join(errs...)
}

func (c *reportCase) compare(dir, tailwind, go4wind string) (string, error) {
	files := map[string]string{"input.css": c.CSS, "page.html": fmt.Sprintf("<p class=\"%s\">\n", c.Classes)}
	for name, text := range c.Files {
		files[name] = text
	}
	for name, text := range files {
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			return "", err
		}
	}

	var css, said [2]string
	for i, command := range []string{tailwind, go4wind} {
		// Outside of the folder, so that the second command doesn't read it
		out := fmt.Sprintf("%s-%d.css", dir, i)
		cmd := exec.Command(command, "-i", "input.css", "-o", out)
		cmd.Dir = dir
		cmd.WaitDelay = time.Second
		timer := time.AfterFunc(time.Minute, func() { cmd.Process.Kill() })
		text, err := cmd.CombinedOutput()
		timer.Stop()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			return "", err
		}
		if err != nil {
			said[i] = strings.TrimSpace(string(text))
			continue
		}
		built, err := os.ReadFile(out)
		if err != nil {
			return "", err
		}
		css[i] = string(built)
	}
	switch {
	case said[0] != "" && said[1] != "":
		return "both stop, go4wind with: " + lastLine(said[1]), nil
	case said[0] != "":
		return "only Tailwind stops", nil
	case said[1] != "":
		return "only go4wind stops: " + lastLine(said[1]), nil
	case css[0] != css[1]:
		return "the CSS differs", nil
	}
	return "", nil
}

func lastLine(s string) string {
	return s[strings.LastIndex(s, "\n")+1:]
}
