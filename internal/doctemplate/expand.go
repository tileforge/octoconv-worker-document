package doctemplate

import (
	"strings"

	"github.com/beevik/etree"
)

func word(e *etree.Element, tag string) bool {
	return e.Tag == tag && e.NamespaceURI() == wordNS
}

func textOf(e *etree.Element) (string, []*etree.Element) {
	var text strings.Builder
	cells := []*etree.Element{}
	var visit func(*etree.Element)
	visit = func(node *etree.Element) {
		if word(node, "t") {
			text.WriteString(node.Text())
			cells = append(cells, node)
			return
		}
		for _, child := range node.ChildElements() {
			visit(child)
		}
	}
	visit(e)
	return text.String(), cells
}

func marker(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "{{") || !strings.HasSuffix(text, "}}") {
		return "", false
	}
	expr := strings.TrimSpace(text[2 : len(text)-2])
	if strings.ContainsAny(expr, "{}") {
		return "", false
	}
	return expr, true
}

type branch struct{ parent, condition, alternate bool }

func containsDrawing(e *etree.Element, block bool) bool {
	for _, child := range e.ChildElements() {
		// A static logo can share a paragraph with a scalar field, but
		// consuming an entire marker paragraph would silently discard it.
		if word(child, "p") || (block && (word(child, "drawing") || word(child, "pict"))) || containsDrawing(child, block) {
			return true
		}
	}
	return false
}

// A block starts and ends with dedicated sibling paragraphs. Skipped
// sections are never evaluated, so optional fields may be absent.
func (j *job) expand(parent *etree.Element, s scope, part string) error {
	visible := true
	stack := []branch{}
	for _, e := range parent.ChildElements() {
		if err := j.ctx.Err(); err != nil {
			return err
		}
		paragraph := word(e, "p")
		if paragraph {
			text, _ := textOf(e)
			// Text boxes have their own paragraph scope. Never consume a
			// surrounding drawing as if it were a standalone control tag.
			expr, _ := marker(text)
			block := strings.HasPrefix(expr, "#if ") || expr == "else" || expr == "/if"
			if strings.Contains(text, "{{") && containsDrawing(e, block) {
				return errTag
			}
			switch {
			case strings.HasPrefix(expr, "#if "):
				b := branch{parent: visible}
				if visible {
					flag, err := s.flag(expr[len("#if "):])
					if err != nil {
						return err
					}
					b.condition = flag
				}
				stack = append(stack, b)
				visible = visible && b.condition
				parent.RemoveChild(e)
				continue
			case expr == "else":
				if len(stack) == 0 || stack[len(stack)-1].alternate {
					return errTag
				}
				current := &stack[len(stack)-1]
				current.alternate = true
				visible = current.parent && !current.condition
				parent.RemoveChild(e)
				continue
			case expr == "/if":
				if len(stack) == 0 {
					return errTag
				}
				visible = stack[len(stack)-1].parent
				stack = stack[:len(stack)-1]
				parent.RemoveChild(e)
				continue
			}
		}
		if !visible {
			parent.RemoveChild(e)
			continue
		}
		if paragraph {
			if err := j.paragraph(e, s, part); err != nil {
				return err
			}
			continue
		}
		if word(e, "tr") {
			text, _ := textOf(e)
			tag, _, found := strings.Cut(strings.TrimSpace(text), "}}")
			if found && strings.HasPrefix(tag, "{{") && strings.HasPrefix(strings.TrimSpace(tag[2:]), "#each ") {
				if s.row != nil || !strings.HasSuffix(strings.TrimSpace(text), "{{/each}}") {
					return errTag
				}
				name := strings.TrimSpace(tag[2:])[len("#each "):]
				if err := j.rows(e, s, part, name); err != nil {
					return err
				}
				continue
			}
		}
		if err := j.expand(e, s, part); err != nil {
			return err
		}
	}
	if len(stack) != 0 {
		return errTag
	}
	if word(parent, "tc") {
		// A false branch can remove the only content of a cell. Word
		// requires a final paragraph even when that cell is empty.
		children := parent.ChildElements()
		if len(children) == 0 || !word(children[len(children)-1], "p") {
			parent.CreateElement("p").Space = parent.Space
		}
	}
	return nil
}

func (j *job) rows(row *etree.Element, s scope, part, name string) error {
	v, err := s.lookup(name)
	if err != nil {
		return err
	}
	items, ok := v.([]any)
	if !ok {
		return errValue
	}
	if len(items) > 1000 {
		return errLimit
	}
	// Bound copied markup as well as inserted values before cloning any row.
	example := etree.NewDocument()
	example.SetRoot(row.Copy())
	raw, err := example.WriteToBytes()
	if err != nil {
		return errPackage
	}
	j.textLeft -= len(items) * len(raw)
	if j.textLeft < 0 {
		return errLimit
	}
	parent := row.Parent()
	for _, item := range items {
		fields, ok := item.(map[string]any)
		if !ok {
			return errValue
		}
		next := row.Copy()
		parent.InsertChild(row, next)
		j.reidentify(next)
		if err := j.expand(next, scope{root: s.root, row: fields}, part); err != nil {
			return err
		}
	}
	parent.RemoveChild(row)
	return nil
}

func (j *job) paragraph(p *etree.Element, s scope, part string) error {
	text, nodes := textOf(p)
	if !strings.Contains(text, "{{") {
		return nil
	}
	if expr, ok := marker(text); ok {
		cmd := strings.Fields(expr)
		if len(cmd) > 0 && (cmd[0] == "image" || cmd[0] == "qr") {
			return j.picture(nodes, s, part, cmd)
		}
	}
	// Word splits a single placeholder into multiple w:r/w:t nodes. Build
	// each replacement from the original text once, keeping the opening
	// run's style and preserving unaffected prefix and suffix runs.
	var out strings.Builder
	index, base := 0, 0
	current := nodes[0].Text()
	writeThrough := func(end int, keep bool) {
		for index < len(nodes) {
			limit := base + len(current)
			n := min(end, limit) - base
			if keep {
				out.WriteString(current[:n])
			}
			current = current[n:]
			base += n
			if end < limit {
				return
			}
			setText(nodes[index], out.String())
			out.Reset()
			index++
			if index < len(nodes) {
				current = nodes[index].Text()
			}
			if end == limit {
				return
			}
		}
	}
	for cursor := 0; cursor < len(text); {
		i := strings.Index(text[cursor:], "{{")
		if i < 0 {
			break
		}
		i += cursor
		k := strings.Index(text[i+2:], "}}")
		if k < 0 || k > 512 {
			return errTag
		}
		end := i + 2 + k + 2
		expr := strings.TrimSpace(text[i+2 : end-2])
		var result string
		if s.row == nil || (!strings.HasPrefix(expr, "#each ") && expr != "/each") {
			value, err := s.format(expr)
			if err != nil {
				return err
			}
			result = value
		}
		j.textLeft -= len(result)
		if j.textLeft < 0 {
			return errLimit
		}
		writeThrough(i, true)
		out.WriteString(result)
		writeThrough(end, false)
		cursor = end
	}
	writeThrough(len(text), true)
	return nil
}

func setText(e *etree.Element, text string) {
	e.SetText(text)
	if strings.TrimSpace(text) != text {
		e.CreateAttr("xml:space", "preserve")
	}
}
