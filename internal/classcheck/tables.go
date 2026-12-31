package classcheck

import "strings"

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// rename is a start of a class name that Tailwind calls something else.
type rename struct{ from, to string }

func renames(lines string) []rename {
	var out []rename
	for _, line := range strings.Split(strings.TrimSpace(lines), "\n") {
		from, to, _ := strings.Cut(strings.TrimSpace(line), " ")
		out = append(out, rename{from, to})
	}
	return out
}

// startRenames are names from CSS, Bootstrap and other versions of Tailwind.
// One that ends in a dash is the start of a class, the others are whole.
var startRenames = renames(`
	display-none hidden
	display-
	position-
	d-none hidden
	d-
	visibility-hidden invisible
	visibility-visible visible
	visually-hidden sr-only
	justify-content- justify-
	align-items- items-
	align-self- self-
	align-content- content-
	align- items-
	align- text-
	vertical-align- align-
	item- items-
	items- justify-
	justify- items-
	place- place-items-
	place- place-content-
	space- justify-
	flex-self- self-
	flex-center items-center
	flex-center justify-center
	flex- justify-
	flex-direction- flex-
	flex-no-shrink shrink-0
	flex-no-grow grow-0
	flex-0 flex-none
	flex-0 flex-[0]
	width- w-
	height- h-
	min-width- min-w-
	max-width- max-w-
	min-height- min-h-
	max-height- max-h-
	min-w-none min-w-0
	min-h-none min-h-0
	max-w-auto max-w-none
	max-h-auto max-h-none
	w-min- min-w-
	w-max- max-w-
	h-min- min-h-
	h-max- max-h-
	min-vh-100 min-h-screen
	vw-100 w-screen
	vh-100 h-screen
	mw- max-w-
	mh-100 max-h-full
	s- size-
	g- gap-
	gx- gap-x-
	gy- gap-y-
	mh- mx-
	mv- my-
	ph- px-
	pv- py-
	margin-top- mt-
	margin-right- mr-
	margin-bottom- mb-
	margin-left- ml-
	margin-x- mx-
	margin-y- my-
	margin- m-
	padding-top- pt-
	padding-right- pr-
	padding-bottom- pb-
	padding-left- pl-
	padding-x- px-
	padding-y- py-
	padding- p-
	p-auto m-auto
	px-auto mx-auto
	py-auto my-auto
	background-color- bg-
	background- bg-
	bg-blur backdrop-blur
	bg-blur- backdrop-blur-
	bg-linear- bg-gradient-
	bg-linear- bg-linear-to-
	bg-gradient- bg-gradient-to-
	color- text-
	text-color- text-
	border-color- border-
	border-width- border-
	border-style- border-
	border-radius- rounded-
	border-rounded rounded
	border-rounded- rounded-
	border-px border
	border-x-none border-x-0
	border-y-none border-y-0
	border-t-none border-t-0
	border-r-none border-r-0
	border-b-none border-b-0
	border-l-none border-l-0
	border-s-none border-s-0
	border-e-none border-e-0
	border-top border-t
	border-top- border-t-
	border-right border-r
	border-right- border-r-
	border-bottom border-b
	border-bottom- border-b-
	border-left border-l
	border-left- border-l-
	border- rounded-
	border-box box-border
	content-box box-content
	rounded-top rounded-t
	rounded-top- rounded-t-
	rounded-right rounded-r
	rounded-right- rounded-r-
	rounded-bottom rounded-b
	rounded-bottom- rounded-b-
	rounded-left rounded-l
	rounded-left- rounded-l-
	box-shadow shadow
	box-shadow- shadow-
	shadow-outline ring
	font-size- text-
	font-weight- font-
	font-family- font-
	fw- font-
	fs-1 text-4xl
	fs-2 text-3xl
	fs-3 text-3xl
	fs-4 text-2xl
	fs-5 text-xl
	fs-6 text-base
	fs-7 text-sm
	fs-8 text-sm
	fs-9 text-xs
	font-100 font-thin
	font-200 font-extralight
	font-300 font-light
	font-400 font-normal
	font-500 font-medium
	font-600 font-semibold
	font-700 font-bold
	font-800 font-extrabold
	font-900 font-black
	font-style-italic italic
	font-inherit [font:inherit]
	font- text-
	text-align- text-
	text- font-
	text-monospace font-mono
	text-break break-words
	text-wrap- text-
	text-decoration-none no-underline
	line-height- leading-
	letter-spacing- tracking-
	white-space- whitespace-
	whitespace-wrap whitespace-normal
	no-wrap whitespace-nowrap
	nowrap whitespace-nowrap
	wrap-break-word break-words
	object-fit- object-
	object-position- object-
	z-index- z-
	list-style- list-
	list-reset list-none
	resize-v resize-y
	resize-vertical resize-y
	resize-h resize-x
	resize-horizontal resize-x
	inset-top- top-
	inset-t- top-
	inset-right- right-
	inset-r- right-
	inset-bottom- bottom-
	inset-b- bottom-
	inset-left- left-
	inset-l- left-
	overflow-none overflow-hidden
	overflow-x-none overflow-x-hidden
	overflow-y-none overflow-y-hidden
	overflow-auto-x overflow-x-auto
	overflow-auto-y overflow-y-auto
	overflow-hidden-x overflow-x-hidden
	overflow-hidden-y overflow-y-hidden
	overflow-scroll-x overflow-x-scroll
	overflow-scroll-y overflow-y-scroll
	overscroll-hidden overscroll-none
	overscroll-behavior- overscroll-
	overflow-wrap-anywhere wrap-anywhere
	underline-none no-underline
	decoration-none no-underline
	leading-tighter leading-tight
	font-md font-medium
	cursor-base cursor-default
	origin-top-center origin-top
	origin-bottom-center origin-bottom
	user-select- select-
	outline-hidden outline-none
	grid-template-columns- grid-cols-
	grid-template-rows- grid-rows-
	grid-columns- grid-cols-
	grid-column- grid-cols-
	grid-col- grid-cols-
	grid-row- grid-rows-
	cols- grid-cols-
	col- col-span-
	column-span- col-span-
	grid-span- col-span-
	cols-span- col-span-
	colspan- col-span-
	rowspan- row-span-
	column-gap- gap-x-
	row-gap- gap-y-
	will-change-opacity will-change-[opacity]
	transition-duration- duration-
	transition-delay- delay-
	transition-ease- ease-
	transition-scale transition-transform
	transition-rotate transition-transform
	transition-translate transition-transform
	transition-color transition-colors
	animation- animate-
	easing- ease-
	pointer cursor-pointer
	col-resize cursor-col-resize
	row-resize cursor-row-resize
	n-resize cursor-n-resize
	e-resize cursor-e-resize
	s-resize cursor-s-resize
	w-resize cursor-w-resize
	ne-resize cursor-ne-resize
	nw-resize cursor-nw-resize
	se-resize cursor-se-resize
	sw-resize cursor-sw-resize
	ew-resize cursor-ew-resize
	ns-resize cursor-ns-resize
	nesw-resize cursor-nesw-resize
	nwse-resize cursor-nwse-resize
	blur-0 blur-none
	shadow-0 shadow-none
	opacity-1 opacity-100
	scale-1 scale-100
	scale-x-1 scale-x-100
	scale-y-1 scale-y-100
	text-m text-base
	text-justify- text-
	justify-text text-justify
	backdrop-blur-0 backdrop-blur-none
	hide hidden
	bold font-bold
	center text-center
	column flex-col
`)

