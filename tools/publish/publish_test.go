// Package publish has only the tests of publish.sh. They run it in throwaway
// repositories, with one more in place of GitHub, and a small program in place of
// go4wind. No tag gets out of these.
package publish

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// files is a project that publish.sh can publish: two modules, of which the second
// uses the first, and what else the script reads or changes.
var files = map[string]string{
	"CHANGELOG.md":                 "# Changelog\n\n## v1.1.0 (not released yet)\n\nMore.\n\n## v1.0.0 (not released yet)\n\nThe first.\n",
	"README.md":                    "    go run github.com/gav4you/go4wind/cmd/go4wind@v0.0.0\n",
	".github/workflows/test.yml":   "name: test\n",
	"tools/api/main.go":            "package main\n\nfunc main() {}\n",
	"go.mod":                       "module github.com/gav4you/go4wind\n\ngo 1.24\n",
	"cmd/go4wind/main.go":          "package main\n\nimport \"github.com/gav4you/go4wind/build\"\n\nfunc main() { build.Main(\"go4wind\") }\n",
	"build/build.go":               program,
	"go4windjs/go.mod":             "module github.com/gav4you/go4wind/go4windjs\n\ngo 1.24\n\nrequire github.com/gav4you/go4wind v0.0.0\n\nreplace github.com/gav4you/go4wind => ../\n",
	"go4windjs/go.sum":             "",
	"go4windjs/cmd/go4windjs/a.go": "package main\n\nimport \"github.com/gav4you/go4wind/build\"\n\nfunc main() { build.Main(\"go4windjs\") }\n",
}

const program = `package build

import (
	"fmt"
	"os"
	"runtime/debug"
)

// Main prints the version for "-version", and writes a stylesheet for "-i input.css -o app.css".
func Main(name string) {
	if len(os.Args) == 2 {
		info, _ := debug.ReadBuildInfo()
		fmt.Printf("%s %s, made for a test\n", name, info.Main.Version)
		return
	}
	if err := os.WriteFile(os.Args[4], []byte(".p-4 { padding: 1rem }\n"), 0o644); err != nil {
		panic(err)
	}
}
`

// gh is in place of GitHub's command. It answers what a file says about the commit,
// and remembers the workflows that it was asked to start.
const gh = `#!/bin/sh
case "$1 $2" in
"api repos/$GITHUB_REPOSITORY/actions/workflows/"*)
	commit=${2##*head_sha=}
	workflow=${2##*/workflows/}
	file=$RUNS/${workflow%%.*}-${commit%%&*}
	if [ ! -e "$file" ]; then file=$RUNS/none; fi
	exec jq --raw-output "$4" "$file"
	;;
"workflow run") echo "$*" >> "$RUNS/started" ;;
*) echo "gh $*?" >&2 && exit 1 ;;
esac
`

// repo is a clone of a repository, with another one as its origin.
type repo struct {
	t      *testing.T
	dir    string
	origin string
	runs   string   // what GitHub says about commits, for gh
	env    []string // for the script
}

