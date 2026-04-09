package parser

import (
	"fmt"
	"strings"
	"unicode"
)

// TokenType represents the type of a lexical token.
type TokenType int

const (
	// Special tokens
	TokenEOF TokenType = iota
	TokenError
	TokenComment    // // or /* */
	TokenLineComment // //
	TokenBlockComment // /* */

	// Literals
	TokenIdent   // identifier
	TokenInt     // integer literal
	TokenFloat   // float literal
	TokenString  // "string"
	TokenHexInt  // 0x...

	// Keywords
	TokenModule
	TokenStruct
	TokenEnum
	TokenInterface
	TokenConst
	TokenKey
	TokenRouteKey
	TokenRequire
	TokenOptional
	TokenOut
	TokenInclude
	TokenVoid
	TokenUnsigned

	// Types
	TokenBool
	TokenByte
	TokenShort
	TokenInt_
	TokenLong
	TokenFloat_
	TokenDouble
	TokenString_
	TokenVector
	TokenMap

	// Boolean literals
	TokenTrue
	TokenFalse

	// Symbols
	TokenLBrace    // {
	TokenRBrace    // }
	TokenLParen    // (
	TokenRParen    // )
	TokenLAngle    // <
	TokenRAngle    // >
	TokenLBracket  // [
	TokenRBracket  // ]
	TokenSemicolon // ;
	TokenComma     // ,
	TokenAssign    // =
	TokenColon     // :
	TokenDot       // .
	TokenHash      // #
	TokenMinus     // -
	TokenPlus      // +
	TokenStar      // *
)

var tokenNames = map[TokenType]string{
	TokenEOF:          "EOF",
	TokenError:        "Error",
	TokenComment:      "Comment",
	TokenLineComment:  "LineComment",
	TokenBlockComment: "BlockComment",
	TokenIdent:        "Ident",
	TokenInt:          "Int",
	TokenFloat:        "Float",
	TokenString:       "String",
	TokenHexInt:       "HexInt",
	TokenModule:       "module",
	TokenStruct:       "struct",
	TokenEnum:         "enum",
	TokenInterface:    "interface",
	TokenConst:        "const",
	TokenKey:          "key",
	TokenRouteKey:     "routekey",
	TokenRequire:      "require",
	TokenOptional:     "optional",
	TokenOut:          "out",
	TokenInclude:      "#include",
	TokenVoid:         "void",
	TokenUnsigned:     "unsigned",
	TokenBool:         "bool",
	TokenByte:         "byte",
	TokenShort:        "short",
	TokenInt_:         "int",
	TokenLong:         "long",
	TokenFloat_:       "float",
	TokenDouble:       "double",
	TokenString_:      "string",
	TokenVector:       "vector",
	TokenMap:          "map",
	TokenTrue:         "true",
	TokenFalse:        "false",
	TokenLBrace:       "{",
	TokenRBrace:       "}",
	TokenLParen:       "(",
	TokenRParen:       ")",
	TokenLAngle:       "<",
	TokenRAngle:       ">",
	TokenLBracket:     "[",
	TokenRBracket:     "]",
	TokenSemicolon:    ";",
	TokenComma:        ",",
	TokenAssign:       "=",
	TokenColon:        ":",
	TokenDot:          ".",
	TokenHash:         "#",
	TokenMinus:        "-",
	TokenPlus:         "+",
	TokenStar:         "*",
}

func (t TokenType) String() string {
	if name, ok := tokenNames[t]; ok {
		return name
	}
	return fmt.Sprintf("Token(%d)", int(t))
}

// keywords maps keyword strings to their token types.
var keywords = map[string]TokenType{
	"module":    TokenModule,
	"struct":    TokenStruct,
	"enum":      TokenEnum,
	"interface": TokenInterface,
	"const":     TokenConst,
	"key":       TokenKey,
	"routekey":  TokenRouteKey,
	"require":   TokenRequire,
	"optional":  TokenOptional,
	"out":       TokenOut,
	"void":      TokenVoid,
	"unsigned":  TokenUnsigned,
	"bool":      TokenBool,
	"byte":      TokenByte,
	"short":     TokenShort,
	"int":       TokenInt_,
	"long":      TokenLong,
	"float":     TokenFloat_,
	"double":    TokenDouble,
	"string":    TokenString_,
	"vector":    TokenVector,
	"map":       TokenMap,
	"true":      TokenTrue,
	"false":     TokenFalse,
}

