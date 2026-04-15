package parser

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseError represents a parsing error with position.
type ParseError struct {
	Message string
	Pos     Position
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Pos.Line+1, e.Pos.Column+1, e.Message)
}

// Parser parses a stream of tokens into an AST.
type Parser struct {
	tokens  []Token
	pos     int
	errors  []*ParseError
	comments []Token // collected comments for association
}

// NewParser creates a new parser for the given tokens.
func NewParser(tokens []Token) *Parser {
	return &Parser{tokens: tokens}
}

// Parse parses the entire input and returns a File AST node.
func Parse(input string) (*File, []*ParseError) {
	lexer := NewLexer(input)
	tokens := lexer.Tokenize()
	parser := NewParser(tokens)
	file := parser.parseFile()
	return file, parser.errors
}

func (p *Parser) peek() Token {
	// Skip comments, but collect them
	for p.pos < len(p.tokens) {
		tok := p.tokens[p.pos]
		if tok.IsComment() {
			p.comments = append(p.comments, tok)
			p.pos++
			continue
		}
		return tok
	}
	return Token{Type: TokenEOF}
}

func (p *Parser) advance() Token {
	tok := p.peek()
	if tok.Type != TokenEOF {
		p.pos++
	}
	return tok
}

// peekAt looks ahead n tokens (skipping comments), where peekAt(0) == peek().
func (p *Parser) peekAt(n int) Token {
	saved := p.pos
	savedComments := len(p.comments)
	var tok Token
	for i := 0; i <= n; i++ {
		tok = p.peek()
		if tok.Type == TokenEOF {
			break
		}
		if i < n {
			p.pos++
		}
	}
	p.pos = saved
	p.comments = p.comments[:savedComments]
	return tok
}

func (p *Parser) expect(t TokenType) Token {
	tok := p.advance()
	if tok.Type != t {
		p.addError(tok.Pos, "expected %s, got %s", t, tok.Type)
	}
	return tok
}

func (p *Parser) addError(pos Position, format string, args ...any) {
	p.errors = append(p.errors, &ParseError{
		Message: fmt.Sprintf(format, args...),
		Pos:     pos,
	})
}

// consumeLatestComment returns consecutive comments that end on or just above
// the given position's line. Supports multi-line comment blocks.
func (p *Parser) consumeLatestComment(pos Position) string {
	if len(p.comments) == 0 {
		return ""
	}

	// Find all consecutive comments ending at or just before this line
	var collected []string
	for i := len(p.comments) - 1; i >= 0; i-- {
		c := p.comments[i]
		// First comment must be adjacent to the position
		if len(collected) == 0 {
			if c.End.Line != pos.Line && c.End.Line != pos.Line-1 {
				return ""
			}
		} else {
			// Subsequent comments must be on consecutive lines
			nextComment := p.comments[i+1]
			if nextComment.Pos.Line-c.End.Line > 1 {
				break
			}
		}

		var text string
		if c.Type == TokenLineComment {
			text = strings.TrimSpace(c.Value)
		} else {
			// Preserve block comment with /* */ markers
			text = "/*" + c.Value + "*/"
		}
		collected = append(collected, text)
	}

	if len(collected) == 0 {
		return ""
	}

	// Remove consumed comments
	p.comments = p.comments[:len(p.comments)-len(collected)]

	// Reverse to get correct order (we collected bottom-up)
	for i, j := 0, len(collected)-1; i < j; i, j = i+1, j-1 {
		collected[i], collected[j] = collected[j], collected[i]
	}

	return strings.Join(collected, "\n")
}

// consumeTrailingComment checks for a comment on the same line after the node.
func (p *Parser) consumeTrailingComment() string {
	if p.pos >= len(p.tokens) {
		return ""
	}
	// The previous token's line determines "same line"
	prevLine := p.tokens[p.pos-1].End.Line

	tok := p.tokens[p.pos]
	if tok.IsComment() && tok.Pos.Line == prevLine {
		p.pos++ // consume the comment token so peek() won't re-collect it
		return strings.TrimSpace(tok.Value)
	}
	return ""
}

