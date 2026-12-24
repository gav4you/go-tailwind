package ui

import "fmt"

// Badge is the class list of a badge, also sent to the front end as JSON.
type Badge struct {
	Class string `json:"class" example:"ring-1 ring-inset"`
}

var tones = map[string]string{
	"ok":   "bg-emerald-50 text-emerald-700 ring-emerald-600/20",
	"late": "bg-amber-50 text-amber-800 ring-amber-600/20",
}

const base = `inline-flex items-center
	rounded-md px-2 py-1 text-xs`

func NewBadge(tone string, width int) Badge {
	return Badge{Class: fmt.Sprintf("%s %s w-[%dpx]", base, tones[tone], width)}
}
