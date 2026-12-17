package tests

import (
	"testing"

	"webtyp.com/model"
	"webtyp.com/storage"
	"webtyp.com/storage/conformance"
	"webtyp.com/storage/mem"
)

// ExtraDummy is a helper model for testing mem extras.
type ExtraDummy struct {
	Id     string
	Name   string
	Qty    int64
	Active bool
}

var ExtraDummyModel = model.Definition{
	Name: "extra_dummy",
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
		{Name: "name", Type: model.Text()},
		{Name: "qty", Type: model.Int()},
		{Name: "active", Type: model.Bool()},
	},
}

func (m *ExtraDummy) ModelName() string                { return ExtraDummyModel.Name }
func (m *ExtraDummy) Schema() []model.Field            { return ExtraDummyModel.Fields }
func (m *ExtraDummy) Pointers() []any                  { return []any{&m.Id, &m.Name, &m.Qty, &m.Active} }
func (m *ExtraDummy) IsNil() bool                      { return m == nil }
func (m *ExtraDummy) EncodeFields(w model.FieldWriter) {}
func (m *ExtraDummy) DecodeFields(r model.FieldReader) {}

var _ model.Model = (*ExtraDummy)(nil)

func TestMemExtra(t *testing.T) {
	t.Run("BeginTx, Commit, Rollback, Close", func(t *testing.T) {
		conn := mem.New()
		tx, err := conn.(storage.TxExecutor).BeginTx()
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Create Duplicate PK returns error", func(t *testing.T) {
		conn := mem.New()
		d1 := &ExtraDummy{Id: "pk1", Name: "first"}
		q1 := storage.Query{
			Action: storage.ActionCreate, Table: d1.ModelName(),
			Columns: []string{"id", "name"}, Values: []any{"pk1", "first"},
		}
		p1, err := conn.Compile(q1, d1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(p1.Query, p1.Args...); err != nil {
			t.Fatalf("first insert failed: %v", err)
		}
		d2 := &ExtraDummy{Id: "pk1", Name: "second"}
		q2 := storage.Query{
			Action: storage.ActionCreate, Table: d2.ModelName(),
			Columns: []string{"id", "name"}, Values: []any{"pk1", "second"},
		}
		p2, err := conn.Compile(q2, d2)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(p2.Query, p2.Args...); err == nil {
			t.Fatal("expected duplicate primary key error, got nil")
		}
	})

	t.Run("Update/Delete on table not exist", func(t *testing.T) {
		conn := mem.New()
		qUpdate := storage.Query{
			Action: storage.ActionUpdate,
			Table:  "not_exist",
		}
		plan, _ := conn.Compile(qUpdate, &ExtraDummy{})
		if _, err := conn.Exec(plan.Query, plan.Args...); err != nil {
			t.Fatal(err)
		}

		qDelete := storage.Query{
			Action: storage.ActionDelete,
			Table:  "not_exist",
		}
		pland, _ := conn.Compile(qDelete, &ExtraDummy{})
		if _, err := conn.Exec(pland.Query, pland.Args...); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Query Columns()", func(t *testing.T) {
		conn := mem.New()
		q := storage.Query{Action: storage.ActionReadAll, Table: "extra_dummy", Columns: storage.Columns(ExtraDummyModel.Fields)}
		plan, _ := conn.Compile(q, &ExtraDummy{})
		rows, err := conn.Query(plan.Query, plan.Args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		if len(cols) != 4 || cols[0] != "id" || cols[1] != "name" {
			t.Errorf("Columns mismatch: %v", cols)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("likeMatch wildcards", func(t *testing.T) {
		conn := mem.New()
		seed := []ExtraDummy{
			{Id: "1", Name: "abc"},
			{Id: "2", Name: "abcdef"},
			{Id: "3", Name: "a%b"},
		}
		for _, item := range seed {
			q := storage.Query{
				Action:  storage.ActionCreate,
				Table:   item.ModelName(),
				Columns: []string{"id", "name", "qty", "active"},
				Values:  []any{item.Id, item.Name, item.Qty, item.Active},
			}
			plan, _ := conn.Compile(q, &item)
			conn.Exec(plan.Query, plan.Args...)
		}

		cases := []struct {
			pattern string
			wantIds []string
		}{
			{"abc", []string{"1"}},
			{"%", []string{"1", "2", "3"}},
			{"abc%", []string{"1", "2"}},
			{"%def", []string{"2"}},
			{"%bcd%", []string{"2"}},
			{"ab%de%", []string{"2"}},
			{"a%b", []string{"3"}},
			{"ab%de%xy", nil},          // suffix mismatch
			{"xy%de%gh", nil},          // prefix mismatch
			{"ab%xy%ef", nil},          // findHelper mismatch
			{"abcdef%", []string{"2"}}, // matches ID 2, triggers len(s) < len(prefix) on ID 1
			{"%abcdefg", nil},          // hasSuffixHelper len check (len(s) < len(suffix))
			{"ab%%cd", nil},            // findHelper with empty sub
		}

		for _, tc := range cases {
			q := storage.Query{
				Action:     storage.ActionReadAll,
				Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
				Conditions: []storage.Condition{storage.Like("name", tc.pattern)},
			}
			plan, _ := conn.Compile(q, &ExtraDummy{})
			rows, err := conn.Query(plan.Query, plan.Args...)
			if err != nil {
				t.Fatalf("pattern %q error: %v", tc.pattern, err)
			}
			var gotIds []string
			for rows.Next() {
				var got ExtraDummy
				rows.Scan(got.Pointers()...)
				gotIds = append(gotIds, got.Id)
			}
			rows.Close()

			if len(gotIds) != len(tc.wantIds) {
				t.Errorf("pattern %q: expected %v, got %v", tc.pattern, tc.wantIds, gotIds)
			}
		}
	})

	t.Run("equalAny toStr toFloat compareAny", func(t *testing.T) {
		conn := mem.New()
		seed := []ExtraDummy{
			{Id: "1", Name: "val1", Qty: 10, Active: true},
			{Id: "2", Name: "val2", Qty: 20, Active: false},
		}
		for _, item := range seed {
			q := storage.Query{
				Action:  storage.ActionCreate,
				Table:   item.ModelName(),
				Columns: []string{"id", "name", "qty", "active"},
				Values:  []any{item.Id, item.Name, item.Qty, item.Active},
			}
			plan, _ := conn.Compile(q, &item)
			conn.Exec(plan.Query, plan.Args...)
		}

		// Gt with float64
		q := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Gt("qty", float64(15.5))},
		}
		plan, _ := conn.Compile(q, &ExtraDummy{})
		rows, err := conn.Query(plan.Query, plan.Args...)
		if err != nil {
			t.Fatal(err)
		}
		var got []ExtraDummy
		for rows.Next() {
			var d ExtraDummy
			rows.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows.Close()
		if len(got) != 1 || got[0].Id != "2" {
			t.Errorf("expected only Id 2, got %+v", got)
		}

		// Gt with float32
		q2 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Gt("qty", float32(15.5))},
		}
		plan2, _ := conn.Compile(q2, &ExtraDummy{})
		rows2, _ := conn.Query(plan2.Query, plan2.Args...)
		got = nil
		for rows2.Next() {
			var d ExtraDummy
			rows2.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows2.Close()
		if len(got) != 1 || got[0].Id != "2" {
			t.Errorf("expected only Id 2, got %+v", got)
		}

		// Gt with int32
		q3 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Gt("qty", int32(15))},
		}
		plan3, _ := conn.Compile(q3, &ExtraDummy{})
		rows3, _ := conn.Query(plan3.Query, plan3.Args...)
		got = nil
		for rows3.Next() {
			var d ExtraDummy
			rows3.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows3.Close()
		if len(got) != 1 || got[0].Id != "2" {
			t.Errorf("expected only Id 2, got %+v", got)
		}

		// Eq with []byte (testing toStr []byte branch)
		q4 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Eq("name", []byte("val1"))},
		}
		plan4, _ := conn.Compile(q4, &ExtraDummy{})
		rows4, _ := conn.Query(plan4.Query, plan4.Args...)
		got = nil
		for rows4.Next() {
			var d ExtraDummy
			rows4.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows4.Close()
		if len(got) != 1 || got[0].Id != "1" {
			t.Errorf("expected only Id 1, got %+v", got)
		}

		// Gt with strings (testing compareAny with string)
		q5 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Gt("name", "val1")},
		}
		plan5, _ := conn.Compile(q5, &ExtraDummy{})
		rows5, _ := conn.Query(plan5.Query, plan5.Args...)
		got = nil
		for rows5.Next() {
			var d ExtraDummy
			rows5.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows5.Close()
		if len(got) != 1 || got[0].Id != "2" {
			t.Errorf("expected only Id 2, got %+v", got)
		}

		// equalAny fallback check comparing qty (int64 -> float) against a boolean (non-float)
		q6 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Eq("qty", true)},
		}
		plan6, _ := conn.Compile(q6, &ExtraDummy{})
		rows6, _ := conn.Query(plan6.Query, plan6.Args...)
		got = nil
		for rows6.Next() {
			var d ExtraDummy
			rows6.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows6.Close()
		if len(got) != 0 {
			t.Errorf("expected 0 matches, got %+v", got)
		}

		// Gt with non-float fallback toStr default (comparing string "name" against "int" qty value 15)
		q7 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Gt("name", int(15))},
		}
		plan7, _ := conn.Compile(q7, &ExtraDummy{})
		rows7, _ := conn.Query(plan7.Query, plan7.Args...)
		got = nil
		for rows7.Next() {
			var d ExtraDummy
			rows7.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows7.Close()
		if len(got) != 2 {
			t.Errorf("expected both matches (since 'val1' > '15'), got %+v", got)
		}

		// Gt with equal float (comparing 'qty' against exactly 10, hits default: return 0 in float comparison inside compareAny)
		q8 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Gt("qty", 10)},
		}
		plan8, _ := conn.Compile(q8, &ExtraDummy{})
		rows8, _ := conn.Query(plan8.Query, plan8.Args...)
		got = nil
		for rows8.Next() {
			var d ExtraDummy
			rows8.Scan(d.Pointers()...)
			got = append(got, d)
		}
		rows8.Close()
		if len(got) != 1 || got[0].Id != "2" {
			t.Errorf("expected only ID 2 matching, got %+v", got)
		}
	})

	t.Run("inSlice types", func(t *testing.T) {
		conn := mem.New()
		seed := []ExtraDummy{
			{Id: "1", Name: "a", Qty: 10},
			{Id: "2", Name: "b", Qty: 20},
		}
		for _, item := range seed {
			q := storage.Query{
				Action:  storage.ActionCreate,
				Table:   item.ModelName(),
				Columns: []string{"id", "name", "qty", "active"},
				Values:  []any{item.Id, item.Name, item.Qty, item.Active},
			}
			plan, _ := conn.Compile(q, &item)
			conn.Exec(plan.Query, plan.Args...)
		}

		cases := []struct {
			cond storage.Condition
			want []string
		}{
			{storage.In("id", []string{"1", "3"}), []string{"1"}},
			{storage.In("qty", []int{10, 30}), []string{"1"}},
			{storage.In("qty", []int64{20}), []string{"2"}},
			{storage.In("name", []any{"b", "c"}), []string{"2"}},
		}

		for i, tc := range cases {
			q := storage.Query{
				Action:     storage.ActionReadAll,
				Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
				Conditions: []storage.Condition{tc.cond},
			}
			plan, _ := conn.Compile(q, &ExtraDummy{})
			rows, _ := conn.Query(plan.Query, plan.Args...)
			var got []string
			for rows.Next() {
				var d ExtraDummy
				rows.Scan(d.Pointers()...)
				got = append(got, d.Id)
			}
			rows.Close()
			if len(got) != len(tc.want) || (len(got) > 0 && got[0] != tc.want[0]) {
				t.Errorf("case %d: expected %v, got %v", i, tc.want, got)
			}
		}
	})

	t.Run("applyOffsetLimit edge cases", func(t *testing.T) {
		conn := mem.New()
		seed := []ExtraDummy{
			{Id: "1", Name: "a"},
			{Id: "2", Name: "b"},
		}
		for _, item := range seed {
			q := storage.Query{
				Action:  storage.ActionCreate,
				Table:   item.ModelName(),
				Columns: []string{"id", "name", "qty", "active"},
				Values:  []any{item.Id, item.Name, item.Qty, item.Active},
			}
			plan, _ := conn.Compile(q, &item)
			conn.Exec(plan.Query, plan.Args...)
		}

		q := storage.Query{
			Action: storage.ActionReadAll,
			Table:  "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Offset: 5,
			Limit:  1,
		}
		plan, _ := conn.Compile(q, &ExtraDummy{})
		rows, err := conn.Query(plan.Query, plan.Args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		if rows.Next() {
			t.Error("expected no rows since offset is larger than row count")
		}
	})

	t.Run("Scan with short dest or unsupported type", func(t *testing.T) {
		conn := mem.New()
		item := ExtraDummy{Id: "1", Name: "dummy_name"}
		q := storage.Query{
			Action:  storage.ActionCreate,
			Table:   item.ModelName(),
			Columns: []string{"id", "name", "qty", "active"},
			Values:  []any{item.Id, item.Name, item.Qty, item.Active},
		}
		plan, _ := conn.Compile(q, &item)
		conn.Exec(plan.Query, plan.Args...)

		qr := storage.Query{Action: storage.ActionReadOne, Table: "extra_dummy", Columns: storage.Columns(ExtraDummyModel.Fields)}
		planr, _ := conn.Compile(qr, &ExtraDummy{})
		scanner := conn.QueryRow(planr.Query, planr.Args...)

		var id string
		if err := scanner.Scan(&id); err != nil {
			t.Fatal(err)
		}
		if id != "1" {
			t.Errorf("expected 1, got %s", id)
		}

		// scan unsupported type
		var unsupported complex128
		scanner2 := conn.QueryRow(planr.Query, planr.Args...)
		err := scanner2.Scan(&unsupported)
		if err == nil {
			t.Fatal("expected unsupported type error, got nil")
		}
	})

	t.Run("scan missing column in row gets ignored/nil", func(t *testing.T) {
		conn := mem.New()
		// we insert a row that doesn't define 'qty' or 'active', only 'id' and 'name'.
		item := ExtraDummy{Id: "1", Name: "dummy_name"}
		q := storage.Query{
			Action:  storage.ActionCreate,
			Table:   item.ModelName(),
			Columns: []string{"id", "name"},
			Values:  []any{item.Id, item.Name},
		}
		plan, _ := conn.Compile(q, &item)
		conn.Exec(plan.Query, plan.Args...)

		qr := storage.Query{Action: storage.ActionReadOne, Table: "extra_dummy", Columns: storage.Columns(ExtraDummyModel.Fields)}
		planr, _ := conn.Compile(qr, &ExtraDummy{})
		scanner := conn.QueryRow(planr.Query, planr.Args...)

		var gotId string
		var gotName string
		var gotQty int64 = 999
		var gotActive = true

		if err := scanner.Scan(&gotId, &gotName, &gotQty, &gotActive); err != nil {
			t.Fatal(err)
		}
		if gotId != "1" || gotName != "dummy_name" {
			t.Errorf("expected 1 and dummy_name, got %s and %s", gotId, gotName)
		}
		if gotQty != 0 {
			t.Errorf("expected gotQty to be zero (NULL scans as zero), got %d", gotQty)
		}
		if gotActive {
			t.Errorf("expected gotActive to be false (NULL scans as zero), got true")
		}
	})

	t.Run("IsNotNull condition", func(t *testing.T) {
		conn := mem.New()
		seed := []ExtraDummy{
			{Id: "1", Name: "a"},
			{Id: "2", Name: ""},
		}
		for _, item := range seed {
			q := storage.Query{
				Action:  storage.ActionCreate,
				Table:   item.ModelName(),
				Columns: []string{"id", "name", "qty", "active"},
				Values:  []any{item.Id, item.Name, item.Qty, item.Active},
			}
			plan, _ := conn.Compile(q, &item)
			conn.Exec(plan.Query, plan.Args...)
		}

		q := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.IsNotNull("id")},
		}
		plan, _ := conn.Compile(q, &ExtraDummy{})
		rows, err := conn.Query(plan.Query, plan.Args...)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for rows.Next() {
			var d ExtraDummy
			rows.Scan(d.Pointers()...)
			got = append(got, d.Id)
		}
		rows.Close()
		if len(got) != 2 {
			t.Errorf("expected both rows (id is always set), got %+v", got)
		}
	})

	t.Run("inSlice nil listVal and non-numeric field against int lists", func(t *testing.T) {
		conn := mem.New()
		item := ExtraDummy{Id: "1", Name: "a", Qty: 10}
		q := storage.Query{
			Action:  storage.ActionCreate,
			Table:   item.ModelName(),
			Columns: []string{"id", "name", "qty", "active"},
			Values:  []any{item.Id, item.Name, item.Qty, item.Active},
		}
		plan, _ := conn.Compile(q, &item)
		conn.Exec(plan.Query, plan.Args...)

		cases := []struct {
			name string
			cond storage.Condition
		}{
			{"nil listVal", storage.In("id", nil)},
			{"[]int against non-numeric field", storage.In("name", []int{1, 2})},
			{"[]int64 against non-numeric field", storage.In("name", []int64{1, 2})},
		}
		for _, tc := range cases {
			q := storage.Query{
				Action:     storage.ActionReadAll,
				Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
				Conditions: []storage.Condition{tc.cond},
			}
			plan, _ := conn.Compile(q, &ExtraDummy{})
			rows, _ := conn.Query(plan.Query, plan.Args...)
			var got int
			for rows.Next() {
				var d ExtraDummy
				rows.Scan(d.Pointers()...)
				got++
			}
			rows.Close()
			if got != 0 {
				t.Errorf("%s: expected no matches, got %d", tc.name, got)
			}
		}
	})

	t.Run("compareAny orders strings ascending", func(t *testing.T) {
		conn := mem.New()
		seed := []ExtraDummy{
			{Id: "1", Name: "alpha"},
			{Id: "2", Name: "beta"},
		}
		for _, item := range seed {
			q := storage.Query{
				Action:  storage.ActionCreate,
				Table:   item.ModelName(),
				Columns: []string{"id", "name", "qty", "active"},
				Values:  []any{item.Id, item.Name, item.Qty, item.Active},
			}
			plan, _ := conn.Compile(q, &item)
			conn.Exec(plan.Query, plan.Args...)
		}

		q := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Lt("name", "beta")},
		}
		plan, _ := conn.Compile(q, &ExtraDummy{})
		rows, _ := conn.Query(plan.Query, plan.Args...)
		var got []string
		for rows.Next() {
			var d ExtraDummy
			rows.Scan(d.Pointers()...)
			got = append(got, d.Id)
		}
		rows.Close()
		if len(got) != 1 || got[0] != "1" {
			t.Errorf("expected only Id 1 ('alpha' < 'beta'), got %+v", got)
		}
	})

	t.Run("likeMatch pattern of only wildcards", func(t *testing.T) {
		conn := mem.New()
		item := ExtraDummy{Id: "1", Name: "anything"}
		q := storage.Query{
			Action:  storage.ActionCreate,
			Table:   item.ModelName(),
			Columns: []string{"id", "name", "qty", "active"},
			Values:  []any{item.Id, item.Name, item.Qty, item.Active},
		}
		plan, _ := conn.Compile(q, &item)
		conn.Exec(plan.Query, plan.Args...)

		q2 := storage.Query{
			Action:     storage.ActionReadAll,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Like("name", "%%")},
		}
		plan2, _ := conn.Compile(q2, &ExtraDummy{})
		rows, _ := conn.Query(plan2.Query, plan2.Args...)
		var got int
		for rows.Next() {
			var d ExtraDummy
			rows.Scan(d.Pointers()...)
			got++
		}
		rows.Close()
		if got != 1 {
			t.Errorf("expected '%%%%' to match everything, got %d rows", got)
		}
	})

	t.Run("Scanner error return", func(t *testing.T) {
		conn := mem.New()
		qr := storage.Query{
			Action:     storage.ActionReadOne,
			Table:      "extra_dummy",
				Columns:    storage.Columns(ExtraDummyModel.Fields),
			Conditions: []storage.Condition{storage.Eq("id", "nonexistent")},
		}
		plan, _ := conn.Compile(qr, &ExtraDummy{})
		scanner := conn.QueryRow(plan.Query, plan.Args...)

		var id string
		err := scanner.Scan(&id)
		if err == nil || !storage.IsNoRows(err) {
			t.Errorf("expected storage.ErrNoRows, got %v", err)
		}
	})
}

