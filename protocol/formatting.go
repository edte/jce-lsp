package protocol

import (
	"fmt"
	"sort"
	"strings"

	"github.com/edte/jce-lsp/parser"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

func (h *Handler) formatting(_ *glsp.Context, params *protocol.DocumentFormattingParams) ([]protocol.TextEdit, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return nil, nil
	}

	formatted := formatFile(doc.File, doc.Content)
	if formatted == doc.Content {
		return nil, nil
	}

	// Return a single edit that replaces the entire document
	lines := strings.Count(doc.Content, "\n")
	lastLine := strings.Split(doc.Content, "\n")
	lastLineLen := 0
	if len(lastLine) > 0 {
		lastLineLen = len(lastLine[len(lastLine)-1])
	}

	conv := newPosConverter(doc.Content)
	_ = conv

	return []protocol.TextEdit{
		{
			Range: protocol.Range{
				Start: protocol.Position{Line: 0, Character: 0},
				End:   protocol.Position{Line: uint32(lines), Character: uint32(lastLineLen)},
			},
			NewText: formatted,
		},
	}, nil
}

const indent = "    " // 4 spaces

func formatFile(file *parser.File, original string) string {
	var sb strings.Builder

	// Format file-level comments
	if file.Comment != "" {
		writeComment(&sb, file.Comment, "")
		sb.WriteString("\n")
	}

	// Format includes
	for i, inc := range file.Includes {
		if i > 0 {
			sb.WriteString("\n")
		}
		fmt.Fprintf(&sb, "#include \"%s\"\n", inc.Path)
	}

	// Blank line between includes and modules
	if len(file.Includes) > 0 && len(file.Modules) > 0 {
		sb.WriteString("\n")
	}

	// Format modules
	for i, mod := range file.Modules {
		if i > 0 {
			sb.WriteString("\n")
		}
		formatModule(&sb, mod)
	}

	return sb.String()
}

// moduleItem represents any item inside a module, for sorting by position.
type moduleItem struct {
	startLine int
	endLine   int
	format    func(sb *strings.Builder)
	comment   string
	kind      string
	constNode *parser.Const // only set for kind=="const"
}

func formatModule(sb *strings.Builder, mod *parser.Module) {
	if mod.Comment != "" {
		writeComment(sb, mod.Comment, "")
	}
	fmt.Fprintf(sb, "module %s\n{\n", mod.Name)

	// Collect all items and sort by original position
	var items []moduleItem

	for _, s := range mod.Structs {
		s := s // capture
		items = append(items, moduleItem{
			startLine: s.Range_.Start.Line,
			endLine:   s.Range_.End.Line,
			comment:   s.Comment,
			kind:      "struct",
			format:    func(sb *strings.Builder) { formatStruct(sb, s) },
		})
	}
	for _, e := range mod.Enums {
		e := e
		items = append(items, moduleItem{
			startLine: e.Range_.Start.Line,
			endLine:   e.Range_.End.Line,
			comment:   e.Comment,
			kind:      "enum",
			format:    func(sb *strings.Builder) { formatEnum(sb, e) },
		})
	}
	for _, iface := range mod.Interfaces {
		iface := iface
		items = append(items, moduleItem{
			startLine: iface.Range_.Start.Line,
			endLine:   iface.Range_.End.Line,
			comment:   iface.Comment,
			kind:      "interface",
			format:    func(sb *strings.Builder) { formatInterface(sb, iface) },
		})
	}
	for _, c := range mod.Consts {
		c := c
		items = append(items, moduleItem{
			startLine: c.Range_.Start.Line,
			endLine:   c.Range_.End.Line,
			comment:   c.Comment,
			kind:      "const",
			constNode: c,
			format:    func(sb *strings.Builder) { formatConst(sb, c) },
		})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].startLine < items[j].startLine
	})

	for i, item := range items {
		// Batch consecutive consts for aligned formatting
		if item.kind == "const" {
			// Check if this is the first const in a batch (or previous was not const)
			if i == 0 || items[i-1].kind != "const" {
				// Add blank line before const group if needed
				if i > 0 {
					sb.WriteString("\n")
				}
				// Collect all consecutive consts, split by blank lines
				var allConsts []moduleItem
				for j := i; j < len(items) && items[j].kind == "const"; j++ {
					allConsts = append(allConsts, items[j])
				}
				// Split into groups by blank lines
				groups := splitConstGroups(allConsts)
				for gi, group := range groups {
					if gi > 0 {
						sb.WriteString("\n")
					}
					var consts []*parser.Const
					for _, item := range group {
						consts = append(consts, item.constNode)
					}
					formatConstsAligned(sb, consts)
				}
			}
			// Skip individual const items (handled by batch above)
			continue
		}

		if i > 0 {
			prevKind := items[i-1].kind
			if item.kind != prevKind {
				sb.WriteString("\n")
			} else {
				// Same-kind non-const items always get a blank line separator
				sb.WriteString("\n")
			}
		}
		item.format(sb)
	}

	sb.WriteString("};\n")
}

