// Package svgo makes SVG images smaller. It is a port of SVGO 3 (MIT, Kir
// Belevich) with the plugins that it has on by default, as cssnano runs it on the
// images in a stylesheet, and gives the same bytes.
package svgo

import (
	"errors"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
)

// Limits for what a stylesheet can have in it. An image with more stays as it is.
const (
	maxDepth    = 200 // of the elements
	maxElements = 20_000
	maxAttrs    = 1000       // of one element
	maxInserted = 1000       // entities with markup in them
	maxSize     = 10_000_000 // bytes that entities stand for
)

var errTooMuch = errors.New("too much in one image")

// image is what the steps of Optimize work on.
type image struct {
	*node
	err error // what a step can't do
}

// The steps are svgo's preset-default, in its order. The first, removeDoctype, is
// not here, as parse only takes the entities out of a doctype.
var steps = []func(m *image){
	(*image).removeXMLProcInst,
	(*image).removeComments,
	(*image).removeMetadata,
	(*image).removeEditorsNSData,
	(*image).cleanupAttrs,
	(*image).checkStyles, // for mergeStyles and inlineStyles
	(*image).minifyStyles,
	(*image).cleanupIDs,
	(*image).removeUselessDefs,
	(*image).cleanupNumericValues,
	(*image).convertColors,
	(*image).removeUnknownsAndDefaults,
	(*image).removeNonInheritableGroupAttrs,
	(*image).removeUselessStrokeAndFill,
	(*image).removeViewBox,
	(*image).cleanupEnableBackground,
	(*image).removeHiddenElems,
	(*image).removeEmptyText,
	(*image).convertShapeToPath,
	(*image).convertEllipseToCircle,
	(*image).moveElemsAttrsToGroup,
	(*image).moveGroupAttrsToElems,
	(*image).collapseGroups,
	(*image).convertPathData,
	(*image).convertTransform,
	(*image).removeEmptyAttrs,
	(*image).removeEmptyContainers,
	(*image).mergePaths,
	(*image).removeUnusedNS,
	(*image).sortAttrs,
	(*image).sortDefsChildren,
	(*image).removeTitle,
	(*image).removeDesc,
}

// Optimize makes an image smaller. An error means that svgo or this port of it
// can't, and that the image has to stay as it is.
func Optimize(svg string) (string, error) {
	root, err := parse(svg)
	if err != nil {
		return "", err
	}
	m := &image{node: root}
	for _, step := range steps {
		if step(m); m.err != nil {
			return "", m.err
		}
	}
	var b strings.Builder
	root.print(&b)
	return b.String(), nil
}

var errStyle = errors.New("a style that this package can't make smaller")

// errSVGO is for the images at which svgo stops because of a mistake in it.
var errSVGO = errors.New("svgo has a mistake here, and stops")

// JavaScript's \s and \S.
const (
	spaceChars = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`
	spaceRE    = `[` + spaceChars + `]`
	notSpaceRE = `[^` + spaceChars + `]`
)

// trim is JavaScript's.
func trim(s string) string { return strings.TrimFunc(s, jsmath.IsSpace) }
