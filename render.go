package main

import (
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

type renderOpts struct {
	Color   bool   // ANSI colors and bold
	Links   bool   // OSC 8 hyperlinks on PR numbers
	Width   int    // terminal width; 0 = never wrap
	Current string // checked-out branch, to mark its PR
}

// row is one tree entry before layout.
type row struct {
	node   *Node
	prefix string // tree glyphs before the entry
	cont   string // glyphs for a wrapped second line
	words  []word
	marked bool
}

func flatten(top []*Node, current string) []row {
	var rows []row
	var walk func(n *Node, anc string, connector, cont string)
	walk = func(n *Node, anc, connector, cont string) {
		r := row{node: n, prefix: anc + connector}
		childAnc := anc + cont
		if n.PR != nil {
			stacked := n.Parent != nil && n.Parent.PR != nil
			r.words = statusWords(n.PR, stacked)
			r.marked = current != "" && n.PR.Head == current
			// A wrapped line keeps the line down to the children going.
			down := " "
			if len(n.Children) > 0 {
				down = "│"
			}
			r.cont = childAnc + down + strings.Repeat(" ", len(strconv.Itoa(n.PR.Number))+1)
		}
		rows = append(rows, r)
		for i, c := range n.Children {
			if i == len(n.Children)-1 {
				walk(c, childAnc, "└ ", "  ")
			} else {
				walk(c, childAnc, "├ ", "│ ")
			}
		}
	}
	for _, n := range top {
		walk(n, "", "", "")
	}
	return rows
}

func width(s string) int { return utf8.RuneCountInString(s) }

func wordsWidth(ws []word) int {
	n := 0
	for i, w := range ws {
		if i > 0 {
			n++
		}
		n += len(w.text)
	}
	return n
}

func render(top []*Node, o renderOpts) string {
	rows := flatten(top, o.Current)

	gutter := ""
	for _, r := range rows {
		if r.marked {
			gutter = "  "
		}
	}
	left := func(r row) int { // width of everything before the status words
		return width(gutter) + width(r.prefix) + 1 + len(strconv.Itoa(r.node.PR.Number)) + 1 + width(r.node.PR.Title)
	}

	// Status words line up in one column: the widest left part among the
	// rows that fit on one line, as long as that column fits the terminal.
	col := 0
	for _, r := range rows {
		if r.node.PR == nil || len(r.words) == 0 {
			continue
		}
		if l := left(r); (o.Width == 0 || l+2+wordsWidth(r.words) <= o.Width) && l > col {
			col = l
		}
	}

	// Only align when every one-line row can use the column; a half-aligned
	// list looks worse than none.
	for _, r := range rows {
		if r.node.PR == nil || o.Width == 0 {
			continue
		}
		wsW := wordsWidth(r.words)
		if left(r)+2+wsW <= o.Width && col+2+wsW > o.Width {
			col = 0
			break
		}
	}

	var b strings.Builder
	for _, r := range rows {
		g := gutter
		if r.marked {
			g = "* "
		}
		if r.node.PR == nil {
			b.WriteString(g + r.prefix + style(o, cDim, "on "+r.node.Header) + "\n")
			continue
		}
		p := r.node.PR
		num := "#" + strconv.Itoa(p.Number)
		numS := num
		if o.Links {
			numS = "\x1b]8;;" + p.URL + "\x1b\\" + num + "\x1b]8;;\x1b\\"
		}
		head := func(title string) string { // "#123 title", styled
			if r.marked {
				return style(o, "1", numS+" "+title)
			}
			return numS + " " + title
		}
		ws := renderWords(o, r.words)
		wsW := wordsWidth(r.words)
		l := left(r)

		if o.Width == 0 || l+2+wsW <= o.Width {
			pad := max(2, col-l+2)
			if wsW == 0 {
				pad = 0
			}
			b.WriteString(g + r.prefix + head(p.Title) + strings.Repeat(" ", pad) + ws + "\n")
			continue
		}

		// Too long: break the title at a space, and put the rest of it and
		// the status words on a second line, under the title.
		// Keep the title whole when it fits; only the words move down.
		first, rest := p.Title, ""
		if l > o.Width {
			first, rest = splitAt(p.Title, o.Width-(l-width(p.Title)))
		}
		contW := width(gutter) + width(r.cont)
		restRoom := o.Width - contW - 2 - wsW
		if wsW == 0 {
			restRoom = o.Width - contW
		}
		if width(rest) > restRoom {
			rest = truncate(rest, restRoom)
		}
		b.WriteString(g + r.prefix + head(first) + "\n")
		line2 := gutter + r.cont + style(o, boldIf(r.marked), rest)
		if wsW > 0 {
			if rest != "" {
				line2 += "  "
			}
			line2 += ws
		}
		b.WriteString(strings.TrimRight(line2, " ") + "\n")
	}
	return b.String()
}

func boldIf(on bool) string {
	if on {
		return "1"
	}
	return ""
}

// splitAt breaks s into a first part of at most n runes, at a space when possible.
func splitAt(s string, n int) (string, string) {
	if n <= 0 {
		return "", s
	}
	rs := []rune(s)
	if len(rs) <= n {
		return s, ""
	}
	cut := n
	for i := n; i > n/2; i-- {
		if rs[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimRight(string(rs[:cut]), " "), strings.TrimLeft(string(rs[cut:]), " ")
}

func truncate(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	if n <= 1 {
		return ""
	}
	return string(rs[:n-1]) + "…"
}

func renderWords(o renderOpts, ws []word) string {
	parts := make([]string, len(ws))
	for i, w := range ws {
		parts[i] = style(o, w.color, w.text)
	}
	return strings.Join(parts, " ")
}

func style(o renderOpts, code, s string) string {
	if !o.Color || code == "" || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// supportsLinks reports whether the terminal is known to understand OSC 8
// hyperlinks. It is an allow-list: unknown terminals, including macOS
// Terminal.app, get plain numbers. FORCE_HYPERLINK=1/0 overrides.
func supportsLinks() bool {
	if v, ok := os.LookupEnv("FORCE_HYPERLINK"); ok {
		return v != "0" && v != ""
	}
	if os.Getenv("TMUX") != "" || os.Getenv("STY") != "" {
		return false
	}
	switch os.Getenv("TERM_PROGRAM") {
	case "Apple_Terminal":
		return false
	case "iTerm.app", "WezTerm", "vscode", "ghostty", "Hyper", "Tabby", "rio", "WarpTerminal":
		return true
	}
	switch os.Getenv("TERM") {
	case "xterm-kitty", "xterm-ghostty", "alacritty", "foot", "wezterm":
		return true
	}
	if v, err := strconv.Atoi(os.Getenv("VTE_VERSION")); err == nil && v >= 5000 {
		return true // GNOME Terminal and other VTE terminals (Ubuntu's default)
	}
	return os.Getenv("WT_SESSION") != "" || os.Getenv("KONSOLE_VERSION") != ""
}
