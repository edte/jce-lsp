package protocol

import (
	"testing"
)

func TestCompletionContext_TopLevel(t *testing.T) {
	content := ""
	ctx := detectCompletionContext(content, 0, 0)
	if ctx != contextTopLevel {
		t.Errorf("expected contextTopLevel, got %d", ctx)
	}
}

func TestCompletionContext_Module(t *testing.T) {
	content := "module M\n{\n\n};"
	ctx := detectCompletionContext(content, 2, 0)
	if ctx != contextModule {
		t.Errorf("expected contextModule, got %d", ctx)
	}
}

func TestCompletionContext_Struct(t *testing.T) {
	content := "module M\n{\n    struct S\n    {\n        \n    };\n};"
	ctx := detectCompletionContext(content, 4, 8)
	if ctx != contextStruct {
		t.Errorf("expected contextStruct, got %d", ctx)
	}
}

func TestCompletionContext_Enum(t *testing.T) {
	content := "module M\n{\n    enum E\n    {\n        \n    };\n};"
	ctx := detectCompletionContext(content, 4, 8)
	if ctx != contextEnum {
		t.Errorf("expected contextEnum, got %d", ctx)
	}
}

func TestCompletionContext_Interface(t *testing.T) {
	content := "module M\n{\n    interface I\n    {\n        \n    };\n};"
	ctx := detectCompletionContext(content, 4, 8)
	if ctx != contextInterface {
		t.Errorf("expected contextInterface, got %d", ctx)
	}
}

func TestTopLevelCompletions(t *testing.T) {
	items := topLevelCompletions("")
	if len(items) != 2 {
		t.Fatalf("expected 2 top-level completions, got %d", len(items))
	}
	labels := make(map[string]bool)
	for _, item := range items {
		labels[item.Label] = true
	}
	if !labels["module"] {
		t.Error("missing 'module' completion")
	}
	if !labels["#include"] {
		t.Error("missing '#include' completion")
	}
}

func TestModuleBodyCompletions(t *testing.T) {
	items := moduleBodyCompletions("")
	labels := make(map[string]bool)
	for _, item := range items {
		labels[item.Label] = true
	}
	for _, expected := range []string{"struct", "enum", "interface", "const"} {
		if !labels[expected] {
			t.Errorf("missing '%s' completion", expected)
		}
	}
}

func TestCompletionContext_PrefixFilter(t *testing.T) {
	items := topLevelCompletions("mod")
	if len(items) != 1 {
		t.Fatalf("expected 1 filtered completion, got %d", len(items))
	}
	if items[0].Label != "module" {
		t.Errorf("expected 'module', got '%s'", items[0].Label)
	}
}
