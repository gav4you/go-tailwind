// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// parseClasses lists, sorted, "name:t" or "name:u" for every declaration of
// a parsed (not minified) sheet: typed, or held as Property::Unparsed.
// Custom and unknown properties are left out, as in make-parse-classes.cjs.
func parseClasses(css string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintf("PANIC: %v", r)
		}
	}()
	var list []string
	addBlock := func(d *DeclarationBlock) {
		for _, ps := range [][]Property{d.Normal, d.Important} {
			for _, pr := range ps {
				name := "all"
				if pr.ID.Info != nil {
					name = pr.ID.Info.Name
				} else if !pr.ID.All {
					continue
				}
				c := ":t"
				if pr.Unparsed {
					c = ":u"
				}
				list = append(list, name+c)
			}
		}
	}
	var walk func(rs []Rule)
	walk = func(rs []Rule) {
		for _, r := range rs {
			switch r := r.(type) {
			case *StyleRule:
				addBlock(&r.Decls)
				walk(r.Rules)
			case *NestedDeclarationsRule:
				addBlock(&r.Decls)
			case *MediaRule:
				walk(r.Rules)
			case *ContainerRule:
				walk(r.Rules)
			case *SupportsRule:
				walk(r.Rules)
			case *LayerBlockRule:
				walk(r.Rules)
			case *MozDocumentRule:
				walk(r.Rules)
			case *StartingStyleRule:
				walk(r.Rules)
			case *ScopeRule:
				walk(r.Rules)
			case *NestRule:
				walk([]Rule{r.Style})
			case *DescriptorsRule:
				addBlock(&r.Decls)
			case *PageRule:
				addBlock(&r.Decls)
				for i := range r.Margins {
					addBlock(&r.Margins[i].Decls)
				}
			case *KeyframesRule:
				for i := range r.Keyframes {
					addBlock(&r.Keyframes[i].Decls)
				}
			}
		}
	}
	walk(ParseStylesheet(strings.TrimPrefix(css, "\ufeff")).Rules)
	sort.Strings(list)
	return strings.Join(list, " ")
}

// classRatchet: the number of inputs whose classification differs from
// upstream's may only go down. 0 means every declaration is typed or
// unparsed exactly as in alpha.72, so no handler flushes on a guess.
var classRatchet = map[string]int{"decls": 0, "rules": 0, "heldout": 0, "upstream": 0, "twfull-decls": 0}

// TestParseClasses (PM decision 10a): the Go parser holds a declaration as
// Property::Unparsed exactly when npm lightningcss 1.33.0 does
// (classes.json.gz, from reference/make-parse-classes.cjs).
func TestParseClasses(t *testing.T) {
	var all map[string]map[string]string
	if err := json.Unmarshal(readData(t, "../../testdata/lightningcss/classes.json.gz"), &all); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"decls", "rules", "heldout", "upstream", "twfull-decls"} {
		bad := 0
		byProp := map[string]int{}
		example := map[string]string{}
		for in, want := range all[name] {
			if want == "ERROR" {
				continue
			}
			got := parseClasses(in)
			if got == want {
				continue
			}
			bad++
			// Name the properties whose class differs.
			cnt := map[string]int{}
			for _, w := range strings.Fields(want) {
				cnt[w]++
			}
			for _, g := range strings.Fields(got) {
				cnt[g]--
			}
			for k, v := range cnt {
				if v != 0 {
					byProp[k]++
					if _, ok := example[k]; !ok {
						example[k] = fmt.Sprintf("%.160q want %+d", in, v)
					}
				}
			}
		}
		t.Logf("%s: %d of %d inputs classified differently", name, bad, len(all[name]))
		if testing.Verbose() || os.Getenv("LCSS_CLASSES") != "" {
			var keys []string
			for k := range byProp {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool { return byProp[keys[i]] > byProp[keys[j]] })
			for i, k := range keys {
				if i >= 60 {
					break
				}
				t.Logf("  %s x%d e.g. %s", k, byProp[k], example[k])
			}
		}
		if bad > classRatchet[name] {
			t.Errorf("%s: %d inputs classified differently, ratchet is %d", name, bad, classRatchet[name])
		}
	}
}

// TestRunInput is a development aid: LCSS_IN='css' go test -run TestRunInput -v
// prints the Go output and parse classes (compare reference/lcss-oracle.cjs).
func TestRunInput(t *testing.T) {
	in := os.Getenv("LCSS_IN")
	if in == "" {
		t.Skip("LCSS_IN not set")
	}
	t.Logf("out:     %s", safeRun(in))
	t.Logf("classes: %s", parseClasses(in))
}
