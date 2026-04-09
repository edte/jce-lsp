package protocol

import (
	"strings"
	"unicode/utf8"

	"github.com/edte/jce-lsp/parser"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// posConverter handles byte offset to UTF-16 code unit conversions.
type posConverter struct {
	lines []string
}

func newPosConverter(content string) *posConverter {
	return &posConverter{lines: strings.Split(content, "\n")}
}

// byteColToUTF16 converts a byte column offset to UTF-16 code units for a given line.
func (c *posConverter) byteColToUTF16(lineIdx, byteCol int) uint32 {
	if lineIdx >= len(c.lines) {
		return uint32(byteCol)
	}
	line := c.lines[lineIdx]
	if byteCol > len(line) {
		byteCol = len(line)
	}
	return utf16Len(line[:byteCol])
}

// posToProtocol converts a parser.Position (byte-based) to LSP Position (UTF-16-based).
func (c *posConverter) posToProtocol(pos parser.Position) protocol.Position {
	return protocol.Position{
		Line:      uint32(pos.Line),
		Character: c.byteColToUTF16(pos.Line, pos.Column),
	}
}

// rangeToProtocol converts a parser.Range to LSP Range.
func (c *posConverter) rangeToProtocol(r parser.Range) protocol.Range {
	return protocol.Range{
		Start: c.posToProtocol(r.Start),
		End:   c.posToProtocol(r.End),
	}
}

// utf16Len returns the number of UTF-16 code units for a UTF-8 string.
func utf16Len(s string) uint32 {
	var count uint32
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		if r >= 0x10000 {
			count += 2
		} else {
			count++
		}
	}
	return count
}

// utf16ColToByteCol converts a UTF-16 column to byte offset in a line.
func utf16ColToByteCol(line string, utf16Col uint32) int {
	var u16 uint32
	byteOffset := 0
	for byteOffset < len(line) {
		if u16 >= utf16Col {
			break
		}
		r, size := utf8.DecodeRuneInString(line[byteOffset:])
		byteOffset += size
		if r >= 0x10000 {
			u16 += 2
		} else {
			u16++
		}
	}
	return byteOffset
}
