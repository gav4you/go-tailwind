package upgrade

import (
	"os"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// bucket is a part of a new stylesheet. They stand in this order.
type bucket int

const (
	importBucket bucket = iota
	configBucket
	pluginBucket
	sourceBucket
	variantBucket
	themeBucket
	compatibleBucket
	utilityBucket
	userBucket
	noBucket
)

func bucketOf(n *tailwind.Node) bucket {
	if n.Type != tailwind.AtRuleNode {
		return userBucket
	}
	switch n.Name {
	case "import", "charset", "tailwind":
		return importBucket
	case "layer":
		if !n.HasBody {
			return importBucket
		}
	case "config":
		return configBucket
	case "plugin":
		return pluginBucket
	case "source":
		return sourceBucket
	case "custom-variant":
		return variantBucket
	case "theme":
		return themeBucket
	case "utility":
		return utilityBucket
	}
	return userBucket
}

// sort is sortBuckets. A comment goes with the rule after it, unless it stands behind another
// one in the same line.
func (s *Sheet) sort() {
	var comments []*tailwind.Node
	last := userBucket
	for i, n := range slices.Clone(s.root.Nodes) {
		if n.Type == tailwind.CommentNode {
			if len(comments) == 0 && i > 0 && !strings.Contains(n.Before, "\n") {
				s.buckets[last] = append(s.buckets[last], n)
			} else {
				comments = append(comments, n)
			}
			continue
		}
		last = bucketOf(n)
		s.buckets[last] = append(append(s.buckets[last], comments...), n)
		comments = nil
	}
	s.buckets[last] = append(s.buckets[last], comments...)
}

// add puts CSS into a bucket.
func (s *Sheet) add(b bucket, css string) {
	if css != "" {
		nodes := tailwind.ParseCSS(css).Nodes
		if nodes[0].Type == tailwind.CommentNode {
			nodes[0].Before = "\n" // it is not about the line before
		}
		s.buckets[b] = append(s.buckets[b], nodes...)
	}
}

// addConfig is migrateConfig and migratePreflight.
func (s *Sheet) addConfig(r Rules) {
	remove := func(b bucket, name string) {
		s.buckets[b] = slices.DeleteFunc(s.buckets[b], func(n *tailwind.Node) bool { return n.Type == tailwind.AtRuleNode && n.Name == name })
	}
	for _, plugin := range r.Plugins {
		s.add(pluginBucket, plugin)
	}
	if r.Config == nil {
		if len(s.buckets[configBucket]) == 0 && r.ConfigFile != "" {
			s.add(configBucket, "@config "+r.Quote+r.ConfigFile+r.Quote+";")
		}
	} else {
		remove(configBucket, "config")
		for _, source := range r.Sources {
			s.add(sourceBucket, "@source "+source+";")
		}
		s.add(variantBucket, r.Config.Variants)
		s.add(themeBucket, r.Config.Utilities)
		s.AddGradients(r.Config.Gradients)
		s.add(themeBucket, r.Config.Theme)
	}
	for _, source := range r.Inlined {
		s.add(sourceBucket, "@source "+source+";")
	}
	for _, variant := range r.Variants {
		s.add(variantBucket, variant)
	}
	for _, css := range r.Utilities {
		s.add(utilityBucket, css)
	}
	s.AddTheme("", r.Theme)
}

// AddGradients adds gradients of the project that have the colors of classes.
func (s *Sheet) AddGradients(gradients []tailwind4.UpgradedGradient) {
	if len(gradients) == 0 {
		return
	}
	var css []string
	for _, g := range gradients {
		css = append(css, g.CSS())
	}
	s.add(themeBucket, "/* In Tailwind 4 the colors of a gradient come with its place, which has a variable */\n"+strings.Join(css, "\n"))
}

// AddTheme adds a `@theme` with more lines. options are words such as " inline".
func (s *Sheet) AddTheme(options string, lines []string) {
	if len(lines) > 0 {
		s.add(themeBucket, "@theme"+options+" {\n  "+strings.Join(lines, "\n  ")+"\n}")
	}
}

// String returns the text of the new stylesheet. Rules of the project keep their lines, and
// what is new is written with the indentation that the file has.
func (s *Sheet) String() string {
	var parts []string
	for b := range noBucket {
		nodes := s.buckets[b]
		if len(nodes) == 0 {
			continue
		}
		p := printer{indent: s.indent}
		for i, n := range nodes {
			if i > 0 {
				p.WriteString("\n")
				if !(isLine(n) && isLine(nodes[i-1]) && !strings.Contains(strings.TrimPrefix(n.Before, "\n"), "\n") && b != utilityBucket || nodes[i-1].Type == tailwind.CommentNode) {
					p.WriteString("\n")
				}
				if n.Type == tailwind.CommentNode && !strings.Contains(n.Before, "\n") && b == bucketOf(nodes[i-1]) {
					text := strings.TrimRight(p.String(), "\n")
					p.Reset()
					p.WriteString(text + " ")
				}
			}
			p.node(n, 0)
		}
		parts = append(parts, p.String())
	}
	text := strings.Join(parts, "\n\n") + "\n"
	if strings.Contains(s.Text, "\r\n") {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	}
	if strings.HasPrefix(s.Text, "\ufeff") {
		text = "\ufeff" + text
	}
	return text
}

func isLine(n *tailwind.Node) bool { return n.Type == tailwind.AtRuleNode && !n.HasBody }

// printer writes nodes with an indentation of its own, and keeps the empty lines between them.
type printer struct {
	strings.Builder
	indent string
}

func (p *printer) node(n *tailwind.Node, depth int) {
	margin := strings.Repeat(p.indent, depth)
	switch n.Type {
	case tailwind.CommentNode:
		text := n.Text
		if n.NoRaws {
			text = " " + strings.TrimSpace(text) + " "
		}
		p.WriteString("/*" + shift(text, n, margin) + "*/")
	case tailwind.DeclNode:
		value := n.Value
		if n.RawText != "" && n.RawOf == n.Value {
			value = n.RawText
		}
		p.WriteString(n.Prop + ":")
		if !strings.HasPrefix(value, "\n") {
			p.WriteString(" ")
		}
		p.WriteString(shift(value, n, margin))
		if n.Important {
			p.WriteString(" !important")
		}
		p.WriteString(";")
	default:
		if n.Type == tailwind.RuleNode {
			selector := n.Selector
			if n.RawText != "" && n.RawOf == n.Selector {
				selector = n.RawText
			}
			var lines []string
			for _, part := range SplitList(selector, ',') {
				lines = append(lines, strings.TrimSpace(part))
			}
			separator := ", "
			if strings.Contains(selector, "\n") {
				separator = ",\n" + margin
			}
			p.WriteString(strings.Join(lines, separator))
		} else {
			p.WriteString("@" + n.Name)
			if n.Params != "" {
				p.WriteString(" " + shift(strings.TrimSpace(n.Params), n, margin))
			}
		}
		if n.Type == tailwind.AtRuleNode && !n.HasBody {
			p.WriteString(";")
			return
		}
		p.WriteString(" {")
		for i, c := range n.Nodes {
			if c.Type == tailwind.CommentNode && i > 0 && !strings.Contains(c.Before, "\n") && c.BeforeSet {
				p.WriteString(" ")
			} else {
				if i > 0 && strings.Count(c.Before, "\n") > 1 || i > 0 && (hasBlock(c) || hasBlock(n.Nodes[i-1])) && !c.BeforeSet {
					p.WriteString("\n")
				}
				p.WriteString("\n" + margin + p.indent)
			}
			p.node(c, depth+1)
		}
		p.WriteString("\n" + margin + "}")
	}
}

func hasBlock(n *tailwind.Node) bool {
	return n.Type == tailwind.RuleNode || n.Type == tailwind.AtRuleNode && n.HasBody
}

// shift moves the lines of a text after the first one as far as its node moves.
func shift(text string, n *tailwind.Node, margin string) string {
	if !strings.Contains(text, "\n") {
		return text
	}
	before := n.Before[strings.LastIndexByte(n.Before, '\n')+1:]
	lines := strings.Split(text, "\n")
	for i, line := range lines[1:] {
		if rest, ok := strings.CutPrefix(line, before); ok && strings.TrimSpace(line) != "" {
			lines[i+1] = margin + rest
		}
	}
	return strings.Join(lines, "\n")
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
