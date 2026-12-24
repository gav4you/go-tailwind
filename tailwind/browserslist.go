package tailwind

// Port of browserslist (MIT, Andrey Sitnik) as bundled in tailwindcss 3's
// peers/index.js, where autoprefixer asks it for the browsers to write prefixes
// for: node.js (the search for a config), parse.js and index.js (the queries).
// The versions of the browsers, their release dates and shares of use are in
// autoprefixer_data.json.
//
// A query that needs other data is an error. The bundle has no shares of use by
// country and no features either; Electron's versions and configs in packages
// are left out here. Versions of Node.js select nothing, for they have no
// prefixes.

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsmodule"
)

// ---------------------------------------------------------------- config

// browsers returns the browsers to write prefixes for: those that the
// project's browserslist config selects, or else browserslist's defaults. It
// looks for the config from a stylesheet or a folder on.
func (c *Context) browsers(from string) []string {
	return c.browsersOr(func() map[string][]string { return c.browserslistConfig(from) })
}

// browsersOr returns the browsers that the environment names, or those of a
// config, and those of Options.Browsers.
func (c *Context) browsersOr(findConfig func() map[string][]string) []string {
	queries, ok := c.browserQueries(findConfig)
	switch {
	case ok:
	case len(c.opts.Browsers) == 0:
		return loadAPData().selected
	default:
		queries = []string{"defaults"}
	}
	return selectBrowsers(slices.Concat(queries, c.opts.Browsers))
}

// browserQueries returns the queries of the environment or of a config, if there
// are any.
func (c *Context) browserQueries(findConfig func() map[string][]string) (queries []string, ok bool) {
	if queries := os.Getenv("BROWSERSLIST"); queries != "" {
		return []string{queries}, true
	}
	var config map[string][]string
	if path := os.Getenv("BROWSERSLIST_CONFIG"); path != "" {
		path = absPath(path)
		if config = c.readBrowserslist(path); config == nil {
			fail("browserslist: Can't read %s config", path)
		}
	} else {
		config = findConfig()
	}
	env := cmp.Or(os.Getenv("BROWSERSLIST_ENV"), os.Getenv("NODE_ENV"), "production")
	for _, section := range []string{env, "defaults"} {
		if queries, ok := config[section]; ok {
			return queries, true
		}
	}
	return nil, false
}

// browserslistConfig returns the queries of each section of the config that is
// nearest to a stylesheet or a folder, from there up. It is nil if there is
// none.
func (c *Context) browserslistConfig(from string) map[string][]string {
	dir := absPath(from)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	for ; ; dir = filepath.Dir(dir) {
		var config map[string][]string
		in := ""
		for _, name := range []string{"package.json", "browserslist", ".browserslistrc"} {
			found := c.readBrowserslist(filepath.Join(dir, name))
			if found != nil && config != nil {
				fail("browserslist: %s contains both %s and %s with browsers", dir, name, in)
			}
			if found != nil {
				config, in = found, name
			}
		}
		if config != nil || dir == filepath.Dir(dir) {
			return config
		}
	}
}

// readBrowserslist reads the config in a package.json or in a file of its own.
// It is nil if there is none.
func (c *Context) readBrowserslist(path string) map[string][]string {
	read := c.opts.ReadFile
	if read == nil {
		read = jsmodule.FromDisk
	}
	isPackage := filepath.Base(path) == "package.json"
	b, err := read(path)
	if err != nil {
		if st, e := os.Stat(path); e != nil || st.IsDir() || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if !isPackage {
			fail("browserslist: %v", err)
		}
	}
	text := strings.TrimPrefix(string(b), "\ufeff")
	if !isPackage {
		return parseBrowserslist(text, path)
	}
	var pkg map[string]any
	if err == nil {
		err = json.Unmarshal([]byte(text), &pkg)
	}
	if err != nil {
		c.warn("browserslist: could not parse " + path + ", so it is ignored: " + err.Error())
		return nil
	}
	if pkg["browserlist"] != nil && pkg["browserslist"] == nil {
		fail("browserslist: `browserlist` key instead of `browserslist` in %s", path)
	}
	config := map[string][]string{}
	switch v := pkg["browserslist"].(type) {
	case nil:
		return nil
	case map[string]any:
		for section, queries := range v {
			addBrowserQueries(config, section, queries, path)
		}
	default:
		addBrowserQueries(config, "defaults", v, path)
	}
	return config
}

