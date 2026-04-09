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
		if i > 0 {
			if item.kind != items[i-1].kind {
				sb.WriteString("\n")
			} else if item.startLine > items[i-1].endLine+1 {
				// User had blank line(s) between same-kind items - preserve one
				sb.WriteString("\n")
			}
		}

		// Batch consecutive consts for aligned formatting
		if item.kind == "const" {
			// Check if this is the first const in a batch (or previous was not const)
			if i == 0 || items[i-1].kind != "const" {
				// Collect all consecutive consts
				var consts []*parser.Const
				for j := i; j < len(items) && items[j].kind == "const"; j++ {
					consts = append(consts, items[j].constNode)
				}
				formatConstsAligned(sb, consts)
				// Skip the rest of the consts in this batch
				continue
			}
			// Already formatted as part of a batch above — skip
			continue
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
	if c.Comment != "" {
		writeComment(sb, c.Comment, indent)
	}
	fmt.Fprintf(sb, "%sconst %s %s = %s;\n", indent, c.Type.String(), c.Name, c.Value)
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

	for _, c := range consts {
		if c.Comment != "" {
			writeComment(sb, c.Comment, indent)
		}
		fmt.Fprintf(sb, "%sconst %-*s %-*s = %s;\n",
			indent,
			maxTypeWidth, c.Type.String(),
			maxNameWidth, c.Name,
			c.Value,
		)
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
func (h *Handler) rangeFormatting(_ *glsp.Context, params *protocol.DocumentRangeFormattingParams) ([]protocol.TextEdit, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return nil, nil
	}

	formatted := formatFile(doc.File, doc.Content)
	if formatted == doc.Content {
		return nil, nil
	}

	// Extract the lines within the requested range
	origLines := strings.Split(doc.Content, "\n")
	fmtLines := strings.Split(formatted, "\n")

	startLine := int(params.Range.Start.Line)
	endLine := int(params.Range.End.Line)
	if endLine >= len(origLines) {
		endLine = len(origLines) - 1
	}

	// Find the corresponding formatted range
	// Use full document replacement scoped to the requested range
	rangeEndChar := uint32(0)
	if endLine < len(origLines) {
		rangeEndChar = uint32(len(origLines[endLine]))
	}

	// Build the replacement text from formatted lines within range
	if endLine >= len(fmtLines) {
		endLine = len(fmtLines) - 1
	}
	var newText string
	if startLine <= endLine && startLine < len(fmtLines) {
		selectedLines := fmtLines[startLine : endLine+1]
		newText = strings.Join(selectedLines, "\n")
	} else {
		return nil, nil
	}

	return []protocol.TextEdit{
		{
			Range: protocol.Range{
				Start: protocol.Position{Line: uint32(startLine), Character: 0},
				End:   protocol.Position{Line: uint32(endLine), Character: rangeEndChar},
			},
			NewText: newText,
		},
	}, nil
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