// Position represents a position in source code.
type Position struct {
	Line   int // 0-based line number
	Column int // 0-based column number (byte offset in line)
	Offset int // byte offset from start of input
}

// Token represents a lexical token with its value and position.
type Token struct {
	Type  TokenType
	Value string
	Pos   Position
	End   Position
}

func (t Token) String() string {
	return fmt.Sprintf("%s(%q) at %d:%d", t.Type, t.Value, t.Pos.Line+1, t.Pos.Column+1)
}

// Lexer tokenizes JCE source code.
type Lexer struct {
	input   string
	pos     int // current byte position in input
	line    int // current line (0-based)
	col     int // current column (0-based)
	tokens  []Token
}

// NewLexer creates a new lexer for the given input.
func NewLexer(input string) *Lexer {
	return &Lexer{
		input: input,
	}
}

// Tokenize scans the entire input and returns all tokens.
func (l *Lexer) Tokenize() []Token {
	for {
		tok := l.nextToken()
		l.tokens = append(l.tokens, tok)
		if tok.Type == TokenEOF || tok.Type == TokenError {
			break
		}
	}
	return l.tokens
}

func (l *Lexer) currentPos() Position {
	return Position{Line: l.line, Column: l.col, Offset: l.pos}
}

func (l *Lexer) peek() byte {
	if l.pos >= len(l.input) {
		return 0
	}
	return l.input[l.pos]
}

func (l *Lexer) peekAt(offset int) byte {
	p := l.pos + offset
	if p >= len(l.input) {
		return 0
	}
	return l.input[p]
}

func (l *Lexer) advance() byte {
	if l.pos >= len(l.input) {
		return 0
	}
	ch := l.input[l.pos]
	l.pos++
	if ch == '\n' {
		l.line++
		l.col = 0
	} else {
		l.col++
	}
	return ch
}

func (l *Lexer) skipWhitespace() {
	for l.pos < len(l.input) {
		ch := l.input[l.pos]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			l.advance()
		} else {
			break
		}
	}
}

func (l *Lexer) nextToken() Token {
	l.skipWhitespace()

	if l.pos >= len(l.input) {
		return Token{Type: TokenEOF, Pos: l.currentPos(), End: l.currentPos()}
	}

	start := l.currentPos()
	ch := l.peek()

	// Comments
	if ch == '/' {
		if l.peekAt(1) == '/' {
			return l.scanLineComment(start)
		}
		if l.peekAt(1) == '*' {
			return l.scanBlockComment(start)
		}
	}

	// Include directive: #include
	if ch == '#' {
		return l.scanInclude(start)
	}

	// String literal
	if ch == '"' {
		return l.scanString(start)
	}

	// Number literal
	if ch >= '0' && ch <= '9' {
		return l.scanNumber(start)
	}

	// Identifier or keyword
	if isIdentStart(ch) {
		return l.scanIdent(start)
	}

	// Single-character symbols
	l.advance()
	switch ch {
	case '{':
		return Token{Type: TokenLBrace, Value: "{", Pos: start, End: l.currentPos()}
	case '}':
		return Token{Type: TokenRBrace, Value: "}", Pos: start, End: l.currentPos()}
	case '(':
		return Token{Type: TokenLParen, Value: "(", Pos: start, End: l.currentPos()}
	case ')':
		return Token{Type: TokenRParen, Value: ")", Pos: start, End: l.currentPos()}
	case '<':
		return Token{Type: TokenLAngle, Value: "<", Pos: start, End: l.currentPos()}
	case '>':
		return Token{Type: TokenRAngle, Value: ">", Pos: start, End: l.currentPos()}
	case '[':
		return Token{Type: TokenLBracket, Value: "[", Pos: start, End: l.currentPos()}
	case ']':
		return Token{Type: TokenRBracket, Value: "]", Pos: start, End: l.currentPos()}
	case ';':
		return Token{Type: TokenSemicolon, Value: ";", Pos: start, End: l.currentPos()}
	case ',':
		return Token{Type: TokenComma, Value: ",", Pos: start, End: l.currentPos()}
	case '=':
		return Token{Type: TokenAssign, Value: "=", Pos: start, End: l.currentPos()}
	case ':':
		return Token{Type: TokenColon, Value: ":", Pos: start, End: l.currentPos()}
	case '.':
		return Token{Type: TokenDot, Value: ".", Pos: start, End: l.currentPos()}
	case '-':
		// Check if this is a negative number
		if l.peek() >= '0' && l.peek() <= '9' {
			return l.scanNumber(start)
		}
		return Token{Type: TokenMinus, Value: "-", Pos: start, End: l.currentPos()}
	case '+':
		return Token{Type: TokenPlus, Value: "+", Pos: start, End: l.currentPos()}
	case '*':
		return Token{Type: TokenStar, Value: "*", Pos: start, End: l.currentPos()}
	}

	return Token{
		Type:  TokenError,
		Value: fmt.Sprintf("unexpected character: %c", ch),
		Pos:   start,
		End:   l.currentPos(),
	}
}