// addBrowserQueries adds a section of a package.json: a string or an array of
// strings. An empty string is as if it was not there.
func addBrowserQueries(config map[string][]string, section string, queries any, path string) {
	list, ok := queries.([]any)
	if !ok {
		if list = []any{queries}; queries == "" {
			return
		}
	}
	config[section] = []string{}
	for _, q := range list {
		s, ok := q.(string)
		if !ok {
			fail("browserslist: Browserslist config should be a string or an array of strings with browser queries (in %s)", path)
		}
		config[section] = append(config[section], s)
	}
}

// parseBrowserslist reads a .browserslistrc: a query a line, below the names
// of the sections it is for.
func parseBrowserslist(text, path string) map[string][]string {
	sections := []string{"defaults"}
	config := map[string][]string{"defaults": {}}
	text = apRe(`#[^\n]*`).ReplaceAllString(text, "")
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ',' }) {
		if line = jsTrim(line); line == "" {
			continue
		}
		if m := apRe(`^\[(.+)]$`).FindStringSubmatch(line); m != nil {
			sections = strings.Split(jsTrim(m[1]), " ")
			for _, s := range sections {
				if config[s] != nil {
					fail("browserslist: Duplicate section %s in Browserslist config %s", s, path)
				}
				config[s] = []string{}
			}
			continue
		}
		for _, s := range sections {
			config[s] = append(config[s], line)
		}
	}
	return config
}

// ---------------------------------------------------------------- queries

// selectBrowsers returns the browsers that the queries select together, such
// as "chrome 129".
func selectBrowsers(queries []string) []string {
	selected := map[string]bool{}
	first := true
	for _, text := range queries {
		for _, q := range splitBrowserQueries(text) {
			query, not := strings.CutPrefix(q.text, "not ")
			if not && first {
				fail("browserslist: Write any browsers query (for instance, `defaults`) before `%s`", q.text)
			}
			first = false
			found := map[string]bool{}
			for _, b := range loadAPData().query(query, q.text) {
				found[b] = true
			}
			if !not && !q.and {
				maps.Copy(selected, found)
			} else {
				maps.DeleteFunc(selected, func(b string, _ bool) bool { return found[b] == not })
			}
		}
	}
	return slices.Sorted(maps.Keys(selected))
}

type browserQuery struct {
	text string
	and  bool // it narrows down what those before it selected
}

// splitBrowserQueries splits "last 2 versions and > 1%, not dead" at each and,
// or and comma. It looks for them from the end, as parse.js does.
func splitBrowserQueries(text string) []browserQuery {
	var out []browserQuery
	for i := len(text) - 1; i >= 0; i-- {
		if m := apRe(`(?i)^(?:(\s+and\s+)|,\s*|\s+or\s+)(.*)`).FindStringSubmatch(text[i:]); m != nil {
			out = append(out, browserQuery{m[2], m[1] != ""})
			text = text[:i]
		} else if i == 0 {
			out = append(out, browserQuery{text: jsTrim(text)})
		}
	}
	slices.Reverse(out)
	return out
}

// now is a variable for tests: "last 2 years" depends on it.
var now = time.Now