func (p *Parser) parseFile() *File {
	file := &File{}
	startPos := p.peek().Pos

	// Collect file-level leading comments (collected by peek above).
	// Comments that are adjacent to the first declaration (line diff <= 1)
	// are left for consumeLatestComment to attach to the declaration.
	if len(p.comments) > 0 {
		// Find the split point: comments adjacent to the first token belong to the declaration
		split := len(p.comments)
		for i := len(p.comments) - 1; i >= 0; i-- {
			c := p.comments[i]
			if i == len(p.comments)-1 {
				// Last comment must be adjacent to the first declaration
				if startPos.Line-c.End.Line <= 1 {
					split = i
				} else {
					break
				}
			} else {
				// Previous comments must be consecutive with the next one
				next := p.comments[i+1]
				if next.Pos.Line-c.End.Line <= 1 {
					split = i
				} else {
					break
				}
			}
		}

		if split > 0 {
			var texts []string
			for _, c := range p.comments[:split] {
				if c.Type == TokenLineComment {
					texts = append(texts, strings.TrimSpace(c.Value))
				} else {
					texts = append(texts, "/*"+c.Value+"*/")
				}
			}
			file.Comment = strings.Join(texts, "\n")
			p.comments = p.comments[split:]
		}
	}

	for p.peek().Type != TokenEOF {
		tok := p.peek()
		switch tok.Type {
		case TokenInclude:
			inc := p.parseInclude()
			if inc != nil {
				file.Includes = append(file.Includes, inc)
			}
		case TokenModule:
			mod := p.parseModule()
			if mod != nil {
				file.Modules = append(file.Modules, mod)
			}
		case TokenError:
			p.addError(tok.Pos, "%s", tok.Value)
			p.advance()
		default:
			p.addError(tok.Pos, "unexpected token: %s", tok.Value)
			p.advance()
		}
	}

	endPos := p.peek().Pos
	file.Range_ = Range{Start: startPos, End: endPos}
	return file
}

func (p *Parser) parseInclude() *Include {
	tok := p.advance() // consume #include
	return &Include{
		Path:   tok.Value,
		Range_: Range{Start: tok.Pos, End: tok.End},
	}
}

func (p *Parser) parseModule() *Module {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)
	p.advance() // consume "module"

	nameTok := p.expect(TokenIdent)
	mod := &Module{
		Name:      nameTok.Value,
		Comment:   comment,
		NameRange: Range{Start: nameTok.Pos, End: nameTok.End},
	}

	p.expect(TokenLBrace)

	for p.peek().Type != TokenRBrace && p.peek().Type != TokenEOF {
		tok := p.peek()
		switch tok.Type {
		case TokenStruct:
			s := p.parseStruct()
			if s != nil {
				mod.Structs = append(mod.Structs, s)
			}
		case TokenEnum:
			e := p.parseEnum()
			if e != nil {
				mod.Enums = append(mod.Enums, e)
			}
		case TokenInterface:
			iface := p.parseInterface()
			if iface != nil {
				mod.Interfaces = append(mod.Interfaces, iface)
			}
		case TokenConst:
			c := p.parseConst()
			if c != nil {
				mod.Consts = append(mod.Consts, c)
			}
		case TokenKey:
			// key[StructName, field1, field2]; — skip compound key declaration
			p.advance() // consume "key"
			if p.peek().Type == TokenLBracket {
				p.advance() // consume "["
				for p.peek().Type != TokenRBracket && p.peek().Type != TokenEOF {
					p.advance()
				}
				if p.peek().Type == TokenRBracket {
					p.advance() // consume "]"
				}
				if p.peek().Type == TokenSemicolon {
					p.advance() // consume ";"
				}
			}
		default:
			p.addError(tok.Pos, "unexpected token in module: %s", tok.Value)
			p.advance()
		}
	}

	endTok := p.expect(TokenRBrace)
	// Optional trailing semicolon
	if p.peek().Type == TokenSemicolon {
		endTok = p.advance()
	}

	mod.Range_ = Range{Start: start, End: endTok.End}
	return mod
}

func (p *Parser) parseStruct() *Struct {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)
	p.advance() // consume "struct"

	nameTok := p.expect(TokenIdent)
	s := &Struct{
		Name:      nameTok.Value,
		Comment:   comment,
		NameRange: Range{Start: nameTok.Pos, End: nameTok.End},
	}

	p.expect(TokenLBrace)

	for p.peek().Type != TokenRBrace && p.peek().Type != TokenEOF {
		field := p.parseField()
		if field != nil {
			s.Fields = append(s.Fields, field)
		}
	}

	endTok := p.expect(TokenRBrace)
	if p.peek().Type == TokenSemicolon {
		endTok = p.advance()
	}

	// Collect key fields
	for _, f := range s.Fields {
		if f.Modifier == "key" {
			s.Keys = append(s.Keys, f.Name)
		}
	}

	s.Range_ = Range{Start: start, End: endTok.End}
	return s
}