func formatStruct(sb *strings.Builder, s *parser.Struct) {
	if s.Comment != "" {
		writeComment(sb, s.Comment, indent)
	}
	fmt.Fprintf(sb, "%sstruct %s\n%s{\n", indent, s.Name, indent)

	if len(s.Fields) > 0 {
		formatFields(sb, s.Fields)
	}

	fmt.Fprintf(sb, "%s};\n", indent)
}

func formatFields(sb *strings.Builder, fields []*parser.Field) {
	// Calculate alignment widths
	maxIDWidth := 0
	maxModWidth := 0
	maxTypeWidth := 0
	maxNameWidth := 0

	type fieldParts struct {
		id       string
		modifier string
		typStr   string
		name     string
		defVal   string
		comment  string
	}

	parts := make([]fieldParts, len(fields))
	for i, f := range fields {
		p := fieldParts{
			id:       fmt.Sprintf("%d", f.ID),
			modifier: f.Modifier,
			typStr:   f.Type.String(),
			name:     f.Name,
			defVal:   f.Default,
			comment:  f.Comment,
		}
		parts[i] = p

		if len(p.id) > maxIDWidth {
			maxIDWidth = len(p.id)
		}
		if len(p.modifier) > maxModWidth {
			maxModWidth = len(p.modifier)
		}
		if len(p.typStr) > maxTypeWidth {
			maxTypeWidth = len(p.typStr)
		}
		nameWithDefault := p.name
		if p.defVal != "" {
			nameWithDefault += " = " + p.defVal
		}
		if len(nameWithDefault) > maxNameWidth {
			maxNameWidth = len(nameWithDefault)
		}
	}

	// Check if any field has a comment (for alignment)
	hasComments := false
	for _, p := range parts {
		if p.comment != "" {
			hasComments = true
			break
		}
	}

	for _, p := range parts {
		// Multi-line comments go above the field as independent comment lines
		if p.comment != "" && strings.Contains(p.comment, "\n") {
			writeComment(sb, p.comment, indent+indent)
		}

		fieldDef := fmt.Sprintf("%s%s%-*s %-*s %-*s %s",
			indent, indent,
			maxIDWidth, p.id,
			maxModWidth, p.modifier,
			maxTypeWidth, p.typStr,
			p.name,
		)

		if p.defVal != "" {
			fieldDef += " = " + p.defVal
		}
		fieldDef += ";"

		// Single-line comments go at end of line
		if hasComments && p.comment != "" && !strings.Contains(p.comment, "\n") {
			minWidth := maxIDWidth + 1 + maxModWidth + 1 + maxTypeWidth + 1 + maxNameWidth + 1 + len(indent)*2
			for len(fieldDef) < minWidth+1 {
				fieldDef += " "
			}
			fieldDef += " // " + p.comment
		}

		sb.WriteString(fieldDef)
		sb.WriteString("\n")
	}
}