// query returns the browsers that one query selects. In messages it is
// original.
func (d *apDataT) query(query, original string) []string {
	var m []string
	is := func(re string) bool {
		m = apRe(re).FindStringSubmatch(query)
		return m != nil
	}
	// all collects what pick returns for each browser.
	all := func(pick func(a *apAgent) []string) (out []string) {
		for _, name := range d.agentNames {
			out = append(out, pick(d.agents[name])...)
		}
		return out
	}
	since := func(seconds float64) []string {
		return all(func(a *apAgent) []string {
			return a.those(func(v apVersion) bool { return v.released && v.date >= seconds })
		})
	}
	unreleased := func(v apVersion) bool { return !v.released }
	browser := func(name string) *apAgent {
		a := d.agent(name)
		if a == nil {
			fail("browserslist: Unknown browser %s", name)
		}
		return a
	}
	switch {
	case is(`(?i)^(?:last\s+\d+\s+node\s+(?:major\s+)?versions?|node\s+[\d.]+(?:\s*-\s*[\d.]+)?|node\s*[<>]=?\s*[\d.]+|current\s+node|maintained\s+node\s+versions|unreleased\s+electron\s+versions?)$`):
		return nil
	case is(`(?i)^last\s+(\d+)\s+major\s+versions?$`):
		return all(func(a *apAgent) []string { return d.last(a, m[1], true) })
	case is(`(?i)^last\s+(\d+)\s+versions?$`):
		return all(func(a *apAgent) []string { return d.last(a, m[1], false) })
	case is(`(?i)^(?:(?:last\s+\d+\s+)?electron\s.*|electron\s*[<>].*|(?:[<>]=?\s*|cover\s+)[\d.]+%\s+in\s.*|(?:(?:fully|partially)\s+)?supports\s.*|extends\s.*|browserslist config)$`):
		fail("browserslist: the query `%s` is not supported here: name the browsers and their versions instead", original)
	case is(`(?i)^last\s+(\d+)\s+(\w+)\s+(major\s+)?versions?$`):
		return d.last(browser(m[2]), m[1], m[3] != "")
	case is(`(?i)^unreleased\s+versions$`):
		return all(func(a *apAgent) []string { return a.those(unreleased) })
	case is(`(?i)^unreleased\s+(\w+)\s+versions?$`):
		return browser(m[1]).those(unreleased)
	case is(`(?i)^last\s+(\d*.?\d+)\s+years?$`):
		years, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return nil
		}
		return since(float64(now().UnixMilli())/1000 - float64(years*365.259641*24*60*60))
	case is(`(?i)^since (\d+)(?:-(\d+))?(?:-(\d+))?$`):
		part := func(i int) int {
			n, _ := strconv.Atoi(cmp.Or(m[i], "1"))
			return n
		}
		return since(float64(time.Date(part(1), time.Month(part(2)), part(3), 0, 0, 0, 0, time.UTC).Unix()))
	case is(`^([<>]=?)\s*(\d+|\d+\.\d+|\.\d+)%$`):
		compare, share := comparison(m[1]), jsmath.ParseFloat(m[2])
		return all(func(a *apAgent) []string {
			return a.those(func(v apVersion) bool { return compare(v.usage, share) })
		})
	case is(`(?i)^cover\s+(\d+|\d+\.\d+|\.\d+)%$`):
		return d.cover(jsmath.ParseFloat(m[1]))
	case is(`(?i)^(\w+)\s+([\d.]+)\s*-\s*([\d.]+)$`):
		a := browser(m[1])
		from, to := jsmath.ParseFloat(cmp.Or(a.version(m[2]), m[2])), jsmath.ParseFloat(cmp.Or(a.version(m[3]), m[3]))
		return a.those(func(v apVersion) bool {
			n := jsmath.ParseFloat(v.name)
			return v.released && n >= from && n <= to
		})
	case is(`^(\w+)\s*([<>]=?)\s*([\d.]+)$`):
		a, compare := browser(m[1]), comparison(m[2])
		version := jsmath.ParseFloat(cmp.Or(a.exactVersion(m[3]), m[3]))
		return a.those(func(v apVersion) bool {
			n := v.name
			if _, to, ok := strings.Cut(n, "-"); ok && m[2][0] == '>' {
				n = to // 15.2-15.3 is also above 15.2
			}
			return v.released && compare(jsmath.ParseFloat(n), version)
		})
	case is(`(?i)^(?:firefox|ff|fx)\s+esr$`):
		return d.firefoxESR
	case is(`(?i)(?:operamini|op_mini)\s+all`):
		return []string{"op_mini all"}
	case is(`(?i)^phantomjs\s+1.9$`):
		return []string{"safari 5"}
	case is(`(?i)^phantomjs\s+2.1$`):
		return []string{"safari 6"}
	case is(`(?i)^(\w+)\s+(tp|[\d.]+)$`):
		a, version := browser(m[1]), m[2]
		if strings.EqualFold(version, "tp") {
			version = "TP"
		}
		other := version + ".0"
		if strings.Contains(version, ".") {
			other = strings.TrimSuffix(version, ".0")
		}
		found := cmp.Or(a.version(version), a.version(other))
		if found == "" {
			fail("browserslist: Unknown version %s of %s", version, m[1])
		}
		return []string{a.name + " " + found}
	case is(`(?i)^defaults$`):
		return d.selected
	case is(`(?i)^dead$`):
		return d.dead
	}
	if d.agent(original) != nil {
		fail("browserslist: Specify versions in Browserslist query for browser %s", query)
	}
	fail("browserslist: Unknown browser query `%s`. Maybe you are using old Browserslist or made typo in query.", original)
	return nil
}