func (p *Parser) parseField() *Field {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)

	// Field format: <id> <modifier> <type> <name> [= <default>] ;
	// Or: key [<modifier> <type> <name>]

	field := &Field{
		Range_: Range{Start: start},
	}

	tok := p.peek()

	// Parse field ID (number)
	if tok.Type == TokenInt || tok.Type == TokenHexInt {
		idTok := p.advance()
		id, err := strconv.Atoi(idTok.Value)
		if err != nil {
			p.addError(idTok.Pos, "invalid field ID: %s", idTok.Value)
		}
		field.ID = id

		// Check missing space between field ID and next token
		next := p.peek()
		if next.Type != TokenEOF && idTok.End.Offset == next.Pos.Offset {
			p.addError(next.Pos, "missing space after field ID %d", id)
		}
	} else {
		p.addError(tok.Pos, "expected field ID (number), got %s", tok.Value)
		// Try to recover by skipping to next semicolon
		p.skipToSemicolon()
		return nil
	}

	// Parse modifier: require, optional, or key combinations
	tok = p.peek()
	switch tok.Type {
	case TokenRequire:
		field.Modifier = "require"
		p.advance()
	case TokenOptional:
		field.Modifier = "optional"
		p.advance()
	default:
		// modifier is optional in some JCE dialects, default to optional
		field.Modifier = "optional"
	}

	// Check for "key" modifier (can appear before or after require/optional)
	if p.peek().Type == TokenKey {
		p.advance()
		// key can be combined: "0 require key int id;"
	}

	// Parse type
	field.Type = p.parseType()

	// Parse field name
	nameTok := p.expect(TokenIdent)
	field.Name = nameTok.Value
	field.NameRange = Range{Start: nameTok.Pos, End: nameTok.End}

	// Skip fixed-size array syntax: name[size]
	if p.peek().Type == TokenLBracket {
		p.advance() // skip [
		if p.peek().Type == TokenInt || p.peek().Type == TokenHexInt {
			p.advance() // skip size
		}
		p.expect(TokenRBracket) // skip ]
	}

	// Parse default value
	if p.peek().Type == TokenAssign {
		p.advance() // skip =
		field.Default = p.parseDefaultValue()
	}

	// Expect semicolon
	endTok := p.expect(TokenSemicolon)
	field.Range_ = Range{Start: start, End: endTok.End}

	// Get trailing comment or leading comment
	if comment != "" {
		field.Comment = comment
	} else {
		field.Comment = p.consumeTrailingComment()
	}

	return field
}

func (p *Parser) parseType() TypeExpr {
	start := p.peek().Pos
	tok := p.advance()

	var typeName string

	switch tok.Type {
	case TokenUnsigned:
		// unsigned int, unsigned short, unsigned byte
		next := p.advance()
		typeName = "unsigned " + next.Value
	case TokenBool, TokenByte, TokenShort, TokenInt_, TokenLong,
		TokenFloat_, TokenDouble, TokenString_, TokenVoid:
		typeName = tok.Value
	case TokenVector:
		typeName = "vector"
	case TokenMap:
		typeName = "map"
	case TokenIdent:
		typeName = tok.Value
		// Support Module::Type qualified names
		for p.peek().Type == TokenColon && p.peekAt(1).Type == TokenColon {
			p.advance() // skip first :
			p.advance() // skip second :
			next := p.expect(TokenIdent)
			typeName += "::" + next.Value
		}
	default:
		p.addError(tok.Pos, "expected type, got %s", tok.Value)
		return TypeExpr{Name: "unknown", Range_: Range{Start: start, End: tok.End}}
	}

	typeExpr := TypeExpr{
		Name:   typeName,
		Range_: Range{Start: start},
	}

	// Parse generic parameters: <T> or <K, V>
	if p.peek().Type == TokenLAngle {
		p.advance() // skip <
		for {
			param := p.parseType()
			typeExpr.Params = append(typeExpr.Params, &param)
			if p.peek().Type == TokenComma {
				p.advance()
				continue
			}
			break
		}
		p.expect(TokenRAngle)
	}

	typeExpr.Range_.End = p.tokens[p.pos-1].End
	return typeExpr
}

func (p *Parser) parseDefaultValue() string {
	// Collect tokens until semicolon, handling nested expressions
	var parts []string
	depth := 0
	for p.peek().Type != TokenSemicolon || depth > 0 {
		if p.peek().Type == TokenEOF {
			break
		}
		tok := p.advance()
		switch tok.Type {
		case TokenLBrace, TokenLAngle, TokenLParen:
			depth++
		case TokenRBrace, TokenRAngle, TokenRParen:
			depth--
		case TokenString:
			// Preserve quotes for string literals
			parts = append(parts, "\""+tok.Value+"\"")
			continue
		}
		parts = append(parts, tok.Value)
	}
	return strings.Join(parts, "")
}

