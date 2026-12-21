package main

// Class strings kept in Go code are scanned too when *.go is in content.
const (
	cardClass  = "rounded-xl border border-gray-200 bg-white p-6 shadow-sm"
	errorClass = `mt-1 text-sm text-red-600 dark:text-red-400`
)

type field struct {
	Name  string `json:"name" form:"name"`
	Class string
}

var variants = map[string]string{
	"primary":   "bg-indigo-600 text-white hover:bg-indigo-500",
	"secondary": "bg-white text-gray-900 ring-1 ring-inset ring-gray-300",
}

func spacing(n int) string {
	if n > 4 {
		return "space-x-8"
	}
	return "space-x-" + "2" // only "space-x-" is a candidate here
}
