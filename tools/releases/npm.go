package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
)

// A release is the version of a release, such as 4.3.5.
type release struct{ major, minor, patch int }

func (r release) String() string { return fmt.Sprintf("%d.%d.%d", r.major, r.minor, r.patch) }

func (r release) compare(other release) int {
	return slices.Compare([]int{r.major, r.minor, r.patch}, []int{other.major, other.minor, other.patch})
}

var releaseVersion = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// parseRelease reads a version. Those with a suffix are not releases.
func parseRelease(version string) (r release, ok bool) {
	m := releaseVersion.FindStringSubmatch(version)
	if m == nil {
		return r, false
	}
	r.major, _ = strconv.Atoi(m[1])
	r.minor, _ = strconv.Atoi(m[2])
	r.patch, _ = strconv.Atoi(m[3])
	return r, true
}

// A registry is an npm registry.
type registry struct {
	url    string
	client *http.Client
}

var npm = registry{"https://registry.npmjs.org", http.DefaultClient}

type npmPackage struct {
	DistTags map[string]string `json:"dist-tags"`
	Versions map[string]struct {
		// Deprecated is a message, or false in some old packages
		Deprecated any `json:"deprecated"`
	} `json:"versions"`
}

func (r registry) read(ctx context.Context, name string) (*npmPackage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.npm.install-v1+json") // only what is needed to install it
	res, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", req.URL, res.Status)
	}
	p := &npmPackage{}
	if err := json.NewDecoder(res.Body).Decode(p); err != nil {
		return nil, fmt.Errorf("%s: %w", req.URL, err)
	}
	return p, nil
}

// newest returns the newest release of each major version. Releases that were
// withdrawn, which npm calls deprecated, do not count.
func (p *npmPackage) newest() map[int]release {
	newest := map[int]release{}
	for version, about := range p.Versions {
		r, ok := parseRelease(version)
		if message, _ := about.Deprecated.(string); !ok || message != "" {
			continue
		}
		if old, ok := newest[r.major]; !ok || r.compare(old) > 0 {
			newest[r.major] = r
		}
	}
	return newest
}
