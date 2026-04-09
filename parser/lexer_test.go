package parser

import (
	"testing"
)

func TestLexer_BasicTokens(t *testing.T) {
	input := `module Foo { };`
	lexer := NewLexer(input)
	tokens := lexer.Tokenize()

	expected := []TokenType{TokenModule, TokenIdent, TokenLBrace, TokenRBrace, TokenSemicolon, TokenEOF}
	if len(tokens) != len(expected) {
		t.Fatalf("expected %d tokens, got %d", len(expected), len(tokens))
	}
	for i, tok := range tokens {
		if tok.Type != expected[i] {
			t.Errorf("token[%d]: expected %s, got %s (%q)", i, expected[i], tok.Type, tok.Value)
		}
	}
}

func TestLexer_Types(t *testing.T) {
	input := `bool byte short int long float double string vector map`
	lexer := NewLexer(input)
	tokens := lexer.Tokenize()

	expected := []TokenType{
		TokenBool, TokenByte, TokenShort, TokenInt_, TokenLong,
		TokenFloat_, TokenDouble, TokenString_, TokenVector, TokenMap,
		TokenEOF,
	}
	if len(tokens) != len(expected) {
		t.Fatalf("expected %d tokens, got %d", len(expected), len(tokens))
	}
	for i, tok := range tokens {
		if tok.Type != expected[i] {
			t.Errorf("token[%d]: expected %s, got %s", i, expected[i], tok.Type)
		}
	}
}

func TestLexer_Numbers(t *testing.T) {
	tests := []struct {
		input    string
		typ      TokenType
		value    string
	}{
		{"42", TokenInt, "42"},
		{"0xFF", TokenHexInt, "0xFF"},
		{"3.14", TokenFloat, "3.14"},
		{"1e10", TokenFloat, "1e10"},
		{"2.5f", TokenFloat, "2.5f"},
	}
	for _, tt := range tests {
		lexer := NewLexer(tt.input)
		tokens := lexer.Tokenize()
		if tokens[0].Type != tt.typ {
			t.Errorf("input %q: expected type %s, got %s", tt.input, tt.typ, tokens[0].Type)
		}
		if tokens[0].Value != tt.value {
			t.Errorf("input %q: expected value %q, got %q", tt.input, tt.value, tokens[0].Value)
		}
	}
}

func TestLexer_Comments(t *testing.T) {
	input := `// line comment
/* block
   comment */
module`
	lexer := NewLexer(input)
	tokens := lexer.Tokenize()

	types := make([]TokenType, len(tokens))
	for i, tok := range tokens {
		types[i] = tok.Type
	}

	expected := []TokenType{TokenLineComment, TokenBlockComment, TokenModule, TokenEOF}
	if len(tokens) != len(expected) {
		t.Fatalf("expected %d tokens, got %d: %v", len(expected), len(tokens), types)
	}
	for i, tok := range tokens {
		if tok.Type != expected[i] {
			t.Errorf("token[%d]: expected %s, got %s", i, expected[i], tok.Type)
		}
	}
}

func TestLexer_String(t *testing.T) {
	input := `"hello world"`
	lexer := NewLexer(input)
	tokens := lexer.Tokenize()
	if tokens[0].Type != TokenString {
		t.Errorf("expected String, got %s", tokens[0].Type)
	}
	if tokens[0].Value != "hello world" {
		t.Errorf("expected %q, got %q", "hello world", tokens[0].Value)
	}
}

func TestLexer_Include(t *testing.T) {
	input := `#include "other.jce"`
	lexer := NewLexer(input)
	tokens := lexer.Tokenize()
	if tokens[0].Type != TokenInclude {
		t.Errorf("expected Include, got %s", tokens[0].Type)
	}
	if tokens[0].Value != "other.jce" {
		t.Errorf("expected %q, got %q", "other.jce", tokens[0].Value)
	}
}

func TestLexer_Position(t *testing.T) {
	input := "module Foo\n{\n};"
	lexer := NewLexer(input)
	tokens := lexer.Tokenize()

	// "module" should be at line 0, col 0
	if tokens[0].Pos.Line != 0 || tokens[0].Pos.Column != 0 {
		t.Errorf("module: expected pos 0:0, got %d:%d", tokens[0].Pos.Line, tokens[0].Pos.Column)
	}
	// "Foo" should be at line 0, col 7
	if tokens[1].Pos.Line != 0 || tokens[1].Pos.Column != 7 {
		t.Errorf("Foo: expected pos 0:7, got %d:%d", tokens[1].Pos.Line, tokens[1].Pos.Column)
	}
	// "{" should be at line 1, col 0
	if tokens[2].Pos.Line != 1 || tokens[2].Pos.Column != 0 {
		t.Errorf("{: expected pos 1:0, got %d:%d", tokens[2].Pos.Line, tokens[2].Pos.Column)
	}
}