func TestScanAny_BlobFromString(t *testing.T) {
	var b []byte
	if err := storage.ScanAny("hello world", &b); err != nil {
		t.Fatalf("ScanAny string to *[]byte: %v", err)
	}
	if string(b) != "hello world" {
		t.Errorf("got %q, want %q", string(b), "hello world")
	}
}

func TestScanAny_NilBlob(t *testing.T) {
	var b = []byte("sentinel")
	if err := storage.ScanAny(nil, &b); err != nil {
		t.Fatalf("ScanAny nil to *[]byte: %v", err)
	}
	if b != nil {
		t.Errorf("got %v, want nil", b)
	}
}

func TestMem_RollbackDiscards(t *testing.T) {
	conn := mem.New()
	txExec := conn.(storage.TxExecutor)

	e1 := &conformance.Embedding{Id: "e1", Vec: []byte{0x01, 0x02}}
	q1 := storage.Query{
		Action:  storage.ActionCreate,
		Table:   e1.ModelName(),
		Columns: []string{"id", "vec"},
		Values:  []any{e1.Id, e1.Vec},
	}
	plan1, _ := conn.Compile(q1, e1)
	if _, err := conn.Exec(plan1.Query, plan1.Args...); err != nil {
		t.Fatalf("Exec initial create: %v", err)
	}

	tx, err := txExec.BeginTx()
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}

	e2 := &conformance.Embedding{Id: "e2", Vec: []byte{0x03, 0x04}}
	q2 := storage.Query{
		Action:  storage.ActionCreate,
		Table:   e2.ModelName(),
		Columns: []string{"id", "vec"},
		Values:  []any{e2.Id, e2.Vec},
	}
	plan2, _ := conn.Compile(q2, e2)
	if _, err := tx.Exec(plan2.Query, plan2.Args...); err != nil {
		t.Fatalf("tx.Exec create e2: %v", err)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}

	qr := storage.Query{Action: storage.ActionReadAll, Table: e1.ModelName(), Columns: storage.Columns(e1.Schema())}
	planr, _ := conn.Compile(qr, &conformance.Embedding{})
	rows, err := conn.Query(planr.Query, planr.Args...)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var got conformance.Embedding
		rows.Scan(got.Pointers()...)
		ids = append(ids, got.Id)
	}

	if len(ids) != 1 || ids[0] != "e1" {
		t.Errorf("expected only e1 after rollback, got %v", ids)
	}
}