// partRenames are words for a value that Tailwind has another one for. They
// stand anywhere in a class, after its first word.
var partRenames = renames(`
	grey gray
	centre center
	centered center
	middle center
	large lg
	big lg
	small sm
	medium md
	tiny xs
	column col
	columns cols
	cols col
	col cols
	space-between between
	space-around around
	space-evenly evenly
	flex-start start
	flex-end end
	left start
	right end
	top start
	bottom end
	regular normal
	semi-bold semibold
	extra-bold extrabold
	extra-light extralight
	no-wrap nowrap
	100 full
	100% full
	min-content min
	max-content max
	fit-content fit
	50% 1/2
	100vh screen
	100vw screen
	round full
	circle full
	pill full
	bullet disc
	bullets disc
	number decimal
	numbers decimal
	hand pointer
	hide hidden
`)

// foreign are the first words of the classes above that are also those of
// Bootstrap and others, which a page can have next to Tailwind.
var foreign = set(`col d fs fw g gx gy mh mv mw ph pv s`)

// unlisted4 are the classes that Tailwind 4 has kept from version 3, or for its
// upgrade tool, without listing them.
const unlisted4 = `backdrop-blur backdrop-filter backdrop-filter-none bg-gradient-to-b bg-gradient-to-bl bg-gradient-to-br
	bg-gradient-to-l bg-gradient-to-r bg-gradient-to-t bg-gradient-to-tl bg-gradient-to-tr bg-left-bottom bg-left-top bg-right-bottom
	bg-right-top blur break-words decoration-clone decoration-slice drop-shadow filter filter-none flex-grow flex-grow-0 flex-shrink
	flex-shrink-0 max-w-screen object-left-bottom object-left-top object-right-bottom object-right-top order-none overflow-ellipsis rounded rounded-b
	rounded-bl rounded-br rounded-e rounded-ee rounded-es rounded-l rounded-r rounded-s rounded-se rounded-ss rounded-t rounded-tl
	rounded-tr shadow`

