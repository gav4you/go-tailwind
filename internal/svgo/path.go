package svgo

import (
	"math"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
)

// command is a part of a path, such as "L 1 2".
type command struct {
	name byte
	args []float64
}

// argCount is how many numbers a command has, or -1 for what is no command.
func argCount(name byte) int {
	switch name | 0x20 {
	case 'z':
		return 0
	case 'h', 'v':
		return 1
	case 'm', 'l', 't':
		return 2
	case 's', 'q':
		return 4
	case 'c':
		return 6
	case 'a':
		return 7
	}
	return -1
}

// parsePath reads the attribute d up to the first mistake.
func parsePath(d string) []command {
	var path []command
	var c command
	canHaveComma, hadComma := false, false
	for i := 0; i < len(d); {
		char := d[i]
		if strings.IndexByte(space, char) >= 0 {
			i++
			continue
		}
		if canHaveComma && char == ',' {
			if hadComma {
				break
			}
			hadComma = true
			i++
			continue
		}
		if argCount(char) >= 0 && char >= 'A' {
			if hadComma || c.name == 0 && char|0x20 != 'm' || len(c.args) > 0 {
				break
			}
			c = command{name: char}
			canHaveComma = false
			if argCount(char) == 0 {
				path = append(path, c)
			}
			i++
			continue
		}
		if c.name == 0 {
			break
		}
		x, length := math.NaN(), 0
		switch n := len(c.args); {
		case c.name|0x20 != 'a' || n == 2 || n > 4:
			x, length = readNumber(d[i:])
		case n < 2: // a radius
			if char != '+' && char != '-' {
				x, length = readNumber(d[i:])
			}
		case char == '0' || char == '1': // a flag
			x, length = float64(char-'0'), 1
		}
		if x != x {
			break
		}
		c.args = append(c.args, x)
		canHaveComma, hadComma = true, false
		i += length
		if argCount(c.name) == 0 {
			path[len(path)-1].args = c.args // a mistake that svgo keeps
		}
		if len(c.args) == argCount(c.name) {
			path = append(path, c)
			c.args = nil
			switch c.name {
			case 'M':
				c.name = 'L'
			case 'm':
				c.name = 'l'
			}
		}
	}
	return path
}

// readNumber reads the number that s starts with, or gives NaN. An "e" without
// an exponent is taken too.
func readNumber(s string) (x float64, length int) {
	i := 0
	sign := func() {
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
	}
	digits := func() (n int) {
		for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
			n++
		}
		return n
	}
	sign()
	n := digits()
	if i < len(s) && s[i] == '.' {
		i++
		n += digits()
	}
	if n == 0 {
		return math.NaN(), 0
	}
	end := i
	if i < len(s) && s[i]|0x20 == 'e' {
		i++
		sign()
		if digits() > 0 {
			end = i
		}
	}
	x, _ = strconv.ParseFloat(s[:end], 64) // too large is infinite
	return x, i
}

// printPath prints commands, and leaves out the letters that repeat the one
// before. Numbers get digits digits after the point, or all of them if it is -1.
func printPath(path []command, digits int) string {
	var b []byte
	var name byte
	var last float64
	for i, c := range path {
		repeats := i > 0 && (name == c.name && name|0x20 != 'm' || name == 'M' && c.name == 'L' || name == 'm' && c.name == 'l')
		if !repeats {
			name = c.name
			if i == 0 && len(path) > 1 {
				// Lines after the first point take their letter from it.
				switch path[1].name {
				case 'L':
					name = 'M'
				case 'l':
					name = 'm'
				}
			}
			b = append(b, name)
		}
		for j, x := range c.args {
			if digits >= 0 {
				x = toFixed(x, digits)
			}
			if (j > 0 || repeats) && needsSpace(last, x) {
				b = append(b, ' ')
			}
			b = append(b, formatNumber(x)...)
			last = x
		}
	}
	return string(b)
}

// needsSpace says whether there has to be a space between two numbers.
func needsSpace(last, x float64) bool {
	isInteger := last == math.Trunc(last) && !math.IsInf(last, 0)
	return !(x < 0 || x > 0 && x < 1 && !isInteger)
}

func printNumbers(numbers []float64) string {
	return printPath([]command{{0, numbers}}, -1)[1:]
}

// toFixed rounds to a number of digits after the point.
func toFixed(x float64, digits int) float64 {
	scale := 1.0
	for range digits {
		scale *= 10
	}
	return jsmath.Round(x*scale) / scale
}

// commands gives the path of n. A step finds it as the last one has left it,
// and not rounded as in the attribute d.
func (n *node) commands() []command {
	if n.path == nil {
		n.path = parsePath(n.attr("d"))
		if len(n.path) > 0 && n.path[0].name == 'm' {
			n.path[0].name = 'M'
		}
	}
	return n.path
}

// setCommands gives n another path.
func (n *node) setCommands(path []command) {
	n.path = path
	n.set("d", printPath(withoutMoves(path), pathDigits))
}

// withoutMoves leaves out a point to move to that another one follows at once.
func withoutMoves(path []command) []command {
	var short []command
	for _, c := range path {
		if last := len(short) - 1; last >= 0 && c.name|0x20 == 'm' && short[last].name|0x20 == 'm' {
			short = short[:last]
		}
		short = append(short, c)
	}
	return short
}
