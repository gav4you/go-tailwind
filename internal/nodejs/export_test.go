package nodejs

// ReadAll and LoadAll run all files in Node, also those that go4wind reads without it.
var (
	ReadAll      = Node.readAll
	LoadAll      = Node.loadAll
	NodeWith     = nodeWith
	ChangesTheme = changesTheme
)
