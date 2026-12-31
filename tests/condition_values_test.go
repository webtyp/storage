package tests

import (
	"strings"
	"testing"

	"webtyp.com/storage"
)

func TestCheckConditionValues(t *testing.T) {
	type kind string
	refused := map[string]storage.Condition{
		"named string":    storage.Eq("state", kind("open")),
		"named in a list": storage.In("state", []any{kind("open")}),
		"uint64":          storage.Gt("total", uint64(1)),
		"like a number":   storage.ILike("name", 3),
		"in a scalar":     storage.In("id", "a"),
	}
	for name, c := range refused {
		err := storage.CheckConditionValues([]storage.Condition{c})
		if err == nil || !strings.Contains(err.Error(), c.Field()) {
			t.Errorf("%s: want an error naming column %q, got %v", name, c.Field(), err)
		}
	}
	accepted := []storage.Condition{
		storage.Eq("a", nil), storage.Eq("b", int32(1)), storage.Lt("c", float32(2)),
		storage.In("d", []any{uint8(1), "x"}), storage.In("e", []string{"x"}), storage.IsNotNull("f"),
		storage.Like("g", "x%"), storage.Neq("h", []byte("x")),
	}
	if err := storage.CheckConditionValues(accepted); err != nil {
		t.Errorf("basic types must pass: %v", err)
	}
	if v := accepted[1].Value(); v != int64(1) {
		t.Errorf("a small integer must reach the backend as int64, got %T", v)
	}
}
