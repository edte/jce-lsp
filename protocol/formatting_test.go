package protocol

import (
	"strings"
	"testing"

	"github.com/edte/jce-lsp/parser"
)

func TestFormatting_Basic(t *testing.T) {
	input := `module Foo{
struct Bar{
0 require string name;
1 optional int age;
2 optional vector<string> tags;
};
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	// Check basic structure
	if !strings.Contains(result, "module Foo\n{") {
		t.Error("expected module Foo with { on new line")
	}
	if !strings.Contains(result, "    struct Bar\n    {") {
		t.Error("expected indented struct Bar with { on new line")
	}
	if !strings.Contains(result, "        0") {
		t.Error("expected double-indented fields")
	}
	if !strings.Contains(result, "    };") {
		t.Error("expected indented closing };")
	}
}

func TestFormatting_EnumAlignment(t *testing.T) {
	input := `module M {
enum Color {
RED = 0,
GREEN = 1,
BLUE = 2
};
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	// Check = signs are aligned
	lines := strings.Split(result, "\n")
	var eqPositions []int
	for _, line := range lines {
		idx := strings.Index(line, "= ")
		if idx > 0 {
			eqPositions = append(eqPositions, idx)
		}
	}
	if len(eqPositions) >= 2 {
		for i := 1; i < len(eqPositions); i++ {
			if eqPositions[i] != eqPositions[0] {
				t.Errorf("= signs not aligned: pos %d vs %d", eqPositions[0], eqPositions[i])
			}
		}
	}
}

func TestFormatting_WithComments(t *testing.T) {
	input := `module M {
// User info
struct User {
0 require string name; // user name
1 optional int age; // user age
};
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	if !strings.Contains(result, "// User info") {
		t.Error("expected struct comment preserved")
	}
	if !strings.Contains(result, "// user name") {
		t.Error("expected field comment preserved")
	}
}

func TestFormatting_Include(t *testing.T) {
	input := `#include "other.jce"

module M {
struct S {
0 require int id;
};
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	if !strings.HasPrefix(result, "#include \"other.jce\"") {
		t.Error("expected include at start")
	}
}

func TestFormatting_Interface(t *testing.T) {
	input := `module M {
interface Svc {
int getUser(long userId, out string name);
void setUser(string name);
};
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	if !strings.Contains(result, "    interface Svc") {
		t.Error("expected indented interface")
	}
	if !strings.Contains(result, "        int getUser(long userId, out string name);") {
		t.Error("expected formatted operation")
	}
}

func TestFormatting_Const(t *testing.T) {
	input := `module M {
const int MAX = 100;
const string VER = "1.0";
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	if !strings.Contains(result, "const int    MAX = 100;") && !strings.Contains(result, "const int MAX = 100;") {
		t.Error("expected formatted const")
	}
}

func TestFormatting_FileLeadingComment(t *testing.T) {
	input := `// Copyright 2024
// This is a test file

module M {
struct S {
0 require int id;
};
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	if !strings.HasPrefix(result, "// Copyright 2024\n// This is a test file\n") {
		t.Error("expected file-level comments preserved at top")
	}
	if !strings.Contains(result, "module M\n{") {
		t.Error("expected module after comments")
	}
}

func TestFormatting_FileCommentWithInclude(t *testing.T) {
	input := `// File header comment

#include "other.jce"

module M {
struct S {
0 require int id;
};
};`

	file, errs := parser.Parse(input)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	result := formatFile(file, input)
	t.Logf("Formatted:\n%s", result)

	if !strings.HasPrefix(result, "// File header comment\n") {
		t.Error("expected file-level comment preserved")
	}
	if !strings.Contains(result, "#include \"other.jce\"") {
		t.Error("expected include after comment")
	}
}