// textStyles are the classes that people put text- or font- before.
var textStyles = set(`italic not-italic uppercase lowercase capitalize normal-case underline overline line-through no-underline truncate antialiased`)

// looks are the roots that only say how a thing looks. No project has a class
// bg-toolbar for something else than a background, so one that no stylesheet
// has is a mistake.
var looks = set(`align animate aspect auto-cols auto-rows backdrop basis bg border-b border-l border-r border-t border-x border-y
	col-end col-span col-start decoration divide drop-shadow duration ease gap grid-cols grid-flow grid-rows hue-rotate hyphens
	inset-ring inset-shadow inset-x inset-y justify max-h max-w min-h min-w mix-blend outline-offset overflow-x overflow-y overscroll
	pointer-events ring-offset rounded row-end row-span row-start saturate skew space-x space-y text-shadow translate-x translate-y
	underline-offset whitespace will-change`)

// colored are the roots that take a colour but also start names such as
// text-field, so only a word from tokens shows that a colour was meant.
var colored = set(`accent bg border border-b border-e border-l border-r border-s border-t border-x border-y caret decoration divide
	fill from outline placeholder ring ring-offset shadow stroke text to via`)

var palette = set(`slate gray grey zinc neutral stone mauve olive mist taupe red orange amber yellow lime green emerald teal cyan sky
	blue indigo violet purple fuchsia pink rose`)

var tokens = set(`accent background base black brand danger dark destructive error foreground info light muted negative positive
	primary secondary success surface tertiary warning white`)

// colors are more names of colours, which can also be the names of other things:
// those of CSS and shadcn/ui.
var colors = set(`border card chart current input popover ring sidebar transparent`)

// fromTheme says what utilities take from the theme by its name.
var fromTheme = func() map[string]string {
	m := map[string]string{"animate": "animation", "font": "font"}
	for root := range colored {
		m[root] = "color"
	}
	m["bg"], m["text"], m["shadow"] = "color or image", "color or size", "shadow or color"
	return m
}()