// Integers above 2^53 (every unix-nanosecond timestamp) must compare exactly. Comparing them
// through float64 rounds t-100 and t to the same value, so Lt/Eq/In give wrong answers.
func TestMem_LargeIntegersCompareExactly(t *testing.T) {
	const t0 = int64(1791785330439800619) // a unix-ns instant in 2026
	conn := mem.New()
	for _, d := range []*ExtraDummy{{Id: "before", Qty: t0 - 100}, {Id: "at", Qty: t0}, {Id: "after", Qty: t0 + 100}} {
		q := storage.Query{Action: storage.ActionCreate, Table: d.ModelName(), Columns: []string{"id", "name", "qty", "active"}, Values: []any{d.Id, d.Name, d.Qty, d.Active}}
		plan, _ := conn.Compile(q, d)
		if _, err := conn.Exec(plan.Query, plan.Args...); err != nil {
			t.Fatalf("create %s: %v", d.Id, err)
		}
	}
	ids := func(cond storage.Condition) string {
		q := storage.Query{Action: storage.ActionReadAll, Table: ExtraDummyModel.Name, Columns: []string{"id", "name", "qty", "active"}, Conditions: []storage.Condition{cond}, OrderBy: []storage.Order{storage.Asc("qty")}}
		plan, _ := conn.Compile(q, &ExtraDummy{})
		rows, err := conn.Query(plan.Query, plan.Args...)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		defer rows.Close()
		got := ""
		for rows.Next() {
			var d ExtraDummy
			rows.Scan(d.Pointers()...)
			got += d.Id + " "
		}
		return got
	}
	for _, c := range []struct {
		name string
		cond storage.Condition
		want string
	}{
		{"Lt", storage.Lt("qty", t0), "before "},
		{"Lte", storage.Lte("qty", t0), "before at "},
		{"Gt", storage.Gt("qty", t0), "after "},
		{"Eq", storage.Eq("qty", t0), "at "},
		{"Neq", storage.Neq("qty", t0), "before after "},
		{"In", storage.In("qty", []int64{t0}), "at "},
	} {
		if got := ids(c.cond); got != c.want {
			t.Errorf("%s(qty, t0) = %q, want %q", c.name, got, c.want)
		}
	}
}

