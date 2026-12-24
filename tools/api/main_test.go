package main

import "testing"

// TestPromise fails when a name, an option or a plugin that version 1 promises to
// keep is gone or has changed. New ones are fine.
func TestPromise(t *testing.T) {
	broken, _, err := compare("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range broken {
		t.Errorf("version 1 has to keep this as it was: %s", line)
	}
}
