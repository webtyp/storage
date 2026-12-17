package tests

import (
	"testing"

	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/storage"
)

func TestConditions(t *testing.T) {
	cases := []struct {
		name     string
		cond     storage.Condition
		field    string
		operator string
		value    any
		logic    string
	}{
		{"Eq", storage.Eq("foo", "bar"), "foo", "=", "bar", "AND"},
		{"Neq", storage.Neq("foo", "bar"), "foo", "!=", "bar", "AND"},
		{"Gt", storage.Gt("foo", 123), "foo", ">", 123, "AND"},
		{"Gte", storage.Gte("foo", 123), "foo", ">=", 123, "AND"},
		{"Lt", storage.Lt("foo", 123), "foo", "<", 123, "AND"},
		{"Lte", storage.Lte("foo", 123), "foo", "<=", 123, "AND"},
		{"Like", storage.Like("foo", "%bar"), "foo", "LIKE", "%bar", "AND"},
		{"In", storage.In("foo", "bar"), "foo", "IN", "bar", "AND"},
		{"IsNotNull", storage.IsNotNull("foo"), "foo", "IS NOT NULL", nil, "AND"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.cond.Field() != tc.field {
				t.Errorf("expected Field %q, got %q", tc.field, tc.cond.Field())
			}
			if tc.cond.Operator() != tc.operator {
				t.Errorf("expected Operator %q, got %q", tc.operator, tc.cond.Operator())
			}
			if tc.cond.Value() != tc.value {
				t.Errorf("expected Value %v, got %v", tc.value, tc.cond.Value())
			}
			if tc.cond.Logic() != tc.logic {
				t.Errorf("expected Logic %q, got %q", tc.logic, tc.cond.Logic())
			}
		})
	}

	t.Run("Or", func(t *testing.T) {
		c := storage.Or(storage.Eq("foo", "bar"))
		if c.Field() != "foo" || c.Operator() != "=" || c.Value() != "bar" || c.Logic() != "OR" {
			t.Errorf("Or wrapper behaved incorrectly: %+v", c)
		}
	})
}

func TestOrder(t *testing.T) {
	asc := storage.Asc("foo")
	if asc.Column() != "foo" || asc.Dir() != "ASC" {
		t.Errorf("Asc failed: %+v", asc)
	}

	desc := storage.Desc("bar")
	if desc.Column() != "bar" || desc.Dir() != "DESC" {
		t.Errorf("Desc failed: %+v", desc)
	}
}

func TestScanAny(t *testing.T) {
	t.Run("string", func(t *testing.T) {
		var s string
		if err := storage.ScanAny("hello", &s); err != nil {
			t.Fatal(err)
		}
		if s != "hello" {
			t.Errorf("expected hello, got %q", s)
		}
	})

	t.Run("int from float64", func(t *testing.T) {
		var i int
		if err := storage.ScanAny(float64(42), &i); err != nil {
			t.Fatal(err)
		}
		if i != 42 {
			t.Errorf("expected 42, got %d", i)
		}
	})

	t.Run("int from int64", func(t *testing.T) {
		var i int
		if err := storage.ScanAny(int64(42), &i); err != nil {
			t.Fatal(err)
		}
		if i != 42 {
			t.Errorf("expected 42, got %d", i)
		}
	})

	t.Run("int64 from float64", func(t *testing.T) {
		var i int64
		if err := storage.ScanAny(float64(42), &i); err != nil {
			t.Fatal(err)
		}
		if i != 42 {
			t.Errorf("expected 42, got %d", i)
		}
	})

	t.Run("int64 from int64", func(t *testing.T) {
		var i int64
		if err := storage.ScanAny(int64(42), &i); err != nil {
			t.Fatal(err)
		}
		if i != 42 {
			t.Errorf("expected 42, got %d", i)
		}
	})

	t.Run("float64", func(t *testing.T) {
		var f float64
		if err := storage.ScanAny(1.23, &f); err != nil {
			t.Fatal(err)
		}
		if f != 1.23 {
			t.Errorf("expected 1.23, got %f", f)
		}
	})

	t.Run("bool", func(t *testing.T) {
		var b bool
		if err := storage.ScanAny(true, &b); err != nil {
			t.Fatal(err)
		}
		if !b {
			t.Errorf("expected true, got false")
		}
	})

	t.Run("bytes from bytes", func(t *testing.T) {
		var b []byte
		if err := storage.ScanAny([]byte("hello"), &b); err != nil {
			t.Fatal(err)
		}
		if string(b) != "hello" {
			t.Errorf("expected hello, got %s", b)
		}
	})

	t.Run("bytes from string", func(t *testing.T) {
		var b []byte
		if err := storage.ScanAny("hello", &b); err != nil {
			t.Fatal(err)
		}
		if string(b) != "hello" {
			t.Errorf("expected hello, got %s", b)
		}
	})

	t.Run("any", func(t *testing.T) {
		var v any
		if err := storage.ScanAny("hello", &v); err != nil {
			t.Fatal(err)
		}
		if v != "hello" {
			t.Errorf("expected hello, got %v", v)
		}
	})

	t.Run("unsupported dest", func(t *testing.T) {
		var x complex128
		err := storage.ScanAny("hello", &x)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestErrors(t *testing.T) {
	if !storage.IsNoRows(storage.ErrNoRows) {
		t.Error("IsNoRows(ErrNoRows) should be true")
	}
	if storage.IsNoRows(nil) {
		t.Error("IsNoRows(nil) should be false")
	}
	if storage.IsNoRows(fmt.Err("otro")) {
		t.Error("IsNoRows(fmt.Err(\"otro\")) should be false")
	}
	if storage.ErrNoRows.Error() != "no rows" {
		t.Errorf("ErrNoRows string mismatch: got %q", storage.ErrNoRows.Error())
	}
	if !storage.IsReadWithoutColumns(storage.ErrReadWithoutColumns) {
		t.Error("IsReadWithoutColumns(ErrReadWithoutColumns) should be true")
	}
	if storage.IsReadWithoutColumns(nil) || storage.IsReadWithoutColumns(fmt.Err("otro")) {
		t.Error("IsReadWithoutColumns should be false for nil and other errors")
	}
}

func TestColumns_FollowSchemaOrder(t *testing.T) {
	schema := []model.Field{
		{Name: "id"},
		{Name: "name"},
		{Name: "qty"},
	}
	cols := storage.Columns(schema)
	want := []string{"id", "name", "qty"}
	if len(cols) != len(want) {
		t.Fatalf("len(Columns) = %d, want %d", len(cols), len(want))
	}
	for i := range want {
		if cols[i] != want[i] {
			t.Errorf("Columns[%d] = %q, want %q", i, cols[i], want[i])
		}
	}
}