// A column left out of the INSERT (orm.Create omits a zero OmitEmpty field) must still be written
// by a later UPDATE. The row used to keep only the columns it was inserted with, and the UPDATE of
// any other column reported success and changed nothing.
func TestMem_UpdateWritesColumnAbsentFromInsert(t *testing.T) {
	conn := mem.New()
	d := &ExtraDummy{Id: "pk1", Name: "first"}
	qc := storage.Query{
		Action: storage.ActionCreate, Table: d.ModelName(),
		Columns: []string{"id", "name"}, Values: []any{"pk1", "first"},
	}
	pc, _ := conn.Compile(qc, d)
	if _, err := conn.Exec(pc.Query, pc.Args...); err != nil {
		t.Fatalf("insert: %v", err)
	}

	qu := storage.Query{
		Action: storage.ActionUpdate, Table: d.ModelName(),
		Columns:    []string{"id", "name", "qty", "active"},
		Values:     []any{"pk1", "second", int64(7), true},
		Conditions: []storage.Condition{storage.Eq("id", "pk1")},
	}
	pu, err := conn.Compile(qu, d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(pu.Query, pu.Args...); err != nil {
		t.Fatalf("update: %v", err)
	}

	qr := storage.Query{Action: storage.ActionReadAll, Table: d.ModelName(), Columns: storage.Columns(d.Schema())}
	pr, _ := conn.Compile(qr, &ExtraDummy{})
	rows, err := conn.Query(pr.Query, pr.Args...)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	var got ExtraDummy
	if !rows.Next() {
		t.Fatal("row not found")
	}
	if err := rows.Scan(got.Pointers()...); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if got.Name != "second" || got.Qty != 7 || !got.Active {
		t.Fatalf("after update = %+v, want name second, qty 7, active true", got)
	}
}

func TestILike_ConditionShape(t *testing.T) {
	c := storage.ILike("name", "%an%")
	if c.Operator() != "ILIKE" || c.Field() != "name" || c.Logic() != "AND" {
		t.Fatalf("unexpected condition %+v", c)
	}
}