func formatEnum(sb *strings.Builder, e *parser.Enum) {
	if e.Comment != "" {
		writeComment(sb, e.Comment, indent)
	}
	fmt.Fprintf(sb, "%senum %s\n%s{\n", indent, e.Name, indent)

	if len(e.Members) > 0 {
		formatEnumMembers(sb, e.Members)
	}

	fmt.Fprintf(sb, "%s};\n", indent)
}

func formatEnumMembers(sb *strings.Builder, members []*parser.EnumMember) {
	maxNameWidth := 0
	maxValWidth := 0

	for _, m := range members {
		if len(m.Name) > maxNameWidth {
			maxNameWidth = len(m.Name)
		}
		if len(m.Value) > maxValWidth {
			maxValWidth = len(m.Value)
		}
	}

	hasComments := false
	for _, m := range members {
		if m.Comment != "" {
			hasComments = true
			break
		}
	}

	for i, m := range members {
		line := fmt.Sprintf("%s%s%-*s", indent, indent, maxNameWidth, m.Name)

		if m.Value != "" {
			line += " = " + m.Value
		}

		if i < len(members)-1 {
			line += ","
		}

		if hasComments && m.Comment != "" {
			minWidth := len(indent)*2 + maxNameWidth + 3 + maxValWidth + 2
			for len(line) < minWidth {
				line += " "
			}
			line += " // " + m.Comment
		}

		sb.WriteString(line)
		sb.WriteString("\n")
	}
}

func formatInterface(sb *strings.Builder, iface *parser.Interface) {
	if iface.Comment != "" {
		writeComment(sb, iface.Comment, indent)
	}
	fmt.Fprintf(sb, "%sinterface %s\n%s{\n", indent, iface.Name, indent)

	for _, op := range iface.Operations {
		formatOperation(sb, op)
	}

	fmt.Fprintf(sb, "%s};\n", indent)
}

func formatOperation(sb *strings.Builder, op *parser.Operation) {
	if op.Comment != "" {
		writeComment(sb, op.Comment, indent+indent)
	}

	var params []string
	for _, p := range op.Params {
		param := ""
		if p.Direction != "" {
			param = p.Direction + " "
		}
		param += p.Type.String()
		if p.Name != "" {
			param += " " + p.Name
		}
		params = append(params, param)
	}

	fmt.Fprintf(sb, "%s%s%s %s(%s);\n",
		indent, indent,
		op.ReturnType.String(),
		op.Name,
		strings.Join(params, ", "),
	)
}

func formatConst(sb *strings.Builder, c *parser.Const) {
	line := fmt.Sprintf("%sconst %s %s = %s;", indent, c.Type.String(), c.Name, c.Value)
	if c.Comment != "" && !strings.Contains(c.Comment, "\n") {
		line += " // " + c.Comment
	} else if c.Comment != "" {
		writeComment(sb, c.Comment, indent)
	}
	sb.WriteString(line)
	sb.WriteString("\n")
}

// splitConstGroups splits consecutive const items into groups separated by blank lines.
func splitConstGroups(items []moduleItem) [][]moduleItem {
	if len(items) == 0 {
		return nil
	}
	var groups [][]moduleItem
	current := []moduleItem{items[0]}
	for i := 1; i < len(items); i++ {
		if items[i].startLine > items[i-1].endLine+1 {
			groups = append(groups, current)
			current = nil
		}
		current = append(current, items[i])
	}
	groups = append(groups, current)
	return groups
}

