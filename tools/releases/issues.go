package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Each engine has one issue while there is a release that it does not match. The
// issue has the newest report, and is closed when the engine has caught up.

func issuesCommand(ctx context.Context, folder string) error {
	t := tracker{
		api:        os.Getenv("GITHUB_API_URL"),
		repository: os.Getenv("GITHUB_REPOSITORY"),
		token:      os.Getenv("GITHUB_TOKEN"),
		author:     "github-actions[bot]",
		log:        os.Stdout,
	}
	if t.api == "" || t.repository == "" || t.token == "" {
		return errors.New("issues needs the GITHUB_API_URL, GITHUB_REPOSITORY and GITHUB_TOKEN of a workflow")
	}
	news, err := check(ctx)
	if err != nil {
		return err
	}
	reports, err := readReports(folder)
	if err != nil {
		return err
	}
	return t.file(ctx, news, reports, workflowRun())
}

// readReports reads what compare has written, for each major version.
func readReports(folder string) (map[int]*comparison, error) {
	reports := map[int]*comparison{}
	err := filepath.WalkDir(folder, func(name string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && name == folder {
			return nil // nothing was compared
		}
		if err != nil || d.IsDir() || filepath.Ext(name) != ".json" {
			return err
		}
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		c := &comparison{}
		if err := json.Unmarshal(b, c); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if engineFor(c.Major) == nil {
			return fmt.Errorf("%s: no engine for version %d", name, c.Major)
		}
		reports[c.Major] = c
		return nil
	})
	return reports, err
}

// file brings the issues up to date. run is the page of the workflow run.
func (t tracker) file(ctx context.Context, all []news, reports map[int]*comparison, run string) error {
	issues, err := t.list(ctx)
	if err != nil {
		return err
	}
	for _, n := range all {
		last := issues[n.major]
		isOpen := last != nil && last.State == "open"
		if !n.isNew() {
			if isOpen {
				fmt.Fprintf(t.log, "%v: closing issue %d\n", n, last.Number)
				err = t.comment(ctx, last, fmt.Sprintf("The engine matches Tailwind CSS %s now.", n.engine))
				if err == nil {
					err = t.change(ctx, last, map[string]string{"state": "closed", "state_reason": "completed"})
				}
				if err != nil {
					return err
				}
			}
			continue
		}

		title, body := n.issue(reports[n.major], run)
		switch version := versionOf(body); {
		case last == nil, !isOpen && versionOf(last.Body) != version:
			fmt.Fprintf(t.log, "%v: a new issue\n", n)
			err = t.create(ctx, title, body)
		case !isOpen:
			fmt.Fprintf(t.log, "%v: issue %d about it was closed\n", n, last.Number)
		case last.Title == title && withoutRun(last.Body) == withoutRun(body):
			fmt.Fprintf(t.log, "%v: issue %d says so\n", n, last.Number)
		default:
			fmt.Fprintf(t.log, "%v: issue %d gets the new report\n", n, last.Number)
			err = t.change(ctx, last, map[string]string{"title": title, "body": body})
			// An edit tells nobody, but a comment does
			if err == nil && versionOf(last.Body) != version {
				err = t.comment(ctx, last, fmt.Sprintf("Tailwind CSS %s is out, and the report above is about it now.", version))
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// issue writes the issue about a release. c is nil when there is no comparison.
func (n news) issue(c *comparison, run string) (title, body string) {
	version := n.newest
	switch {
	case n.engine == "":
		title = fmt.Sprintf("Tailwind CSS %s is out, and there is no engine for it", version)
		body = fmt.Sprintf("%s is a new major version. The repository has an engine for each of the major versions before it, and tools/releases follows only those.", releaseLink(version))
	case c == nil:
		body = fmt.Sprintf("%s is newer than the engine in %s, which matches %s. The comparison of the two failed before there was a report. [The run](%s) says why.",
			releaseLink(version), code(engineFor(n.major).folder+"/"), n.engine, run)
	default:
		version, body = c.Version, c.markdown()
	}
	if title == "" {
		title = fmt.Sprintf("Tailwind CSS %s is out, the engine matches %s", version, n.engine)
	}
	return title, fmt.Sprintf("<!-- tailwind-release: %s -->\n%s", version, strings.TrimSpace(body))
}

var issueVersion = regexp.MustCompile(`^<!-- tailwind-release: (\d+\.\d+\.\d+) -->`)

// versionOf returns the release that an issue of this program is about.
func versionOf(body string) string {
	if m := issueVersion.FindStringSubmatch(body); m != nil {
		return m[1]
	}
	return ""
}

// withoutRun leaves out what is another one in each run.
func withoutRun(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	return regexp.MustCompile(`/actions/runs/\d+`).ReplaceAllString(body, "")
}

// ---- GitHub

// A tracker has the issues of a repository on GitHub.
type tracker struct {
	api        string
	repository string // owner/name
	token      string
	author     string // who the token belongs to
	log        io.Writer
}

type issue struct {
	Number int
	State  string // open or closed
	Title  string
	Body   string
	User   struct{ Login string }
}

// list returns the newest issue of this program for each major version.
func (t tracker) list(ctx context.Context) (map[int]*issue, error) {
	const size = 100
	found := map[int]*issue{}
	for page := 1; ; page++ {
		var issues []*issue
		path := fmt.Sprintf("/issues?state=all&sort=created&direction=desc&per_page=%d&page=%d", size, page)
		if err := t.call(ctx, http.MethodGet, path, nil, &issues); err != nil {
			return nil, err
		}
		for _, i := range issues {
			// Anyone can write an issue that looks like one of these
			if r, ok := parseRelease(versionOf(i.Body)); ok && i.User.Login == t.author && found[r.major] == nil {
				found[r.major] = i
			}
		}
		if len(issues) < size {
			return found, nil
		}
	}
}

func (t tracker) create(ctx context.Context, title, body string) error {
	return t.call(ctx, http.MethodPost, "/issues", map[string]string{"title": title, "body": body}, nil)
}

func (t tracker) change(ctx context.Context, i *issue, fields map[string]string) error {
	return t.call(ctx, http.MethodPatch, "/issues/"+strconv.Itoa(i.Number), fields, nil)
}

func (t tracker) comment(ctx context.Context, i *issue, text string) error {
	return t.call(ctx, http.MethodPost, "/issues/"+strconv.Itoa(i.Number)+"/comments", map[string]string{"body": text}, nil)
}

func (t tracker) call(ctx context.Context, method, path string, body, result any) error {
	var content io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		content = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, t.api+"/repos/"+t.repository+path, content)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+t.token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s\n%s", method, req.URL, res.Status, b)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(b, result)
}