func (r *repo) try(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = r.dir, append(os.Environ(), r.env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	out, err := r.try("git", args...)
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(out)
}

func (r *repo) write(name, text string) {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

// replace changes a file, in which the text has to be.
func (r *repo) replace(name, old, text string) {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		r.t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		r.t.Fatalf("%s has no %q:\n%s", name, old, data)
	}
	r.write(name, strings.Replace(string(data), old, text, 1))
}

// commit is the newest one with this first line.
func (r *repo) commit(line string) string {
	r.t.Helper()
	for _, commit := range strings.Split(r.git("log", "--format=%H %s"), "\n") {
		if hash, subject, _ := strings.Cut(commit, " "); subject == line {
			return hash
		}
	}
	r.t.Fatalf("there is no commit %q", line)
	return ""
}

// ran says what a workflow did for a commit.
func (r *repo) ran(workflow, commit, status, conclusion string) {
	run := `{"status": "` + status + `", "conclusion": ` + conclusion + `, "html_url": "https://github.com/runs/1"}`
	path := filepath.Join(r.runs, workflow+"-"+commit)
	if err := os.WriteFile(path, []byte(`{"workflow_runs": [`+run+`]}`), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// again makes the commits of a version once more, from the files as they are.
func (r *repo) again(version string) {
	r.t.Helper()
	addon := r.commit("go4windjs v" + version)
	r.git("commit", "-a", "-m", "Version "+version)
	r.git("checkout", addon, "--", "go4windjs/go.mod", "go4windjs/go.sum")
	r.git("commit", "-a", "-m", "go4windjs v"+version)
}

func (r *repo) publish(args ...string) (string, error) {
	return r.try("bash", append([]string{"tools/publish/publish.sh"}, args...)...)
}

// clone gives a test a copy of both repositories.
func (r *repo) clone(t *testing.T) *repo {
	dir := t.TempDir()
	c := &repo{t: t, dir: dir, origin: filepath.Join(dir, "origin.git"), runs: filepath.Join(dir, "runs"), env: slices.Clone(r.env)}
	c.git("clone", "-q", "--bare", r.origin, c.origin)
	c.git("clone", "-q", c.origin, "clone")
	c.dir = filepath.Join(dir, "clone")
	c.env = append(c.env, "RUNS="+c.runs)
	if err := os.CopyFS(c.runs, os.DirFS(r.runs)); err != nil {
		t.Fatal(err)
	}
	return c
}

// prepared is a repository after "publish.sh prepare" for both versions, which GitHub
// has tested.
func prepared(t *testing.T) *repo {
	if runtime.GOOS != "linux" { // where publish.yml runs it
		t.Skip("publish.sh is for Linux")
	}
	for _, name := range []string{"bash", "git", "jq"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(err)
		}
	}
	dir := t.TempDir()
	r := &repo{t: t, dir: dir, origin: filepath.Join(dir, "origin.git"), runs: filepath.Join(dir, "runs"), env: []string{
		"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=A", "GIT_AUTHOR_EMAIL=a@example.com",
		"GIT_COMMITTER_NAME=A", "GIT_COMMITTER_EMAIL=a@example.com",
		"GITHUB_REPOSITORY=gav4you/go4wind",
		"GITHUB_ACTIONS=", "GITHUB_OUTPUT=", "GITHUB_STEP_SUMMARY=",
		"GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local",
	}}
	r.write("bin/gh", gh)
	r.write("runs/none", `{"workflow_runs": []}`)
	r.git("init", "-q", "--bare", "--initial-branch=main", r.origin)
	r.git("clone", "-q", r.origin, "clone")
	r.dir = filepath.Join(dir, "clone")
	script, err := os.ReadFile("publish.sh")
	if err != nil {
		t.Fatal(err)
	}
	r.write("tools/publish/publish.sh", string(script))
	for name, text := range files {
		r.write(name, text)
	}
	r.git("add", ".")
	r.git("commit", "-m", "Start")
	for _, version := range []string{"1.0.0", "1.1.0"} {
		if out, err := r.publish("prepare", "v"+version); err != nil {
			t.Fatalf("prepare v%s: %v\n%s", version, err, out)
		}
		for _, workflow := range []string{"test", "release"} {
			r.ran(workflow, r.commit("Version "+version), "completed", `"success"`)
		}
	}
	r.git("push", "-q", "origin", "HEAD:main")
	return r
}

// TestRefuse has what can be wrong before a version is out. The script has to name it,
// and must not publish anything.
func TestRefuse(t *testing.T) {
	ready := prepared(t)
	for name, test := range map[string]struct {
		change func(r *repo)
		want   []string
	}{
		"no version has been prepared": {
			func(r *repo) { r.git("reset", "-q", "--hard", r.commit("Start")) },
			[]string{"Not prepared: No version in CHANGELOG.md has a date, so there is none to publish. Not released yet: v1.0.0 v1.1.0."},
		},
		"the preparation broke off": {
			func(r *repo) { r.git("reset", "-q", "--hard", r.commit("Version 1.0.0")) },
			[]string{`Wrong preparation: v1.0.0 has a date in CHANGELOG.md, but there is no commit "go4windjs v1.0.0".`},
		},
		"a squash": {
			func(r *repo) {
				r.git("reset", "-q", "--soft", r.commit("Start"))
				r.git("commit", "-m", "Version 1.0.0 and 1.1.0")
			},
			[]string{
				`Wrong preparation: v1.0.0 has a date in CHANGELOG.md, but there is no commit "Version 1.0.0".`,
				`Wrong preparation: v1.0.0 has a date in CHANGELOG.md, but there is no commit "go4windjs v1.0.0".`,
				`Wrong preparation: v1.1.0 has a date in CHANGELOG.md, but there is no commit "Version 1.1.0".`,
			},
		},
		"a date that is none": {
			func(r *repo) {
				r.git("reset", "-q", "--hard", r.commit("Start"))
				r.replace("CHANGELOG.md", "v1.0.0 (not released yet)", "v1.0.0 (25.12.2026)")
			},
			[]string{`or a date like (2026-12-31): ## v1.0.0 (25.12.2026)`, "Not prepared: No version in CHANGELOG.md has a date"},
		},
		"one tag of two": {
			func(r *repo) { r.git("tag", "v1.0.0", r.commit("Version 1.0.0")) },
			[]string{"Wrong preparation: v1.0.0 has only one of its tags v1.0.0 and go4windjs/v1.0.0."},
		},
		"notes without a date": {
			func(r *repo) {
				r.replace("CHANGELOG.md", "## v1.1.0 (", "## v1.1.0 (not released yet)\n\n## v1.0.9 (")
				r.again("1.1.0")
				r.git("checkout", "HEAD~2", "--", "CHANGELOG.md")
				r.git("commit", "-m", "The notes as they were")
			},
			[]string{"Wrong preparation: The notes for v1.1.0 have no date in "},
		},
		"a version without the one before it": {
			func(r *repo) {
				r.git("checkout", "-q", r.commit("Start"))
				r.git("checkout", "origin/main", "--", "CHANGELOG.md")
				r.git("commit", "-m", "Version 1.1.0")
				r.git("merge", "-q", "-s", "ours", "-m", "Merge", "origin/main")
				r.git("checkout", "origin/main", "--", ".")
				r.git("commit", "-m", "Go on")
			},
			[]string{"Wrong preparation: v1.1.0 does not have the version before it, "},
		},
		"another commit of the add-on": {
			func(r *repo) {
				r.replace("go4windjs/go.mod", " v1.1.0", " v1.0.0")
				r.git("commit", "-a", "-m", "go4windjs v1.1.0")
			},
			[]string{"with another go.mod and go.sum in go4windjs.", "Wrong preparation: The add-on does not use v1.1.0 in "},
		},
		"other workflows": {
			func(r *repo) {
				r.write(".github/workflows/test.yml", "name: other tests\n")
				r.git("commit", "-a", "-m", "Change the tests")
				r.git("push", "-q", "origin", "HEAD:main")
			},
			[]string{
				"Wrong preparation: No branch has the workflows of v1.0.0, so GitHub would refuse the tag.",
				"Wrong preparation: No branch has the workflows of v1.1.0, so GitHub would refuse the tag.",
			},
		},
		"tests that have not passed": {
			func(r *repo) {
				if err := os.Remove(filepath.Join(r.runs, "test-"+r.commit("Version 1.0.0"))); err != nil {
					r.t.Fatal(err)
				}
				r.ran("release", r.commit("Version 1.0.0"), "in_progress", "null")
				r.ran("release", r.commit("Version 1.1.0"), "completed", `"failure"`)
			},
			[]string{
				`Not verified: The workflow "test" for v1.0.0 (`,
				") has not run.",
				`Not verified: The workflow "release" for v1.0.0 (`,
				") is not finished, see https://github.com/runs/1.",
				`Not verified: The workflow "release" for v1.1.0 (`,
				`) ended with "failure", see https://github.com/runs/1.`,
			},
		},
		"code that does not compile": {
			func(r *repo) {
				r.write("build/build.go", "package build\n\nfunc Main() {}\n")
				r.again("1.1.0")
			},
			[]string{"Not verified: v1.1.0 can't be installed.", "v1.0.0 can be installed and builds a stylesheet"},
		},
		"a program that does not work": {
			func(r *repo) {
				r.replace("cmd/go4wind/main.go", `build.Main("go4wind")`, `println("go4wind v7.0.0, which is wrong"); _ = build.Main`)
				r.again("1.1.0")
			},
			[]string{`Not verified: v1.1.0 says that it is the version "v7.0.0".`, "Not verified: v1.1.0 can be installed, but does not build a stylesheet."},
		},
		"the old name of the repository": {
			func(r *repo) { r.env = append(r.env, "GITHUB_REPOSITORY=gav4you/go-tailwind") },
			[]string{"Wrong name: The repository is called gav4you/go-tailwind."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := ready.clone(t)
			test.change(r)
			out, err := r.publish("tags")
			if err == nil {
				t.Errorf("it had nothing to say:\n%s", out)
			}
			for _, want := range append(test.want, "Nothing was published") {
				if !strings.Contains(out, want) {
					t.Errorf("it does not say %q:\n%s", want, out)
				}
			}
			r.published()
		})
	}
}

// published checks which tags are in the repository in place of GitHub, and for which
// versions the workflow that makes a release was started.
func (r *repo) published(versions ...string) {
	r.t.Helper()
	var tags, started []string
	for _, version := range versions {
		tags = append(tags, "go4windjs/"+version+" "+r.commit("go4windjs "+version), version+" "+r.commit("Version "+version[1:]))
		started = append(started, "workflow run release.yml --repo gav4you/go4wind -f tag="+version+" -f publish=true")
	}
	slices.Sort(tags)
	got := r.git("-C", r.origin, "for-each-ref", "--format=%(refname:short) %(*objectname)", "refs/tags")
	if want := strings.Join(tags, "\n"); got != want {
		r.t.Errorf("the tags are\n%s\nwant\n%s", got, want)
	}
	log, _ := os.ReadFile(filepath.Join(r.runs, "started"))
	if want := strings.Join(started, "\n"); strings.TrimSpace(string(log)) != want {
		r.t.Errorf("started\n%s\nwant\n%s", log, want)
	}
}

// TestPublish: with everything in place, "check" says so and changes nothing, "tags"
// publishes both versions, and after that there is nothing left.
func TestPublish(t *testing.T) {
	r := prepared(t).clone(t)
	out, err := r.publish("check")
	if err != nil || !strings.Contains(out, "Everything is ready to publish v1.0.0 v1.1.0.") {
		t.Fatalf("check: %v\n%s", err, out)
	}
	r.published()

	if out, err := r.publish("tags"); err != nil || !strings.Contains(out, "Published: v1.0.0 v1.1.0.") {
		t.Fatalf("tags: %v\n%s", err, out)
	}
	r.published("v1.0.0", "v1.1.0")

	r.git("fetch", "-q", "--tags")
	r.env = append(r.env, "GITHUB_ACTIONS=true")
	out, err = r.publish("tags")
	const want = "::error title=Already published::Each version with a date in CHANGELOG.md has its tags: v1.0.0 v1.1.0. Not released yet: v1.2.0.\n"
	if err == nil || !strings.Contains(out, want) {
		t.Errorf("once more: %v\n%s\nwant\n%s", err, out, want)
	}
	r.published("v1.0.0", "v1.1.0")
}

// TestPrepare has what "prepare" refuses, and what it says when it breaks off.
func TestPrepare(t *testing.T) {
	ready := prepared(t)
	for name, test := range map[string]struct {
		change  func(r *repo)
		version string
		want    string
	}{
		"no version":    {nil, "1.2", "Name the version like this: v1.2.0"},
		"no notes":      {nil, "v1.3.0", `CHANGELOG.md has no line "## v1.3.0 (not released yet)".`},
		"a second time": {nil, "v1.1.0", "v1.1.0 has a date in CHANGELOG.md, so it has been prepared already."},
		"changes": {
			func(r *repo) { r.write("README.md", "Something else\n") },
			"v1.2.0", "Commit or remove your changes first.",
		},
		"an add-on that does not compile": {
			func(r *repo) {
				r.write("go4windjs/cmd/go4windjs/a.go", "package main\n\nimport _ \"github.com/gav4you/go4wind/build\"\n\nfunc main() { x }\n")
				r.git("commit", "-a", "-m", "Break the add-on")
			},
			"v1.2.0", "The preparation broke off. This removes what it has made: git reset --hard ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := ready.clone(t)
			if test.change != nil {
				test.change(r)
			}
			before := r.git("rev-parse", "HEAD")
			out, err := r.publish("prepare", test.version)
			if err == nil || !strings.Contains(out, test.want) {
				t.Fatalf("got %v\n%s\nwant %q", err, out, test.want)
			}
			if _, command, ok := strings.Cut(out, "git reset --hard "); ok {
				r.git("reset", "-q", "--hard", strings.TrimSpace(command))
			}
			if now := r.git("rev-parse", "HEAD"); now != before {
				t.Errorf("it left the commit %s", r.git("log", "-1", "--oneline"))
			}
		})
	}
}

// TestCheckout: "publish.sh check" goes by the commit that the run of a workflow is for,
// so the run has to test that one. With github.ref it would take the newest commit that
// the branch has when a job starts.
func TestCheckout(t *testing.T) {
	workflows, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil || len(workflows) == 0 {
		t.Fatalf("there are no workflows: %v", err)
	}
	branch := regexp.MustCompile(`(?m)^\s*ref:.*\bgithub\.(ref|ref_name|head_ref)\b.*`)
	for _, workflow := range workflows {
		data, err := os.ReadFile(workflow)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range branch.FindAllString(string(data), -1) {
			t.Errorf("%s can test another commit than the one that the run is for:\n%s", workflow, line)
		}
	}
}