// formatConstsAligned formats multiple const declarations with aligned columns.
func formatConstsAligned(sb *strings.Builder, consts []*parser.Const) {
	if len(consts) <= 1 {
		for _, c := range consts {
			formatConst(sb, c)
		}
		return
	}

	// Calculate column widths for alignment
	maxTypeWidth := 0
	maxNameWidth := 0
	for _, c := range consts {
		tw := len(c.Type.String())
		if tw > maxTypeWidth {
			maxTypeWidth = tw
		}
		if len(c.Name) > maxNameWidth {
			maxNameWidth = len(c.Name)
		}
	}

	// Calculate value width for comment alignment
	maxValWidth := 0
	for _, c := range consts {
		if len(c.Value) > maxValWidth {
			maxValWidth = len(c.Value)
		}
	}

	hasComments := false
	for _, c := range consts {
		if c.Comment != "" {
			hasComments = true
			break
		}
	}

	for _, c := range consts {
		// Multi-line comments go above
		if c.Comment != "" && strings.Contains(c.Comment, "\n") {
			writeComment(sb, c.Comment, indent)
		}
		line := fmt.Sprintf("%sconst %-*s %-*s = %s;",
			indent,
			maxTypeWidth, c.Type.String(),
			maxNameWidth, c.Name,
			c.Value,
		)
		if hasComments && c.Comment != "" && !strings.Contains(c.Comment, "\n") {
			// Pad to align comments
			minWidth := len(indent) + 6 + maxTypeWidth + 1 + maxNameWidth + 3 + maxValWidth + 1
			for len(line) < minWidth {
				line += " "
			}
			line += " // " + c.Comment
		}
		sb.WriteString(line)
		sb.WriteString("\n")
	}
}

func writeComment(sb *strings.Builder, comment string, prefix string) {
	lines := strings.Split(comment, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "/*") {
			fmt.Fprintf(sb, "%s%s\n", prefix, line)
		} else {
			fmt.Fprintf(sb, "%s// %s\n", prefix, line)
		}
	}
}

// rangeFormatting formats only the selected range of a document.
// It finds AST nodes overlapping the selection and formats each one,
// using the same formatting logic as full-file formatting.
func (h *Handler) rangeFormatting(_ *glsp.Context, params *protocol.DocumentRangeFormattingParams) ([]protocol.TextEdit, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return nil, nil
	}

	startLine := int(params.Range.Start.Line)
	endLine := int(params.Range.End.Line)
	conv := newPosConverter(doc.Content)

	var edits []protocol.TextEdit

	for _, mod := range doc.File.Modules {
		// Collect overlapping structs
		for _, s := range mod.Structs {
			if !nodeOverlapsRange(s.Range_, startLine, endLine) {
				continue
			}
			var sb strings.Builder
			formatStruct(&sb, s)
			if edit := makeNodeEdit(s.Range_, sb.String(), doc.Content, conv); edit != nil {
				edits = append(edits, *edit)
			}
		}
		// Collect overlapping enums
		for _, e := range mod.Enums {
			if !nodeOverlapsRange(e.Range_, startLine, endLine) {
				continue
			}
			var sb strings.Builder
			formatEnum(&sb, e)
			if edit := makeNodeEdit(e.Range_, sb.String(), doc.Content, conv); edit != nil {
				edits = append(edits, *edit)
			}
		}
		// Collect overlapping interfaces
		for _, iface := range mod.Interfaces {
			if !nodeOverlapsRange(iface.Range_, startLine, endLine) {
				continue
			}
			var sb strings.Builder
			formatInterface(&sb, iface)
			if edit := makeNodeEdit(iface.Range_, sb.String(), doc.Content, conv); edit != nil {
				edits = append(edits, *edit)
			}
		}
		// Collect overlapping consts — split into groups by blank lines, align each group
		overlapping := collectOverlappingConsts(mod.Consts, startLine, endLine)
		if len(overlapping) > 0 {
			groups := splitConstNodeGroups(overlapping)
			for _, group := range groups {
				var sb strings.Builder
				formatConstsAligned(&sb, group)
				combinedRange := parser.Range{
					Start: group[0].Range_.Start,
					End:   group[len(group)-1].Range_.End,
				}
				if edit := makeNodeEdit(combinedRange, sb.String(), doc.Content, conv); edit != nil {
					edits = append(edits, *edit)
				}
			}
		}
	}

	if len(edits) == 0 {
		return nil, nil
	}
	return edits, nil
}

