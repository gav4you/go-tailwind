# Check class names

[All pages](../README.md#documentation)

`go4wind check` finds misspelled and unknown classes in your templates and code, and suggests the right one:

    $ go4wind check -i input.css
    go4wind: Tailwind 3, because input.css has @tailwind base
    views/home.templ:4:15: unknown class "flx"; did you mean "flex"?
    views/home.templ:4:25: unknown class "p-13"; did you mean "p-12", "p-14" or "p-[3.25rem]"?
    views/home.templ:5:15: unknown variant "hovr" in "hovr:underline"; did you mean "hover:underline"?
    go4wind: 3 problems in 2 files

With Tailwind 4 it also finds what worked in Tailwind 3 and does nothing any more:

    views/home.templ:9:22: "bg-opacity-50" is not in Tailwind 4; did you mean "bg-black/50"?
    views/home.templ:9:36: "w-[--width]" does nothing in Tailwind 4; did you mean "w-(--width)"?

The same goes for class names that daisyUI 5 dropped:

    views/form.templ:4:16: "form-control" is not in daisyUI 5, which has "fieldset" in its place
    views/form.templ:5:23: "input-bordered" is not in daisyUI 5, where "input" has a border without it
    views/form.templ:9:19: "card-compact" is not in daisyUI 5; did you mean "card-sm"?

Tailwind puts what is in the brackets into the CSS as it is, also when no browser can read it. Such a class is in the stylesheet and does nothing, so the check names it:

    views/home.templ:4:15: "h-[100vh-4rem]" has a value that browsers ignore, because they only calculate in calc(); did you mean "h-[calc(100vh-4rem)]"?
    views/home.templ:4:30: "w-[500]" has a value that browsers ignore, because 500 has no unit; did you mean "w-[500px]"?
    views/home.templ:5:14: "font-(--font-heading)" has a value that browsers ignore, because Tailwind takes it for a weight, and the variable holds the names of fonts; did you mean "font-(family-name:--font-heading)"?
    views/home.templ:6:15: "transition-[opacity_transform]" has a value that browsers ignore, because the names need a comma between them; did you mean "transition-[opacity,transform]"?

It only does that when nothing else can be meant. A value that it doesn't know can be a new one, so it says nothing about that. React Native takes numbers without a unit, and the check leaves them alone in files that import it.

Often the class is right and the stylesheet lacks what it needs, because a component was copied without its colors or plugins. Then it says what is missing:

    views/card.templ:4:15: unknown class "bg-muted": the theme has no color "muted"
    views/card.templ:9:15: unknown class "animate-in": it is in the plugin tailwindcss-animate, which input.css doesn't load
    views/card.templ:9:26: unknown variant "xs" in "xs:flex": the theme has no breakpoint "xs"

With Tailwind 4 each takes one line in `input.css`: `@theme { --color-muted: #f4f4f5; }`, `@plugin "tailwindcss-animate";` and `@theme { --breakpoint-xs: 30rem; }`. With Tailwind 3 they go into the config. [These plugins](config.md#plugins) are part of go4wind, so there is nothing to install.

Tailwind 4 doesn't look for a config by itself, as Tailwind 3 did. If your project still has one and a class needs it, the message has the line that loads it:

    views/home.templ:4:15: unknown class "font-heading": Tailwind 4 doesn't read tailwind.config.js, which has it; add '@config "./tailwind.config.js";' to input.css

With Tailwind 3 a color only takes an opacity when the config says where it goes:

    views/button.templ:4:15: "bg-brand/90" has no CSS, because its color is "var(--brand)", without <alpha-value>; did you mean "bg-brand"?

If the variable holds a color, write `color-mix(in srgb, var(--brand) calc(<alpha-value> * 100%), transparent)` in the config. If it holds only the numbers, such as `16 185 129`, write `rgb(var(--brand) / <alpha-value>)`.

A property in brackets takes no opacity at all with Tailwind 3. Only Tailwind 4 has CSS for `[color:red]/50`:

    views/button.templ:7:15: "[color:red]/50" has no CSS, because Tailwind 3 takes no / after a property in brackets; did you mean "[color:red]"?

Write `text-[red]/50` there, or put the opacity into the value, as in `[color:rgb(255_0_0/0.5)]`.

When there are more than 20 problems, the last lines say what most of them have in common:

    go4wind: 41 of the 48 problems have one cause: the theme in input.css lacks the colors "muted", "border" and "card"
    go4wind: 48 problems in 7 files

In Go this is in `res.Remarks`.

It also says why a class that exists is not in the stylesheet. Tailwind only finds a class that is written in full, in a file that it scans:

    views/status.templ:11:18: "text-green-700" and "text-red-700" are put together at run time, so Tailwind does not see them; write them out in full
    views/status.templ:12:32: "grid-cols-*" is put together at run time, so Tailwind does not see it; write out each class in full
    admin/users.templ:4:16: no pattern in "content" matches this file, so "mt-8" and 3 more of its classes are not in the CSS

[Below](#classes-that-tailwind-does-not-see) is what to do about these.

With Tailwind 4 it also finds rules of your own that switch Tailwind's classes off:

    input.css:12:1: ".card" is in no layer, so "p-8" in views/home.templ:7 and 3 more of Tailwind's classes have no effect. To let them win, put the rule into @layer components

[Your own CSS](config.md#your-own-css) says why, and what to do.

Of two classes for the same thing, the one that comes later in Tailwind's CSS wins, wherever they are in the list. So this heading is white, and not a gradient:

    views/cart.templ:45:112: "text-transparent" has no effect next to "text-white", which comes later in Tailwind's CSS

That is only reported when the class that you wrote last loses. Take the other one out. If the classes come from several places, as in a component, [merge them](go.md#merge-conflicting-classes).

A class that is there under a condition has to win against those that are always there. Here the open tab looks like all others:

```templ
<a class={ "border-b-2 border-transparent", templ.KV("border-blue-600", isOpen) }>
```

    views/tabs.templ:4:56: "border-blue-600" has no effect next to "border-transparent", which is always there and comes later in Tailwind's CSS

Tailwind sorts the colors by their names, so blue comes before gray, red, transparent and white. Give the other class the opposite condition, here `templ.KV("border-transparent", !isOpen)`. The check also reads `{{if}}` in templates, `clsx` and `? :` in JavaScript, and the attributes that Alpine, Datastar, Vue and Svelte have for this.

With Tailwind 4 it can also be `hidden` that loses. Next to `inline-flex`, `inline-block` or `table` the element shows, and with Tailwind 3 it did not:

    views/toolbar.templ:8:19: "hidden" has no effect next to "inline-flex", which comes later in Tailwind's CSS

HTML's attribute `hidden` always works there, and so does `hidden!`. Use one of them, too, when a script hides such an element, because the check doesn't see that.

In templ the check also knows which classes a page gives to a component. This button stays as wide as it was:

```templ
templ Button(class string) {
	<button class={ "rounded bg-blue-600 px-4 text-white", class }>{ children... }</button>
}

templ Toolbar() {
	@Button("px-2") { Save }
}
```

    views/toolbar.templ:8:11: "px-2" has no effect on the <button> of Button, because its own "px-4" in line 4 comes later in Tailwind's CSS; write "px-2!"

It finds that for fields such as `Props.Class` too, for constants, and for functions and [maps that choose the classes for a size](go.md#sizes-and-colors-of-a-component). In a component that [merges its classes](go.md#merge-conflicting-classes) the ones from the page win without the `!`, and the check knows that as well.

To do this it puts the components of the project together to whole pages, as the project does it in its templ files and in the rest of its Go code, such as `Layout("Users", Home(user)).Render(ctx, w)` in a handler. It only reads that code and runs none of it. So the rules below also find what no file shows by itself, such as a long text in one component inside a flex row in another. When it can't tell what the code does, it leaves that open and says nothing about it.

Classes for form fields are often written for Tailwind's plugin `@tailwindcss/forms`. Without it a field has no border and no ring, and a browser draws checkboxes in a color of its own:

    views/login.templ:9:31: "border-gray-300" and "focus:ring-blue-500" have no effect, because nothing gives this <input> a border or a ring; add "border" and "focus:ring-2", or load the plugin @tailwindcss/forms
    views/login.templ:12:47: "text-blue-600" has no effect, because a browser draws checkboxes itself; write "accent-blue-600", or load the plugin @tailwindcss/forms

The plugin is part of go4wind and takes [one line](config.md#plugins). It changes the look of every field in the app, so look at them all afterwards.

A text with `truncate` ends in three dots when it is too long, but only if nothing around it gets as wide as the text:

```templ
<div class="flex">
	<div class="flex-1">
		<p class="truncate">{ user.Name }</p>
	</div>
</div>
```

    views/user.templ:5:3: "truncate" in line 6 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"

With a short name all looks well, so this shows with the first long one. The place is that of the element to change. Items of a flex row or a grid are like that, the columns of a table, and what is laid out as a part of a line, such as a `<span>`. The check only names what it is sure of: it says nothing when a component that it can't read, a class that is put together or your own CSS has a say in how something around the text is laid out.

An element with `sticky` stays on the screen while the rest of the page moves. This heading doesn't:

```templ
<section class="overflow-hidden rounded-lg border">
	<h2 class="sticky top-0">{ group.Name }</h2>
	@users(group)
</section>
```

    views/group.templ:4:2: "sticky" in line 5 never sticks, because "overflow-hidden" keeps it to this <section>, which never scrolls; write "overflow-clip" in its place

Things stick inside the nearest element around them that scrolls. For a browser one with `overflow-hidden` counts as that, although nobody can scroll in it. One with `overflow-clip` doesn't, and it cuts off round corners as well. All browsers know it, Safari since version 16. A wide table often has `overflow-x-auto` around it, which keeps the head of the table from sticking too. With a height, such as `max-h-screen`, the table scrolls in there and its head stays.

None of this shows until a page is longer than the screen. The check also finds `sticky` without a side such as `top-0`. It says nothing when it can't tell whether something around the element has a height.

With Tailwind 4 this button never shows on a phone:

```templ
<li class="group">
	{ user.Name }
	<button class="opacity-0 group-hover:opacity-100">Delete</button>
</li>
```

    views/users.templ:6:28: "group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"

With Tailwind 3 a tap on the list item did what the mouse does. Tailwind 4 has `hover:` and `group-hover:` only for devices with a mouse or the like. The check looks for buttons, links, fields and menus that are hidden with `opacity-0`, `invisible` or `hidden` until the mouse gets there. It leaves out texts such as tooltips, and what a script, a component or your own CSS may show in another way. If your app is only for computers, use `-ignore "*hover*:opacity-*"`. To get back what a tap did, write this into the stylesheet:

```css
@custom-variant hover (&:hover);
```

This page is tiny on a phone, although it has classes for small screens:

```html
<html>
<head>
	<title>Orders</title>
	<link rel="stylesheet" href="/app.css">
</head>
<body class="p-4 md:flex">
```

    views/orders.html:2:1: a phone shows this page 980 pixels wide and very small, because its <head> lacks <meta name="viewport" content="width=device-width, initial-scale=1">

Without this line a phone takes the page for one that was made before there were phones. It lays the page out as if the screen were 980 pixels wide and then makes all of it smaller, so `md:flex` is on and the text has less than half of its size. On a computer you see nothing of this, not even in a narrow window. The check reports a page that has classes for some screens. It also reports one without any, such as a page for signing in, if it has a stylesheet and other pages of the project have such classes. It leaves out mails, and it says nothing when it can't tell what a component or a template puts into the `<head>`. If your app is only for computers, use `-ignore viewport`.

The check can't say which element makes a page wider than a phone, because that depends on how wide the texts are. From version 1.2 on, [the live preview](go.md#serve-it-from-a-go-web-app) says so in the page.

Who works with the keyboard has to see where on the page it is. Browsers draw an outline for that, and `focus:outline-none` takes it away:

```templ
<button class="rounded bg-blue-600 px-4 text-white focus:outline-none">Save</button>
```

    views/form.templ:4:52: "focus:outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway

Many templates have this class, because browsers once drew the outline after a click on a button too. They [no longer do](https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/Selectors/:focus-visible). For an outline of your own write `focus-visible:outline-2 focus-visible:outline-blue-600`, with Tailwind 3 `focus-visible:outline` as well. But with Tailwind 4 this draws nothing next to `outline-none`, so the check reports that too. For a ring write `focus:outline-hidden focus-visible:ring-2`, with Tailwind 3 `focus:outline-none focus-visible:ring-2`. Then there is still an outline with the contrast themes of Windows, which show no rings.

Components from elsewhere, such as those of shadcn/ui, often have `outline-none` next to their ring. With Tailwind 4 these lines in the stylesheet, in no layer, give them all an outline with such a theme:

```css
@media (forced-colors: active) {
  :focus-visible {
    outline: 2px solid;
  }
}
```

The check looks at buttons, links, checkboxes and the like, and not at text fields, because these show a caret. It says nothing when another class, a script or your own CSS may show where the keyboard is. By the [rules for accessible pages](https://www.w3.org/WAI/WCAG22/Techniques/failures/F78) something has to. If you want to leave it as it is, use `-ignore "*outline-none"`.

The classes with `dark:` go by the setting of the system, not by the page. So this button for a dark theme changes nothing about them:

```js
button.onclick = () => document.documentElement.classList.toggle("dark")
```

    web/theme.js:1:67: "dark" doesn't switch the classes with dark:, because these go by the setting of the system; add "@custom-variant dark (&:where(.dark, .dark *));" to input.css

From version 1.2 on it says the same about the values in [a theme for `dark`](themes.md#light-dark-and-other-themes).

With Tailwind 3 it is `darkMode` in the config, which Tailwind 4 only reads if the stylesheet names it with `@config`. The check finds such scripts, and pages with `class="dark"` or `data-theme="light"`. From version 1.2 on it finds [the script that go4wind has for this](themes.md#a-switch-for-the-theme) too. It says nothing about scripts that only do what the system says, nor when your config or your stylesheet has a line that asks for the system: `darkMode: "media"`, or `@custom-variant dark (@media (prefers-color-scheme: dark));`.

Chrome and Edge draw the list of a drop-down field on white, also in a dark page, and the icon of a date field in black. They only do it for a dark page when that says `color-scheme: dark`. From version 1.2 on the check finds such fields:

```html
<body class="bg-white dark:bg-gray-950 dark:text-white">
  <select class="rounded-md border bg-transparent">
```

    views/form.html:2:3: in the dark theme the list of this <select> has light text on white in Chrome and Edge on Windows and Linux, because nothing tells the browser that the page is dark; add ".dark { color-scheme: dark; } .dark select * { background-color: canvas; }" to input.css

Firefox chooses colors that one can read, and on a Mac the system draws the list. So if you work with one of these, you don't see the mistake. The first rule makes scroll bars and checkboxes dark as well. The second one is for versions of Chrome and Edge before 158, where the list stays on white all the same.

If this would hide something else, such as the text in a white `<dialog>`, the message has a class for the field alone: `*:bg-gray-800` for the options of a list, or `scheme-dark` for a date, with Tailwind 3 `[color-scheme:dark]`. The check says nothing when your project has anything about `color-scheme` already, as with next-themes and other libraries that set it, or when your own CSS has a color for `option`. If you want to leave it as it is, use `-ignore color-scheme`.

It also reports `className="…"` in templ and HTML, which stays when you copy a component from React. Browsers know only `class`, so the element has none of these classes.

It checks the files that a [build](command.md) scans, without tests and bundled scripts. With Tailwind 4 it also leaves out documents and data, such as Markdown and JSON. To check other files, name them after the options. `-c`, `-content`, `-cwd`, `-frontend`, `-i`, `-plugins` and `-tailwind` work as they do for a build. Without `-i` it uses the stylesheet in the project that has `@import "tailwindcss"`, if there is just one. The exit status is 1 when there are problems and 2 when it could not check, because the stylesheet doesn't build or [no classes are found](command.md#when-no-classes-are-found).

Tailwind 4 takes class names from every text file of the project. When a file that is no page makes a large part of the stylesheet, such as a plugin or instructions for an AI assistant, there is a remark with the line that leaves it out:

    go4wind: 304 of the 369 KB of CSS are only for class names in .github/instructions/daisyui.instructions.md. If your app does not use them, add this at the end of input.css: @source not "./.github/instructions/daisyui.instructions.md";

Some projects do that on purpose, so it does not count as a problem. In Go it is in `res.Remarks` too.

It can also be one of your tests. Put this in the project's root folder, for example in `classes_test.go`:

```go
func TestClasses(t *testing.T) {
	res, err := go4wind.Check(go4wind.Options{Input: "input.css"}, go4wind.CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
}
```

Each release of `go4wind` knows more mistakes than the one before. So after an update this test can fail for pages that nobody has changed. The [changelog](../CHANGELOG.md) says what is new.

**In a workflow on GitHub** the command also shows each problem at its line in the pull request, ten at most. There is nothing to set up: [this is a workflow](go.md#in-a-dockerfile-or-a-github-workflow) with it. In a Go file the action `setup-go` does that. The command takes less than a quarter of a second for half of all projects, so it can also run before each commit, as a hook of git.

It looks at class attributes, at the arguments of class helpers such as `templ.KV`, `styles.Merge`, `clsx` and `cn`, at variables and fields named for classes, such as `rowClass` or `cls`, at what follows the attribute's name in code, as in `SetAttr("class", "…")`, and at other strings that are plainly lists of classes. templ, Go, HTML, JSX, Vue and Svelte files all work.

**A name in a class attribute** can stand for classes that are somewhere else, such as in a table with the sizes of a button. From version 1.2 on the check follows the name there:

```templ
var sizes = map[Size]string{
	Medium: "text-base",
	Large:  "text-large",
}

templ Button(size Size) {
	<button class={ "rounded font-bold", sizes[size] }>{ children... }</button>
}
```

    views/button.templ:5:11: unknown class "text-large"; did you mean "text-lg"?

By itself a string like `"text-large"` could be anything, so the check leaves it alone when nothing leads to it from a class attribute. It follows names to tables, constants, variables, fields and functions, in the same file or in another one of the project. That goes for Go and templ, and for JavaScript with React, Vue, Svelte and Astro.

**Your own classes** are known when a stylesheet or a `<style>` element in the project has a rule for them, or when a script looks them up. So are those of other Tailwind stylesheets and configs in the project, and those of Tailwind, daisyUI or Bootstrap if a page loads them from a CDN. A page that stands alone, such as a mock-up, has these only for itself. Any other class is reported if it looks like one of Tailwind's, such as `text-smm`, `hover:btn` or `bg-primary`. A name like `card-title` is left alone.

In Tailwind 4 a variant only works with a class of your own that `@utility` defines. If `.btn` is an ordinary rule, `hover:btn` does nothing, so it is reported.

The classes that plugins and the config add are known too. When a config for Tailwind 3 needs [`go4windjs`](config.md#configs-that-run-code), check with `go4windjs check`, or set `ReadConfig` in the test.

| Option | In Go | Meaning |
|---|---|---|
| `-css` | `CSS` | Globs of more stylesheets with classes you use, such as one in `node_modules`. |
| `-ignore` | `Ignore` | Classes not to report. `*` stands for any text: `-ignore "js-*,grid-cols-*"`. |
| `-forbid` | `Forbid` | Classes to report although they exist: `-forbid "text-[*"`. It is for [rules of your own](#rules-of-your-own). |
| `-strict` | `Strict` | Report every class that has no rule, `card-title` too. |
| `-json` | | Print the problems as JSON. |

## Classes that Tailwind does not see

**Put together at run time.** In `"text-" + color(ok) + "-700"` no file has the class `text-green-700`, so it gets no CSS. Write whole classes, for example in the function that chooses one:

```go
func color(ok bool) string {
	if ok {
		return "text-green-700"
	}
	return "text-red-700"
}
```

Or list them for Tailwind: in `safelist` for version 3, and with `@source inline("text-{green,red}-700");` for version 4.

The checker follows the values through variables, function calls, structs and maps in templ, Go and JavaScript code. Where it can't tell them, it writes a `*`.

**In a file that Tailwind doesn't scan.** Add a pattern for it to `content`, or an `@source` for version 4. If the file is left out on purpose, say so with `"!./admin/**"` or `@source not "./admin";`. A common slip is a space in the braces: `*.{templ, go}` matches no Go files, `*.{templ,go}` does. The checker points that out.

**A class that touches a value**, as in `` `p-4${more}` ``. Only Tailwind 4 doesn't see it. Put a space between them.

The checker leaves out what it can't be sure of:

- names that can be your own, such as `"tab-" + n`;
- tests, examples, emails and files that nothing in the app uses. A Go package is used when another one imports it or, from version 1.2 on, when a line such as `//go:generate go tool goweb build ./page` builds it;
- all pages that no pattern matches, if the project has several stylesheets that load Tailwind;
- pages that can also be in a file that a build writes and git ignores, such as `home_templ.go` or a bundled script, if a pattern is for such files.

## Rules of your own

**Only the colors of your theme.** Take Tailwind's own colors out of it. Then `bg-red-500` has no CSS any more, and `go4wind check` says where it is used:

```css
@import "tailwindcss";

@theme {
  --color-*: initial;
  --color-white: #fff;
  --color-brand: #0a7;
}
```

    views/home.templ:4:15: unknown class "bg-red-500": the theme has no color "red-500"

With Tailwind 3, name your colors in `theme.colors` of the config and not in `theme.extend.colors`. If you use `transparent` and `current`, name them too.

This also works for sizes of text, corners, shadows and fonts. In `@theme` they are `--text-*`, `--radius-*`, `--shadow-*` and `--font-*`, and in a config `fontSize`, `borderRadius`, `boxShadow` and `fontFamily`.

**No free values,** such as `text-[11px]` and `bg-[#0a7]`. `-forbid` names classes to report although they exist, and `-ignore` makes exceptions:

    $ go4wind check -i input.css -forbid "*[*" -ignore "grid-cols-[*"
    views/home.templ:4:15: "text-[11px]" is forbidden by "*[*"

`*` stands for any text. A pattern also finds the class with a variant or a `!`, such as `md:text-[11px]`. `-forbid "text-[*"` is only for sizes and colors of text, and `-forbid "dark:*"` for all classes with that variant.

**Classes that nobody should use,** such as `float-left`. `-forbid "float-*"` finds them, and the build still writes their CSS. From version 1.2 on, a theme for Tailwind 4 can [leave them out](themes.md#leave-out-classes) of the build too.

## In an editor

**While you type:** from version 1.2 on, [`go4wind lsp`](editors.md) shows these problems in Neovim, Emacs, Helix, Zed, GoLand and other editors, many with a repair. It also suggests class names, shows their CSS and colors, and sorts them. For Visual Studio Code there is [Tailwind's extension](editors.md#tailwinds-own-language-server), which knows less about Go projects.

**When you ask for it,** an editor can run `go4wind check` and list what it finds. For Visual Studio Code, put this in `.vscode/tasks.json`. The task "Check class names" then shows the problems of all files in the Problems panel.

```json
{
	"version": "2.0.0",
	"tasks": [
		{
			"label": "Check class names",
			"type": "process",
			"command": "go4wind",
			"args": ["check", "-i", "input.css"],
			"problemMatcher": { "base": "$go", "owner": "go4wind", "source": "go4wind" }
		}
	]
}
```

In Vim and Neovim, `:make` lists them with this setting, and `:cnext` goes to the next one.

    :set makeprg=go4wind\ check\ -i\ input.css

## For AI assistants

An assistant that changes your pages can find its own mistakes. There is a [text for `AGENTS.md`](assistants.md#a-text-for-agentsmd) that tells it how, and from version 1.2 on [a server](assistants.md#a-server-that-it-can-ask) that it can ask.
