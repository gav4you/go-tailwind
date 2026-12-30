package tailwind4

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

// upgradeCall is a call of one of the functions in Tailwind's upgrade tool.
type upgradeCall struct {
	Test, Name string
	V3         *bool // whether the project has version 3, nil when the function doesn't ask
	Design     int   // the number of the stylesheet
	Args       []json.RawMessage
	Result     json.RawMessage
}

// readUpgradeCalls returns the calls with these names, and the stylesheets that they are for.
func readUpgradeCalls(t *testing.T) (designs []string, calls []upgradeCall) {
	t.Helper()
	var data struct {
		Designs []string
		Calls   []upgradeCall
	}
	readRecorded(t, "../testdata/tailwind4/upgrade-parts.json.gz", &data)
	return data.Designs, data.Calls
}

// upgradeSteps are the functions of the tool that change a class name.
var upgradeSteps = map[string]func(*Upgrader, string) string{
	"migrateEmptyArbitraryValues":     (*Upgrader).fillBrackets,
	"migratePrefix":                   (*Upgrader).movePrefix,
	"migrateCanonicalizeCandidate":    (*Upgrader).rewrite,
	"migrateSimpleLegacyClasses":      (*Upgrader).rename,
	"migrateCamelcaseInNamedValue":    (*Upgrader).useKebabCase,
	"migrateLegacyClasses":            (*Upgrader).renameSize,
	"migrateMaxWidthScreen":           (*Upgrader).useScreen,
	"migrateVariantOrder":             (*Upgrader).orderVariants,
	"migrateAutomaticVarInjection":    (*Upgrader).addVar,
	"migrateLegacyArbitraryValues":    (*Upgrader).splitColumns,
	"migrateModernizeArbitraryValues": (*Upgrader).useIn,
	// Only a test calls this one
	"migrateArbitraryVariants": func(u *Upgrader, name string) string {
		c := u.ds.parse(name)[0].clone()
		var variants []*variant
		for _, v := range c.variants {
			variants = append(variants, u.z.replaceVariant(v)...)
		}
		c.variants = variants
		return u.ds.printCandidate(c)
	},
	"migrateCandidate": (*Upgrader).Class,
}

// TestUpgradeClasses runs the tests of Tailwind's upgrade tool for each of its changes to
// class names. internal/upgrade does those that depend on what is around the name.
func TestUpgradeClasses(t *testing.T) {
	designs, calls := readUpgradeCalls(t)
	type key struct {
		design int
		from3  bool
		prefix string
	}
	upgraders := map[key]*Upgrader{}
	count := map[string]int{}
	for _, call := range calls {
		step := upgradeSteps[call.Name]
		if step == nil || len(call.Args) != 2 {
			continue
		}
		var config struct{ Prefix string }
		var name, want string
		if err := json.Unmarshal(call.Args[0], &config); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(call.Args[1], &name); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(call.Result, &want); err != nil {
			t.Fatal(err)
		}
		k := key{call.Design, call.V3 == nil || *call.V3, config.Prefix}
		u := upgraders[k]
		if u == nil {
			c, err := Compile(designs[call.Design], Options{})
			if err != nil {
				t.Fatal(err)
			}
			u = c.Upgrader(UpgradeOptions{From3: k.from3, Prefix: k.prefix})
			upgraders[k] = u
		}
		if got := step(u, name); got != want {
			t.Errorf("%s: %s %s\n got %s\nwant %s", call.Test, call.Name, name, got, want)
		}
		count[call.Name]++
	}
	for name := range upgradeSteps {
		if count[name] == 0 {
			t.Errorf("no test of %s", name)
		}
	}
	names := []string{}
	for name, n := range count {
		names = append(names, fmt.Sprint(name, " ", n))
	}
	slices.Sort(names)
	t.Log(names)
}

// TestUpgradeManyClasses compares thousands of class names of Tailwind 3 with what the tool
// makes of them.
func TestUpgradeManyClasses(t *testing.T) {
	var data struct {
		Records []struct {
			CSS, Prefix string
			Version     int
			Names       []string
			Changed     map[string]*string // nil when the tool fails
		}
	}
	readRecorded(t, "../testdata/tailwind4/upgrade-classes.json.gz", &data)
	for i, record := range data.Records {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			c, err := Compile(record.CSS, Options{})
			if err != nil {
				t.Fatal(err)
			}
			u := c.Upgrader(UpgradeOptions{From3: record.Version == 3, Prefix: record.Prefix})
			for _, name := range record.Names {
				want := name
				if now, ok := record.Changed[name]; ok {
					want = *now
				}
				if got := u.Class(name); got != want {
					t.Errorf("%s\n got %s\nwant %s", name, got, want)
				}
			}
		})
	}
}
