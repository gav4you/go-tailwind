package jsread

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestDepth: what is deep inside of itself is an error before it takes all of the
// stack, which would end the process. Node gives up at 3,264 brackets or 912
// functions.
func TestDepth(t *testing.T) {
	slow := []string{"(a=", "a?(b):c=>", "a<"} // these are read again from each place
	for _, c := range [][3]string{             // the second is repeated, and so is the third
		{"x = ", "[", "]"},
		{"x = ", "(", ")"},
		{"x = ", "{a:", "}"},
		{"x = ", "[...", "]"},
		{"x = ", "f(", ")"},
		{"x = ", "a[", "]"},
		{"x = ", "`${", "}`"},
		{"x = ", "function(){return ", "}"},
		{"x = ", "function*(){yield ", "}"},
		{"x = ", "{a(){return ", "}}"},
		{"x = ", "()=>{return ", "}"},
		{"x = ", "(a=", ")"},
		{"x = ", "a=>", ""},
		{"x = ", "!", ""},
		{"x = ", "- ", ""},
		{"x = ", "typeof ", ""},
		{"x = ", "new ", ""},
		{"x = new ", "", ".a"},
		{"x = ", "await ", ""},
		{"x = ", "a=", ""},
		{"x = ", "a?b:", ""},
		{"x = ", "a?", ":b"},
		{"x = ", "a?(b):c=>", ""},
		{"x = ", "2**", ""},
		{"x = ", "a,", ""},
		{"x = ", "", ".a"},
		{"x = ", "", "?.a"},
		{"x = ", "", "()"},
		{"x = ", "", "[0]"},
		{"x = ", "", "``"},
		{"x = ", "", "+a"},
		{"x = ", "a<", ""},
		{"x = ", "class extends ", "{}"},
		{"x = class{a=", "[", "]}"},
		{"x = ", "class{a=", "}"},
		{"x = ", "class{static a(){return ", "}}"},
		{"x = ", "class{[", "](){}}"},
		{"", "class b{static{", "}}"},
		{"", "{", "}"},
		{"", "if(a)", ""},
		{"", "if(a);else ", ""},
		{"", "for(;;)", ""},
		{"", "for(a of b)", ""},
		{"", "for(let a in b)", ""},
		{"", "for(let [a=()=>{", "}] of b);"},
		{"", "for(let [a=()=>{", "}]=b;;);"},
		{"", "while(a)", ""},
		{"", "a:", ""},
		{"", "do ", ";while(a)"},
		{"", "try{", "}finally{}"},
		{"", "try{}catch(a){", "}"},
		{"", "switch(a){case b:", "}"},
		{"", "switch(a){default:", "}"},
		{"", "function f(){", "}"},
		{"var ", "[", "]"},
		{"var ", "{a:", "}"},
		{"var ", "[...", "]"},
		{"type A = ", "keyof ", ""},
		{"type A = ", "A<", ">"},
		{"type A = ", "a is ", ""},
		{"type A = ", "()=>", ""},
		{"type A = ", "`${", "}`"},
		{"type A = ", "B extends C?D:", ""},
	} {
		t.Run(strings.TrimSpace(c[0]+c[1]+c[2]), func(t *testing.T) {
			t.Parallel()
			text := func(n int) string {
				if c[1] == "a:" { // a label can't be there twice
					var b strings.Builder
					for i := range n {
						fmt.Fprintf(&b, "a%d:", i)
					}
					return b.String() + "a"
				}
				end := " = 1"
				if !strings.HasPrefix(c[0], "var") {
					end = ""
				}
				return c[0] + strings.Repeat(c[1], n) + "a" + strings.Repeat(c[2], n) + end
			}
			some := 3_300
			if strings.Contains(c[1], "return") || strings.Contains(c[1], "yield") || strings.Contains(c[1], "class") && c[2] != "{}" {
				some = 1_000
			} else if slices.Contains(slow, c[1]) {
				some = 300
			}
			if _, err := Parse("x.js", text(some)); err != nil {
				t.Errorf("%d times: %v", some, err)
			}
			start := time.Now()
			_, err := Parse("x.js", text(1_000_000))
			if err == nil || !strings.HasSuffix(err.Error(), "this is nested too deeply") {
				t.Errorf("1,000,000 times: %v", err)
			}
			if took := time.Since(start); took > 30*time.Second { // it is less than one, with Go 1.24 as well
				t.Errorf("1,000,000 times: that took %s", took)
			}
		})
	}
}