// nodeOverlapsRange checks if an AST node's range overlaps with [startLine, endLine].
func nodeOverlapsRange(r parser.Range, startLine, endLine int) bool {
	return r.Start.Line <= endLine && r.End.Line >= startLine
}

// splitConstNodeGroups splits consts into groups separated by blank lines (gap > 1 line).
func splitConstNodeGroups(consts []*parser.Const) [][]*parser.Const {
	if len(consts) == 0 {
		return nil
	}
	var groups [][]*parser.Const
	current := []*parser.Const{consts[0]}
	for i := 1; i < len(consts); i++ {
		if consts[i].Range_.Start.Line > consts[i-1].Range_.End.Line+1 {
			groups = append(groups, current)
			current = nil
		}
		current = append(current, consts[i])
	}
	groups = append(groups, current)
	return groups
}

// collectOverlappingConsts returns all consecutive consts that overlap the given range.
// It expands to include the full consecutive batch so alignment is consistent.
func collectOverlappingConsts(consts []*parser.Const, startLine, endLine int) []*parser.Const {
	if len(consts) == 0 {
		return nil
	}

	// Find which consts overlap the selection
	firstOverlap := -1
	lastOverlap := -1
	for i, c := range consts {
		if nodeOverlapsRange(c.Range_, startLine, endLine) {
			if firstOverlap < 0 {
				firstOverlap = i
			}
			lastOverlap = i
		}
	}
	if firstOverlap < 0 {
		return nil
	}

	// Expand to full consecutive batch (consts on adjacent lines)
	for firstOverlap > 0 {
		prev := consts[firstOverlap-1]
		cur := consts[firstOverlap]
		if cur.Range_.Start.Line-prev.Range_.End.Line <= 1 {
			firstOverlap--
		} else {
			break
		}
	}
	for lastOverlap < len(consts)-1 {
		cur := consts[lastOverlap]
		next := consts[lastOverlap+1]
		if next.Range_.Start.Line-cur.Range_.End.Line <= 1 {
			lastOverlap++
		} else {
			break
		}
	}

	return consts[firstOverlap : lastOverlap+1]
}

// makeNodeEdit creates a TextEdit replacing the node's original text.
// The replacement range starts at column 0 since formatted text includes indentation.
func makeNodeEdit(r parser.Range, formatted, content string, conv *posConverter) *protocol.TextEdit {
	fullRange := r
	fullRange.Start.Column = 0

	lines := strings.Split(content, "\n")
	endLine := fullRange.End.Line
	if endLine < len(lines) {
		fullRange.End.Column = len(lines[endLine])
	}

	var origSb strings.Builder
	for i := fullRange.Start.Line; i <= endLine && i < len(lines); i++ {
		origSb.WriteString(lines[i])
		if i < endLine {
			origSb.WriteString("\n")
		}
	}
	original := origSb.String()

	formatted = strings.TrimRight(formatted, "\n")
	if formatted == original {
		return nil
	}
	return &protocol.TextEdit{
		Range:   conv.rangeToProtocol(fullRange),
		NewText: formatted + "\n",
	}
}


// onTypeFormatting formats the document when a trigger character is typed.
func (h *Handler) onTypeFormatting(_ *glsp.Context, params *protocol.DocumentOnTypeFormattingParams) ([]protocol.TextEdit, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return nil, nil
	}

	formatted := formatFile(doc.File, doc.Content)
	if formatted == doc.Content {
		return nil, nil
	}

	// Replace the entire document — same as full formatting
	// The trigger character just determines *when* to format, not *what* to format
	lines := strings.Count(doc.Content, "\n")
	lastLine := strings.Split(doc.Content, "\n")
	lastLineLen := 0
	if len(lastLine) > 0 {
		lastLineLen = len(lastLine[len(lastLine)-1])
	}

	return []protocol.TextEdit{
		{
			Range: protocol.Range{
				Start: protocol.Position{Line: 0, Character: 0},
				End:   protocol.Position{Line: uint32(lines), Character: uint32(lastLineLen)},
			},
			NewText: formatted,
		},
	}, nil
}