func (l *Lexer) scanLineComment(start Position) Token {
	l.advance() // skip /
	l.advance() // skip /
	begin := l.pos
	for l.pos < len(l.input) && l.peek() != '\n' {
		l.advance()
	}
	return Token{
		Type:  TokenLineComment,
		Value: l.input[begin:l.pos],
		Pos:   start,
		End:   l.currentPos(),
	}
}

func (l *Lexer) scanBlockComment(start Position) Token {
	l.advance() // skip /
	l.advance() // skip *
	begin := l.pos
	for l.pos < len(l.input) {
		if l.peek() == '*' && l.peekAt(1) == '/' {
			end := l.pos
			l.advance() // skip *
			l.advance() // skip /
			return Token{
				Type:  TokenBlockComment,
				Value: l.input[begin:end],
				Pos:   start,
				End:   l.currentPos(),
			}
		}
		l.advance()
	}
	return Token{
		Type:  TokenError,
		Value: "unterminated block comment",
		Pos:   start,
		End:   l.currentPos(),
	}
}

func (l *Lexer) scanInclude(start Position) Token {
	l.advance() // skip #
	// Skip whitespace between # and include
	for l.pos < len(l.input) && (l.peek() == ' ' || l.peek() == '\t') {
		l.advance()
	}
	// Read the word after #
	wordStart := l.pos
	for l.pos < len(l.input) && isIdentChar(l.peek()) {
		l.advance()
	}
	word := l.input[wordStart:l.pos]
	if word != "include" {
		return Token{Type: TokenHash, Value: "#", Pos: start, End: l.currentPos()}
	}
	// Skip whitespace
	for l.pos < len(l.input) && (l.peek() == ' ' || l.peek() == '\t') {
		l.advance()
	}
	// Read the include path (either "path" or <path>)
	var path string
	if l.peek() == '"' {
		l.advance() // skip "
		pathStart := l.pos
		for l.pos < len(l.input) && l.peek() != '"' && l.peek() != '\n' {
			l.advance()
		}
		path = l.input[pathStart:l.pos]
		if l.peek() == '"' {
			l.advance() // skip closing "
		}
	} else if l.peek() == '<' {
		l.advance() // skip <
		pathStart := l.pos
		for l.pos < len(l.input) && l.peek() != '>' && l.peek() != '\n' {
			l.advance()
		}
		path = l.input[pathStart:l.pos]
		if l.peek() == '>' {
			l.advance() // skip closing >
		}
	}
	return Token{
		Type:  TokenInclude,
		Value: path,
		Pos:   start,
		End:   l.currentPos(),
	}
}

