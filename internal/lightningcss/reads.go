// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

// Reads reports whether the value of a property says something that the parser knows, which
// is not in lightningcss itself. It is no proof for browsers: some values are too new for the
// parser, and it reads 20 as a length, and lengths below 0 where there are none. For a property
// that it knows nothing about it says true.
func Reads(property, value string) bool {
	id := propertyIDFromName(property)
	if id.Info == nil || typedParsers[id.Info.Name] == nil {
		return true
	}
	switch toLower(value) {
	case "inherit", "initial", "unset", "revert", "revert-layer":
		return true
	}
	pr, err := parseProperty(id, NewParser(value))
	return err == nil && !pr.Unparsed
}
