// The test data is a module of its own so that the released go4wind module
// leaves it out: it is large, and parts of it are under other licences (see
// THIRD-PARTY.md). The tests that read it need a checkout of the repository.
module github.com/gav4you/go4wind/testdata

go 1.26.0

require github.com/a-h/templ v0.3.1118
