package jsmodule

import (
	"slices"
	"testing"
)

func TestVariables(t *testing.T) {
	AskFor("ONE", "TWO")
	AskFor()
	AskFor("TWO", "THREE")
	if got := Variables(); !slices.Equal(got, []string{"ONE", "TWO", "THREE"}) {
		t.Errorf("Variables() = %v", got)
	}
}