func (l *Lexer) scanString(start Position) Token {
	l.advance() // skip opening "
	var sb strings.Builder
	for l.pos < len(l.input) {
		ch := l.peek()
		if ch == '"' {
			l.advance() // skip closing "
			return Token{
				Type:  TokenString,
				Value: sb.String(),
				Pos:   start,
				End:   l.currentPos(),
			}
		}
		if ch == '\\' {
			l.advance() // skip backslash
			if l.pos < len(l.input) {
				escaped := l.advance()
				switch escaped {
				case 'n':
					sb.WriteByte('\n')
				case 't':
					sb.WriteByte('\t')
				case 'r':
					sb.WriteByte('\r')
				case '\\':
					sb.WriteByte('\\')
				case '"':
					sb.WriteByte('"')
				default:
					sb.WriteByte('\\')
					sb.WriteByte(escaped)
				}
			}
			continue
		}
		if ch == '\n' {
			break
		}
		sb.WriteByte(l.advance())
	}
	return Token{
		Type:  TokenError,
		Value: "unterminated string",
		Pos:   start,
		End:   l.currentPos(),
	}
}

func (l *Lexer) scanNumber(start Position) Token {
	begin := l.pos
	// Handle leading minus (already advanced past '-' in nextToken)
	hasMinus := false
	if l.pos > start.Offset {
		hasMinus = true
	}
	_ = hasMinus

	// Hex number: 0x...
	if l.peek() == '0' && l.peekAt(1) == 'x' {
		l.advance() // 0
		l.advance() // x
		for l.pos < len(l.input) && isHexDigit(l.peek()) {
			l.advance()
		}
		return Token{
			Type:  TokenHexInt,
			Value: l.input[begin:l.pos],
			Pos:   start,
			End:   l.currentPos(),
		}
	}

	// Decimal or float
	for l.pos < len(l.input) && l.peek() >= '0' && l.peek() <= '9' {
		l.advance()
	}

	// Check for float
	isFloat := false
	if l.peek() == '.' {
		isFloat = true
		l.advance()
		for l.pos < len(l.input) && l.peek() >= '0' && l.peek() <= '9' {
			l.advance()
		}
	}

	// Exponent
	if l.peek() == 'e' || l.peek() == 'E' {
		isFloat = true
		l.advance()
		if l.peek() == '+' || l.peek() == '-' {
			l.advance()
		}
		for l.pos < len(l.input) && l.peek() >= '0' && l.peek() <= '9' {
			l.advance()
		}
	}

	// Float suffix
	if l.peek() == 'f' || l.peek() == 'F' {
		isFloat = true
		l.advance()
	}

	value := l.input[begin:l.pos]
	tokenType := TokenInt
	if isFloat {
		tokenType = TokenFloat
	}

	return Token{
		Type:  TokenType(tokenType),
		Value: value,
		Pos:   start,
		End:   l.currentPos(),
	}
}

func (l *Lexer) scanIdent(start Position) Token {
	begin := l.pos
	for l.pos < len(l.input) && isIdentChar(l.peek()) {
		l.advance()
	}
	value := l.input[begin:l.pos]

	// Check if it's a keyword
	if tokenType, ok := keywords[value]; ok {
		return Token{
			Type:  tokenType,
			Value: value,
			Pos:   start,
			End:   l.currentPos(),
		}
	}

	return Token{
		Type:  TokenIdent,
		Value: value,
		Pos:   start,
		End:   l.currentPos(),
	}
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIdentChar(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func isHexDigit(ch byte) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}

// IsComment returns true if the token is a comment.
func (t Token) IsComment() bool {
	return t.Type == TokenLineComment || t.Type == TokenBlockComment
}

// IsKeyword returns true if the token is a JCE keyword.
func (t Token) IsKeyword() bool {
	return t.Type >= TokenModule && t.Type <= TokenUnsigned
}

// IsType returns true if the token is a JCE type.
func (t Token) IsType() bool {
	return (t.Type >= TokenBool && t.Type <= TokenMap) || t.Type == TokenVoid || t.Type == TokenUnsigned
}

// TrimComment trims leading/trailing whitespace and * from block comment content.
func TrimComment(s string) string {
	lines := strings.Split(s, "\n")
	var result []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "* ")
		if line != "" {
			result = append(result, line)
		}
	}
	return strings.Join(result, "\n")
}

// Helper for unicode-aware identifier detection (unused for now, JCE is ASCII)
var _ = unicode.IsLetter
