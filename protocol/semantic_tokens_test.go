package protocol

import (
	"testing"

	"github.com/edte/jce-lsp/workspace"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

func TestSemanticTokens_Simple(t *testing.T) {
	h := NewHandler()

	content := `module Foo {
	struct Bar {
		0 require string name;
	};
};`

	h.Project.OpenDocument("file:///test.jce", content, 1)

	result, err := h.semanticTokensFull(nil, &protocol.SemanticTokensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: "file:///test.jce"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if result == nil || len(result.Data) == 0 {
		t.Fatal("expected non-empty token data")
	}

	// Verify token data is valid (length must be multiple of 5)
	if len(result.Data)%5 != 0 {
		t.Fatalf("token data length %d is not a multiple of 5", len(result.Data))
	}

	tokenCount := len(result.Data) / 5
	t.Logf("Got %d tokens", tokenCount)

	// Decode and verify tokens
	var absLine, absCol uint32
	for i := 0; i < len(result.Data); i += 5 {
		deltaLine := result.Data[i]
		deltaCol := result.Data[i+1]
		length := result.Data[i+2]
		tokenType := result.Data[i+3]
		// modifiers := result.Data[i+4]

		if deltaLine > 0 {
			absLine += deltaLine
			absCol = deltaCol
		} else {
			absCol += deltaCol
		}

		t.Logf("  Token: line=%d col=%d len=%d type=%d (%s)",
			absLine, absCol, length, tokenType, semanticTokenTypes[tokenType])

		// Sanity: length should not be 0
		if length == 0 {
			t.Errorf("Token at line=%d col=%d has length 0", absLine, absCol)
		}
		// Sanity: tokenType should be in range
		if tokenType >= uint32(len(semanticTokenTypes)) {
			t.Errorf("Token type %d out of range", tokenType)
		}
	}

	// First token should be "module" keyword at 0:0 with length 6
	if result.Data[0] != 0 || result.Data[1] != 0 || result.Data[2] != 6 || result.Data[3] != TokenTypeKeyword {
		t.Errorf("First token: expected module keyword at 0:0 len=6, got deltaLine=%d deltaCol=%d len=%d type=%d",
			result.Data[0], result.Data[1], result.Data[2], result.Data[3])
	}
}

func TestSemanticTokens_AllKeywords(t *testing.T) {
	h := NewHandler()

	content := `module M {
	const int MAX = 100;
	struct S {
		0 require string name;
		1 optional int age;
	};
	enum E {
		A = 0,
		B = 1
	};
	interface I {
		void foo(out string name);
	};
};`

	h.Project.OpenDocument("file:///test.jce", content, 1)

	result, err := h.semanticTokensFull(nil, &protocol.SemanticTokensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: "file:///test.jce"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Data)%5 != 0 {
		t.Fatalf("data length %d not multiple of 5", len(result.Data))
	}

	tokenCount := len(result.Data) / 5
	t.Logf("Got %d tokens for full JCE file", tokenCount)

	// Expect at least: module, M, {, const, int, MAX, =, 100, struct, S, ...
	if tokenCount < 15 {
		t.Errorf("expected at least 15 tokens, got %d", tokenCount)
	}
}

func TestFoldingRange(t *testing.T) {
	h := NewHandler()

	content := `module M {
	struct S {
		0 require string name;
		1 optional int age;
	};
	enum E {
		A = 0,
		B = 1
	};
};`

	h.Project.OpenDocument("file:///test.jce", content, 1)

	result, err := h.foldingRange(nil, &protocol.FoldingRangeParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: "file:///test.jce"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Expect: 1 module + 1 struct + 1 enum = 3 folding ranges
	if len(result) < 3 {
		t.Errorf("expected at least 3 folding ranges, got %d", len(result))
	}

	for i, r := range result {
		t.Logf("  Fold %d: lines %d-%d kind=%v", i, r.StartLine, r.EndLine, safeStr(r.Kind))
		if r.EndLine <= r.StartLine {
			t.Errorf("Fold %d: endLine (%d) should be > startLine (%d)", i, r.EndLine, r.StartLine)
		}
	}
}

// helper for workspace import
var _ = workspace.NewProject

func safeStr(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}
