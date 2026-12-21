package lightningcss

// styleContext is the chain of parent style rules while printing nested rules.
type styleContext struct {
	parent *styleContext
}