func (p *Parser) parseEnum() *Enum {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)
	p.advance() // consume "enum"

	nameTok := p.expect(TokenIdent)
	enum := &Enum{
		Name:      nameTok.Value,
		Comment:   comment,
		NameRange: Range{Start: nameTok.Pos, End: nameTok.End},
	}

	p.expect(TokenLBrace)

	for p.peek().Type != TokenRBrace && p.peek().Type != TokenEOF {
		member := p.parseEnumMember()
		if member != nil {
			enum.Members = append(enum.Members, member)
		}
	}

	endTok := p.expect(TokenRBrace)
	if p.peek().Type == TokenSemicolon {
		endTok = p.advance()
	}

	enum.Range_ = Range{Start: start, End: endTok.End}
	return enum
}

func (p *Parser) parseEnumMember() *EnumMember {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)

	nameTok := p.expect(TokenIdent)
	member := &EnumMember{
		Name:      nameTok.Value,
		Comment:   comment,
		NameRange: Range{Start: nameTok.Pos, End: nameTok.End},
	}

	// Optional value assignment
	if p.peek().Type == TokenAssign {
		p.advance() // skip =
		valTok := p.advance()
		member.Value = valTok.Value
	}

	// Enum members can be separated by , or ;
	if p.peek().Type == TokenComma || p.peek().Type == TokenSemicolon {
		p.advance()
	}

	member.Range_ = Range{Start: start, End: p.tokens[p.pos-1].End}

	// Get trailing comment or leading comment
	if comment != "" {
		member.Comment = comment
	} else {
		member.Comment = p.consumeTrailingComment()
	}

	return member
}

func (p *Parser) parseInterface() *Interface {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)
	p.advance() // consume "interface"

	nameTok := p.expect(TokenIdent)
	iface := &Interface{
		Name:      nameTok.Value,
		Comment:   comment,
		NameRange: Range{Start: nameTok.Pos, End: nameTok.End},
	}

	p.expect(TokenLBrace)

	for p.peek().Type != TokenRBrace && p.peek().Type != TokenEOF {
		op := p.parseOperation()
		if op != nil {
			iface.Operations = append(iface.Operations, op)
		}
	}

	endTok := p.expect(TokenRBrace)
	if p.peek().Type == TokenSemicolon {
		endTok = p.advance()
	}

	iface.Range_ = Range{Start: start, End: endTok.End}
	return iface
}

func (p *Parser) parseOperation() *Operation {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)

	// Parse return type
	retType := p.parseType()

	// Parse operation name
	nameTok := p.expect(TokenIdent)
	op := &Operation{
		ReturnType: retType,
		Name:       nameTok.Value,
		Comment:    comment,
		NameRange:  Range{Start: nameTok.Pos, End: nameTok.End},
	}

	// Parse parameters
	p.expect(TokenLParen)
	for p.peek().Type != TokenRParen && p.peek().Type != TokenEOF {
		param := p.parseParam()
		if param != nil {
			op.Params = append(op.Params, param)
		}
		if p.peek().Type == TokenComma {
			p.advance()
		}
	}
	p.expect(TokenRParen)

	// Expect semicolon
	endTok := p.expect(TokenSemicolon)
	op.Range_ = Range{Start: start, End: endTok.End}

	// Get trailing comment or leading comment
	if comment == "" {
		op.Comment = p.consumeTrailingComment()
	}

	return op
}

func (p *Parser) parseParam() *Param {
	start := p.peek().Pos
	param := &Param{}

	// Check for "out" direction
	if p.peek().Type == TokenOut {
		param.Direction = "out"
		p.advance()
	}

	// Parse type
	param.Type = p.parseType()

	// Parse name (optional in some cases)
	if p.peek().Type == TokenIdent {
		nameTok := p.advance()
		param.Name = nameTok.Value
	}

	param.Range_ = Range{Start: start, End: p.tokens[p.pos-1].End}
	return param
}

func (p *Parser) parseConst() *Const {
	start := p.peek().Pos
	comment := p.consumeLatestComment(start)
	p.advance() // consume "const"

	// Parse type
	constType := p.parseType()

	// Parse name
	nameTok := p.expect(TokenIdent)
	c := &Const{
		Type:      constType,
		Name:      nameTok.Value,
		Comment:   comment,
		NameRange: Range{Start: nameTok.Pos, End: nameTok.End},
	}

	// Parse value
	if p.peek().Type == TokenAssign {
		p.advance() // skip =
		c.Value = p.parseDefaultValue()
	}

	endTok := p.expect(TokenSemicolon)
	c.Range_ = Range{Start: start, End: endTok.End}

	// Get trailing comment or leading comment
	if comment == "" {
		c.Comment = p.consumeTrailingComment()
	}

	return c
}

func (p *Parser) skipToSemicolon() {
	for p.peek().Type != TokenSemicolon && p.peek().Type != TokenEOF {
		p.advance()
	}
	if p.peek().Type == TokenSemicolon {
		p.advance()
	}
}
