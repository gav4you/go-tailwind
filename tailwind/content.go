package tailwind

import (
	"iter"

	"github.com/gav4you/go4wind/internal/nameset"
)

// Content holds the class candidates of a set of content files. The candidates
// are always the set [ExtractFiles] collects from the same files.
type Content struct {
	ex     *Extractor
	names  *nameset.Set
	split  func(text string) iter.Seq[string] // into words, or lines
	words  *nameset.Words
	custom map[string]*nameset.Words // for the config's functions, by their key
}

// NewContent returns an empty [Content] for a config: its separator, its prefix
// and its functions for content.
func NewContent(cfg *Config) *Content {
	c := &Content{ex: NewExtractor(cfg), names: nameset.New(), split: jsLines, custom: map[string]*nameset.Words{}}
	if c.ex.inWords {
		c.split = jsWords
	}
	c.words = c.names.Words(c.ex.candidates)
	for key := range cfg.Extract {
		candidates, _ := c.ex.extractor(key)
		c.custom[key] = c.names.Words(candidates)
	}
	return c
}

// Set records the text of a file, in place of what it held before. An error
// comes from the config's functions for content, and changes nothing.
//
// Several goroutines can call Set at once, for different files, unless the
// config has functions for content.
func (c *Content) Set(file, text string) (err error) {
	defer catchBuildError(&err)
	ext := extension(file)
	text = c.ex.transform(ext, text)
	if _, key := c.ex.extractor(ext); key != "." {
		c.custom[key].Set(file, jsLines(text))
	} else {
		c.words.Set(file, c.split(text))
	}
	return nil
}

// Remove forgets a file.
func (c *Content) Remove(file string) { c.names.Remove(file) }

// Candidates returns the candidates of all files.
func (c *Content) Candidates() []string { return c.names.Names() }
