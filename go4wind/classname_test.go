package go4wind

import (
	"path/filepath"
	"testing"
)

func TestCheckClassName(t *testing.T) {
	o := writeProject(t, `
-- in.css --
@import "tailwindcss";
-- card.templ --
package main

templ Card(title string) {
	<div className="flex gap-2">
		<b class="p-2" title="className='p-2'" className={ "m-2" }>{ title }</b>
		<my-card className="flex"></my-card>
		// <i className="flex">x</i>
		<p title=" className='flex'">x</p>
		<script type="text/babel">const a = <div className="flex">x</div></script>
	</div>
}
-- page.html --
<p className='flex'>x</p>
-- App.tsx --
export const App = () => <div className="flex">x</div>
-- app.js --
export const App = () => <div className="flex">x</div>
-- page.go --
package main

const app = "export const App = () => <div className='flex'>x</div>"
`)
	o = Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}
	want(t, problems(t, o, CheckOptions{}), `
card.templ:4:7: "className" gives this <div> no classes, because only React knows it; write "class"
card.templ:5:42: "className" gives this <b> no classes, because only React knows it; write "class"
page.html:1:4: "className" gives this <p> no classes, because only React knows it; write "class"
`)
	want(t, problems(t, o, CheckOptions{Ignore: []string{"className"}}), "")
}
