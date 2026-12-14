package actions

import (
	"testing"

	"github.com/HarshK97/diffmantic/internal/treesitter"
)

func TestEditScriptActionsSlice(t *testing.T) {
	ast, err := treesitter.Parse([]byte("x = 1\n"), "test.py")
	if err != nil {
		t.Fatalf("failed to parse: %v", err)
	}
	node := ast.Children[0]

	es := NewEditScript()
	a := Action{Type: Update, Node: node, Value: "y"}
	es.Add(a)

	acts := es.Actions()
	if len(acts) != 1 {
		t.Fatalf("want 1 action, got %d", len(acts))
	}
	if acts[0].Type != Update || acts[0].Value != "y" {
		t.Error("action fields should be preserved")
	}
}
