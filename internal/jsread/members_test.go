package jsread

import "testing"

// TestMembers: a class has one constructor, which is no getter and the like, and three
// names are not for everything. A class with such a mistake is only read over, as one
// with syntax that is not known here. Node says the same about each of these.
func TestMembers(t *testing.T) {
	for src, right := range map[string]bool{
		"class A { constructor() {} static constructor() {} ['constructor']() {} static async *constructor() {} }": true,
		"class A { prototype() {} static 'proto'() {} static ['prototype']() {} prototype = 1; #prototype = 2 }":   true,
		"class A { get; set; async; static; get\n a() {} async\n b() {} }":                                         true,
		"class A { constructor() {} constructor() {} }":                                                            false,
		"class A { constructor() {} 'constructor'() {} }":                                                          false,
		"class A { *constructor() {} }":                                                                            false,
		"class A { async constructor() {} }":                                                                       false,
		"class A { get constructor() {} }":                                                                         false,
		"class A { set constructor(a) {} }":                                                                        false,
		"class A { constructor = 1 }":                                                                              false,
		"class A { static 'constructor' = 1 }":                                                                     false,
		"class A { static prototype() {} }":                                                                        false,
		"class A { static get prototype() {} }":                                                                    false,
		"class A { static 'prototype' = 1 }":                                                                       false,
		"class A { #constructor() {} }":                                                                            false,
		"class A { static #constructor = 1 }":                                                                      false,
		"class A { get a; }":                                                                                       false,
		"class A { async a = 1 }":                                                                                  false,
		"class A { *a = 1 }":                                                                                       false,
	} {
		f, err := Parse("a.js", "x = "+src)
		if err != nil {
			t.Error(err)
			continue
		}
		_, read := f.Body[0].(*ExprStmt).X.(*Assign).Value.(*Class)
		if read != right {
			t.Errorf("%s: read %v", src, read)
		}
	}
}