// ordinary are words that people use in class names and that are a letter or
// two away from one of Tailwind's: order-list is not a slip for order-last.
// They come from the stylesheets of Bootstrap, Bulma, Semantic UI, UIkit,
// Primer, Font Awesome and others, and from everyday English.
var ordinary = set(`able action actions alien alt are auth back bake ball based basic bath bearing bed bell bill black blank blind blue blurb bolt
	bond bot bound bounded bow bread brow cable cal call camp card cards care cart case cash cause central change chip clean clearing clock
	clone close cold colon color column comment comments connect constant contained content contest contexts counter creative crop crow cup currency
	cut deep desc disable dish disk divided divider done dot drip drow dtable education eight enter erow event ext fa fable fad fal far fas fast file film fine flat flip flux
	fold foot force form fort found founded fraction front frow gay git glow gold grad grey grin grip grounded group hand hard heading
	heard hearing hero hide hill hold hot hover hrow huge image in incline inert insert intent invent inverse invest item items king lamp lane
	last late law leader life lift light like line link list live loading locale lock lost love low lrow main man map marker menu mid mine
	mini mixed mode moon more move movie mrow mtable multiple navy negative new news next nine node normal note nrow num object offline old one online
	option order original orow over own pad page pager paint pane past pay peace pen per pick pie pill pin ping plan plane plate plug point pop
	pound prev print printer prow pull range read reader reside rid ride ring rng role room rope rose round row rrow saint sale sand scan select sell
	send sense separator shelf side sit site six sizer sizes slack slash slate slide slow snap sort sound space spaced span squared
	srow stable stack star start stat state stick sticker stop store strike sun svg swap table tablet tall tap team tent test text time tip
	to tone town tracked transfer trap trow turn unset usb vase vine visa visit void wait wall want washed wave way well white wild will
	win wine wing winner wire word write wrow xing yard zero zone`)

// widths and heights are the utilities that differ in the names they have for a
// length: max-w-sm is there, and in Tailwind 3 neither min-w-sm nor min-w-1/2.
var widths, heights = set(`basis max-w min-w size w`), set(`h max-h min-h`)

// ratios are the utilities for shares of the space that is left. Two of them are
// not close when their numbers are.
var ratios = set(`flex flex-grow flex-shrink grow shrink`)

// units are those that only some utilities take, by their first word.
var units = map[string]map[string]bool{
	"s": set(`animate delay duration transition`), "ms": set(`animate delay duration transition`),
	"deg": set(`backdrop bg from hue rotate skew to via`), "fr": set(`auto grid`),
}

// takesVariable are the utilities that take the value of a variable, in Tailwind
// 3 as bg-[--x]. It is not what transition-[--x] is for: that takes its name.
var takesVariable = set(`accent align animate aspect auto-cols auto-rows backdrop-blur backdrop-brightness backdrop-contrast
	backdrop-grayscale backdrop-hue-rotate backdrop-invert backdrop-opacity backdrop-saturate backdrop-sepia basis bg blur border
	border-b border-e border-l border-r border-s border-spacing border-spacing-x border-spacing-y border-t border-x border-y bottom
	brightness caret col col-end col-start columns content contrast cursor decoration delay divide divide-x divide-y drop-shadow
	duration ease end fill flex flex-grow flex-shrink font from gap gap-x gap-y grayscale grid-cols grid-rows grow h hue-rotate indent
	inset inset-x inset-y invert leading left line-clamp list list-image m max-h max-w mb me min-h min-w ml mr ms mt mx my object
	opacity order origin outline outline-offset p pb pe pl placeholder pr ps pt px py right ring ring-offset rotate rounded rounded-b
	rounded-bl rounded-br rounded-e rounded-ee rounded-es rounded-l rounded-r rounded-s rounded-se rounded-ss rounded-t rounded-tl
	rounded-tr row row-end row-start saturate scale scale-x scale-y scroll-m scroll-mb scroll-me scroll-ml scroll-mr scroll-ms
	scroll-mt scroll-mx scroll-my scroll-p scroll-pb scroll-pe scroll-pl scroll-pr scroll-ps scroll-pt scroll-px scroll-py sepia
	shadow shrink size skew-x skew-y space-x space-y start stroke text to top tracking translate-x translate-y underline-offset via w
	z`)

// nouns are the first words of classes that also name things: a tablerow or a
// listitem need not be Tailwind's table-row or list-item.
var nouns = set(`block border box collapse container content filter fixed flow grid group inline line list list-item order outline ring select
	shadow static table text visible`)