var browserAliases = map[string]string{
	"fx": "firefox", "ff": "firefox", "ios": "ios_saf", "explorer": "ie", "blackberry": "bb", "explorermobile": "ie_mob",
	"operamini": "op_mini", "operamobile": "op_mob", "chromeandroid": "and_chr", "firefoxandroid": "and_ff", "ucandroid": "and_uc", "qqandroid": "and_qq",
}

// agent returns the browser of that name, or nil.
func (d *apDataT) agent(name string) *apAgent {
	name = strings.ToLower(name)
	return d.agents[cmp.Or(browserAliases[name], name)]
}

// those lists the versions that pick chooses.
func (a *apAgent) those(pick func(v apVersion) bool) (out []string) {
	for _, v := range a.versions {
		if pick(v) {
			out = append(out, a.name+" "+v.name)
		}
	}
	return out
}

// exactVersion returns the name of a version, which may be a range that begins
// or ends with it, or "".
func (a *apAgent) exactVersion(version string) string {
	for _, v := range a.versions {
		if v.name == version || slices.Contains(strings.Split(v.name, "-"), version) {
			return v.name
		}
	}
	return ""
}

// version is exactVersion, but the only version of a browser has every name.
func (a *apAgent) version(version string) string {
	if len(a.versions) == 1 {
		return a.versions[0].name
	}
	return a.exactVersion(version)
}

// last returns the last n versions of a browser, or all of its last n major
// versions.
func (d *apDataT) last(a *apAgent, n string, major bool) []string {
	list := a.those(func(v apVersion) bool { return v.released })
	count, _ := strconv.Atoi(n) // the greatest int if it is out of range
	tail := func(n int) []string {
		if n > 0 && n < len(list) {
			return list[len(list)-n:]
		}
		return list
	}
	majorOf := func(version string) int {
		_, version, _ = strings.Cut(version, " ")
		version, _, _ = strings.Cut(version, ".")
		n, _ := strconv.Atoi(version)
		return n
	}
	if !major {
		list = tail(count)
	} else {
		var majors []int
		for _, v := range list {
			if n := majorOf(v); !slices.Contains(majors, n) {
				majors = append(majors, n)
			}
		}
		if count > 0 && count <= len(majors) {
			lowest := majors[len(majors)-count]
			i := len(list)
			for i > 0 && majorOf(list[i-1]) >= lowest {
				i--
			}
			list = list[i:]
		}
	}
	// The versions of Android's browser and of Opera Mobile jump to those of
	// Chrome, so that there is only the latest of these.
	jump := 0
	switch a.name {
	case "android":
		chrome := d.last(d.agents["chrome"], "0", false)
		jump = len(chrome) - slices.Index(chrome, "chrome 37")
	case "op_mob":
		jump = majorOf(list[len(list)-1]) - 14 + 1
	default:
		return list
	}
	return tail(max(count-jump, 0) + 1)
}

// cover returns the most used browsers that have a share of use together.
func (d *apDataT) cover(share float64) []string {
	type use struct {
		browser string
		share   float64
	}
	var uses []use
	for _, name := range d.agentNames {
		// JavaScript goes through whole numbers first, which matters for those
		// with the same share.
		for _, whole := range []bool{true, false} {
			for _, v := range d.agents[name].versions {
				if _, err := strconv.Atoi(v.name); (err == nil) == whole {
					uses = append(uses, use{name + " " + v.name, v.usage})
				}
			}
		}
	}
	slices.SortStableFunc(uses, func(a, b use) int { return cmp.Compare(b.share, a.share) })
	var out []string
	sum := 0.0
	for _, u := range uses {
		if u.share == 0 {
			break
		}
		sum += u.share
		out = append(out, u.browser)
		if sum >= share {
			break
		}
	}
	return out
}

func comparison(sign string) func(a, b float64) bool {
	switch sign {
	case ">":
		return func(a, b float64) bool { return a > b }
	case ">=":
		return func(a, b float64) bool { return a >= b }
	case "<":
		return func(a, b float64) bool { return a < b }
	}
	return func(a, b float64) bool { return a <= b }
}
