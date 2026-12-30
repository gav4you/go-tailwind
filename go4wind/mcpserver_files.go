package go4wind

import (
	"hash/maphash"
	"path/filepath"
	"slices"
	"time"
)

// This file keeps what a server for assistants knows about the files of the projects as they are.
// The assistant changes files between two questions, and so do others, and nobody tells the server.

// askedProject is a project that somebody has asked about, with all of its files.
type askedProject struct {
	checkedProject
	used usage

	state     uint64        // of the files when they were read, see stateOf
	isSettled bool          // if one of them changes, it has another state
	isLooked  bool          // the files were compared with that for this question
	looked    time.Time     // when they were compared with it last
	took      time.Duration // and how long that took
}

// pauseAfter says how long to go by what a look at many files has shown. Most take a few
// milliseconds, so each question has one. Only where there are very many files, or where they are
// far away, it would take most of the time.
func pauseAfter(took time.Duration) time.Duration {
	if took < 100*time.Millisecond {
		return 0
	}
	return 20 * took
}

// begin is for a new question: all files can be others now.
func (s *mcpServer) begin() {
	for _, p := range s.allProjects() {
		p.looked = time.Time{}
	}
	for _, c := range s.checked {
		c.isLooked = false
	}
	if len(s.projects) == 0 || time.Since(s.searched) >= pauseAfter(s.took) {
		s.findProjects()
	}
}

// named is for a file that somebody names, after begin. It can be a stylesheet or a config that
// makes another project of what there is.
func (s *mcpServer) named(file string) {
	if !s.o.isPinned() && s.files.isNews(file) {
		s.findProjects()
	}
}

// checkedOf returns what it takes to check the files of a project. It is of these files as they
// are. Only if a look at them takes long, that is not so for each question, unless isCheck says
// that it is about mistakes in them.
func (s *mcpServer) checkedOf(p *editorProject, isCheck bool) *askedProject {
	c := s.checked[p]
	if c == nil {
		c = &askedProject{checkedProject: checkedProject{o: p.o, isOwn: p.isOwn}}
		s.checked[p] = c
	}
	if c.isLooked || c.b != nil && !isCheck && time.Since(c.looked) < pauseAfter(c.took) {
		return c
	}
	start := time.Now()
	state, isSettled := c.stateOf()
	c.isLooked, c.looked, c.took = true, start, time.Since(start)
	// After an error it tries again, since the reason can be something else than these files. That is
	// not so for a mistake in a rule
	if c.b != nil && !c.isBefore && c.isSettled && c.state == state && !c.b.isOld() {
		return c
	}
	c.state, c.isSettled = state, isSettled
	c.load(s.co, p.b)
	if c.c != nil && p.system != nil {
		p.own = c.c.missing.own.ruled
		p.system.SetOwn(p.own)
	}
	return c
}

// stateOf returns a number that stands for the files of a project, and those of others that it has
// class names from. When one comes, goes or changes, it is another number. Only a file that was
// written just now can change once more without that, and then isSettled is false.
func (c *askedProject) stateOf() (state uint64, isSettled bool) {
	var files []string
	for _, file := range c.files {
		files = append(files, filepath.FromSlash(file))
	}
	c.o.walk(func(file string, _ bool) { files = append(files, file) })
	slices.Sort(files)
	var sum maphash.Hash
	sum.SetSeed(seed)
	now := clock()
	isSettled = true
	for _, file := range statAll(slices.Compact(files)) {
		maphash.WriteComparable(&sum, file)
		isSettled = isSettled && settled(file.mod, now)
	}
	return sum.Sum64(), isSettled
}

// countUsed finds out which classes the pages of a project have.
func (s *mcpServer) countUsed(p *editorProject) {
	c := s.checkedOf(p, false)
	if c.used.system != p.system || c.used.state != c.state || !c.isSettled {
		c.used.state = c.state
		c.used.update(p.system, c.files)
	}
}
