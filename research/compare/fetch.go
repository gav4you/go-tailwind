package main

import (
	"archive/zip"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/research/modules"
)

// A job is one stylesheet to build.
type job struct {
	Name    string // unique
	Module  string
	Version string
	Dir     string // the folder to run in, from DIR
	Input   string // from Dir
	Config  string `json:",omitempty"` // from Dir
}

var (
	entry3  = regexp.MustCompile(`@tailwind\s+(base|components|utilities)|@import\s+["']tailwindcss/(base|components|utilities)["']`)
	entry4  = regexp.MustCompile(`@import\s+(url\()?["']tailwindcss(/(theme|preflight|utilities|index)(\.css)?)?["']`)
	comment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	banner  = regexp.MustCompile(`tailwindcss v\d+\.\d+\.\d+[-.\w]* \| MIT`)
	config  = regexp.MustCompile(`(^|/)tailwind\.config\.(js|cjs|mjs|ts|cts|mts)$`)
	// Neither Tailwind reads these.
	media = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|avif|ico|icns|bmp|tiff?|psd|woff2?|ttf|otf|eot|mp[34]|webm|ogg|wav|mov|avi|pdf|zip|gz|tgz|bz2|xz|zst|7z|rar|jar|wasm|exe|dll|so|dylib|a|o|bin|dat|db|sqlite3?|parquet|onnx|gguf|glb|pack|idx|map)$`)
)

// fetch downloads the projects of a survey that use a version of Tailwind, and
// writes the list of their stylesheets.
func fetch(surveys []string, dir, version string) error {
	var list []row // the same project can be in several surveys
	for _, survey := range surveys {
		rows, err := readSurvey(survey, version)
		if err != nil {
			return err
		}
		list = append(list, rows...)
	}
	slices.SortFunc(list, func(a, b row) int { return cmp.Compare(a.module, b.module) })
	list = slices.CompactFunc(list, func(a, b row) bool { return a.module == b.module })
	var jobs []job
	var mu sync.Mutex
	var done sync.WaitGroup
	work := make(chan row)
	for range 12 {
		done.Go(func() {
			for r := range work {
				found, err := download(r, dir, version)
				mu.Lock()
				if err != nil {
					fmt.Fprintf(os.Stderr, "%s: %v\n", r.module, err)
				}
				jobs = append(jobs, found...)
				mu.Unlock()
			}
		})
	}
	for _, r := range list {
		work <- r
	}
	close(work)
	done.Wait()
	return writeJobs(dir, len(list), jobs)
}

func writeJobs(dir string, projects int, jobs []job) error {
	slices.SortFunc(jobs, func(a, b job) int { return cmp.Compare(a.Name, b.Name) })
	data, err := json.MarshalIndent(jobs, "", " ")
	if err != nil {
		return err
	}
	fmt.Printf("%d projects, %d stylesheets\n", projects, len(jobs))
	return os.WriteFile(filepath.Join(dir, "jobs.json"), append(data, '\n'), 0o644)
}

// local writes the list of stylesheets of the projects that are in DIR/p
// already, such as copies of repositories that aren't Go modules.
func local(dir, version string) error {
	dirs, err := os.ReadDir(filepath.Join(dir, "p"))
	if err != nil {
		return err
	}
	var jobs []job
	for _, d := range dirs {
		root := filepath.Join(dir, "p", d.Name())
		var found finder
		err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			switch {
			case d.IsDir() && d.Name() == "node_modules":
				return filepath.SkipDir
			case d.Type().IsRegular() && !media.MatchString(name):
				if info, err := d.Info(); err != nil || info.Size() > largestFile {
					return err
				}
				text, err := os.ReadFile(file)
				if err != nil {
					return err
				}
				found.add(filepath.ToSlash(name), string(text), version)
			}
			return nil
		})
		if err != nil {
			return err
		}
		more, err := found.jobs(d.Name(), row{module: d.Name()}, version)
		if err != nil {
			return err
		}
		jobs = append(jobs, more...)
	}
	return writeJobs(dir, len(dirs), jobs)
}

type row struct{ module, version string }

func readSurvey(name, version string) ([]row, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	tailwind := slices.Index(rows[0], "tailwind")
	var list []row
	for _, r := range rows[1:] {
		if r[tailwind] == version {
			list = append(list, row{r[0], r[1]})
		}
	}
	return list, nil
}

const (
	largestFile   = 5 << 20
	largestModule = 200 << 20
)

// download writes the files of a module that a scanner could read to
// DIR/p/NAME, and finds its stylesheets.
func download(r row, dir, version string) ([]job, error) {
	m, err := modules.Load(r.module, r.version)
	if err != nil {
		return nil, err
	}
	name := strings.ReplaceAll(r.module, "/", "_")
	root := filepath.Join(dir, "p", name)
	var found finder
	size := uint64(0)
	for _, file := range m.Files {
		name := m.Name(file)
		if !filepath.IsLocal(name) || media.MatchString(name) || file.UncompressedSize64 > largestFile || strings.Contains(name, "node_modules/") {
			continue
		}
		if size += file.UncompressedSize64; size > largestModule {
			return nil, fmt.Errorf("larger than %d MB", largestModule>>20)
		}
		text, err := unpack(file, filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		found.add(name, text, version)
	}
	return found.jobs(name, r, version)
}

// finder collects the files of a project that say where its stylesheets are.
type finder struct{ sheets, configs, packages []string }

func (f *finder) add(name, text, version string) {
	entry := entry4
	if version == "3" {
		entry = entry3
	}
	switch base := path.Base(name); {
	case slices.Contains([]string{".css", ".pcss", ".postcss"}, path.Ext(name)):
		if entry.MatchString(comment.ReplaceAllString(text, "")) && !banner.MatchString(text[:min(len(text), 4<<10)]) {
			f.sheets = append(f.sheets, name)
		}
	case config.MatchString(name):
		f.configs = append(f.configs, name)
	case base == "package.json":
		f.packages = append(f.packages, path.Dir(name))
	}
}

// jobs returns the builds of the project in p/NAME.
func (f *finder) jobs(name string, r row, version string) ([]job, error) {
	sheets, configs, packages := f.sheets, f.configs, f.packages
	slices.SortFunc(configs, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(a, b))
	})
	var jobs []job
	for _, sheet := range sheets {
		j := job{Name: name + "@" + strings.ReplaceAll(sheet, "/", "_"), Module: r.module, Version: r.version}
		in := "."
		if version == "3" {
			// The config next to the stylesheet or above it, or else any.
			found := ""
			for folder := path.Dir(sheet); found == ""; folder = path.Dir(folder) {
				for _, c := range configs {
					if path.Dir(c) == folder {
						found = c
						break
					}
				}
				if folder == "." {
					break
				}
			}
			if found == "" && len(configs) > 0 {
				found = configs[0]
			}
			if found != "" {
				in = path.Dir(found)
				j.Config = path.Base(found)
			}
		} else {
			for folder := path.Dir(sheet); ; folder = path.Dir(folder) {
				if slices.Contains(packages, folder) || folder == "." {
					in = folder
					break
				}
			}
		}
		j.Dir = path.Join("p", name, in)
		input, err := filepath.Rel(in, sheet)
		if err != nil {
			return nil, err
		}
		j.Input = input
		jobs = append(jobs, j)
	}
	return jobs, nil
}

func unpack(file *zip.File, target string) (string, error) {
	r, err := file.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, largestFile))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	return string(data), os.WriteFile(target, data, 0o644)
}
