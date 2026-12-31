package mem

import (
	"sync"

	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// New returns a functional in-memory storage.Conn. It interprets the structured storage.Query
// (Create/ReadOne/ReadAll/Update/Delete + Conditions/OrderBy/Limit/Offset). It is THE double a
// leaf module uses to test round-trips without importing a real driver, and it proves
// storage/conformance exactly like the real backends do.
func New() storage.Conn {
	return &engine{mu: &sync.Mutex{}}
}

// dbCell is one column/value pair. Rows and tables are plain slices scanned linearly — no Go
// map anywhere: TinyGo's map runtime is heavy and bloats the wasm binary, prohibited across
// webtyp (see AGENTS.md). Table/row counts here are tiny (test fixtures), so a linear scan
// costs nothing in practice.
type dbCell struct {
	col string
	val any
}

// dbRow is an ordered set of cells. A dbRow value shares its backing array with whatever it
// was copied from, so rows handed back by match() alias the stored data: set() mutates them
// in place, giving Update/Delete the same "reference into storage" behavior a
// map[string]any used to give for free.
type dbRow []dbCell

func (r dbRow) get(col string) (any, bool) {
	for _, c := range r {
		if c.col == col {
			return c.val, true
		}
	}
	return nil, false
}

// set overwrites an existing column in place. Callers only ever set columns that Create
// already wrote, so every call takes the "found" branch — there is no append fallback.
// with returns the row with col set to val, appending the cell when the row lacks that column.
func (r dbRow) with(col string, val any) dbRow {
	for i := range r {
		if r[i].col == col {
			r[i].val = val
			return r
		}
	}
	return append(r, dbCell{col: col, val: val})
}

// dbTable is one named table's rows.
type dbTable struct {
	name string
	rows []dbRow
}

// engine is safe for concurrent use: mu guards tables. A Plan carries the query it runs
// (see memPlan), so Compile and Exec calls from different goroutines never mix up.
type engine struct {
	mu     *sync.Mutex
	tables []dbTable
}

// memPlan is what mem's Compile puts in Plan.Args: the whole query and its model. Exec, Query
// and QueryRow run exactly the plan they are handed — never "whatever was compiled last",
// which silently ran the wrong statement whenever a caller compiled a second query before
// executing the first (a decorator reading the rows a write is about to touch did exactly that).
type memPlan struct {
	q storage.Query
	m model.Model
}

// memError is the concrete type of this package's errors (no errors package: TinyGo).
type memError string

func (e memError) Error() string { return string(e) }

// errForeignPlan is returned when Exec/Query/QueryRow receive arguments that did not come from
// this engine's Compile.
const errForeignPlan memError = "mem: plan was not produced by mem's Compile"

func planFrom(args []any) (*memPlan, error) {
	if len(args) == 1 {
		if p, ok := args[0].(*memPlan); ok {
			return p, nil
		}
	}
	return nil, errForeignPlan
}

func (e *engine) tableIndex(name string) int {
	for i := range e.tables {
		if e.tables[i].name == name {
			return i
		}
	}
	return -1
}

func (e *engine) Compile(q storage.Query, m model.Model) (storage.Plan, error) {
	if (q.Action == storage.ActionReadOne || q.Action == storage.ActionReadAll) && len(q.Columns) == 0 && len(q.Aggregates) == 0 {
		return storage.Plan{}, storage.ErrReadWithoutColumns
	}
	if err := storage.CheckConditionValues(q.Conditions); err != nil {
		return storage.Plan{}, err
	}
	return storage.Plan{Mode: q.Action, Query: "mem", Args: []any{&memPlan{q: q, m: m}}}, nil
}

func (e *engine) Close() error { return nil }

func (e *engine) BeginTx() (storage.TxBoundExecutor, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return &txEngine{
		engine:   e,
		snapshot: cloneTables(e.tables),
	}, nil
}

type txEngine struct {
	*engine
	snapshot []dbTable
}

func (tx *txEngine) Commit() error {
	tx.snapshot = nil
	return nil
}

func (tx *txEngine) Rollback() error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.snapshot != nil {
		tx.tables = tx.snapshot
		tx.snapshot = nil
	}
	return nil
}

func cloneTables(tables []dbTable) []dbTable {
	if tables == nil {
		return nil
	}
	out := make([]dbTable, len(tables))
	for i, t := range tables {
		out[i].name = t.name
		out[i].rows = make([]dbRow, len(t.rows))
		for j, r := range t.rows {
			out[i].rows[j] = make(dbRow, len(r))
			copy(out[i].rows[j], r)
		}
	}
	return out
}

func (e *engine) Exec(query string, args ...any) (storage.Result, error) {
	p, err := planFrom(args)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	q := p.q
	var affected int64
	switch q.Action {
	case storage.ActionCreate:
		idx := e.tableIndex(q.Table)
		if idx == -1 {
			// Auto-vivifies the table on first insert. This is why the mem Factory in
			// storage/conformance needs no DDL — it just returns mem.New().
			e.tables = append(e.tables, dbTable{name: q.Table})
			idx = len(e.tables) - 1
		} else if p.m != nil {
			schema := p.m.Schema()
			for _, row := range e.tables[idx].rows {
				pkMatches := true
				hasPK := false
				for i, col := range q.Columns {
					if isPKColumn(schema, col) {
						hasPK = true
						val, ok := row.get(col)
						if !ok || val != q.Values[i] {
							pkMatches = false
							break
						}
					}
				}
				if hasPK && pkMatches {
					return nil, storage.Duplicate(fmt.Err("storage/mem: duplicate key"))
				}
			}
			for i, col := range q.Columns {
				if !isUniqueColumn(schema, col) {
					continue
				}
				for _, row := range e.tables[idx].rows {
					if val, ok := row.get(col); ok && val == q.Values[i] {
						return nil, storage.Duplicate(fmt.Err("storage/mem: duplicate value in", col))
					}
				}
			}
		}
		newRow := make(dbRow, 0, len(q.Columns))
		for i, col := range q.Columns {
			if i < len(q.Values) {
				newRow = append(newRow, dbCell{col: col, val: q.Values[i]})
			}
		}
		e.tables[idx].rows = append(e.tables[idx].rows, newRow)
		affected = 1
	case storage.ActionUpdate:
		// The PK is skipped by NAME, never by position. This used to index the
		// schema with the column's own index, on the assumption that a consumer
		// always builds q.Columns from the whole schema in order. A partial
		// UPDATE breaks that assumption outright: orm.UpdateFields writes one
		// column, so q.Columns[0] is whatever field the caller named while
		// schema[0] is still the PK — and every write was skipped as if it were
		// the primary key. Silently: the statement reported success and changed
		// nothing.
		//
		// Rows are written back by index: a column the INSERT left out (orm.Create omits a zero
		// OmitEmpty field) is appended to the row, which a copy of the row header could never do.
		schema := p.m.Schema()
		idx := e.tableIndex(q.Table)
		if idx == -1 {
			return storage.Affected(0), nil
		}
		rows := e.tables[idx].rows
		for r := range rows {
			if !matchRow(rows[r], q.Conditions) {
				continue
			}
			affected++
			for i, col := range q.Columns {
				if i >= len(q.Values) {
					continue
				}
				if isPKColumn(schema, col) {
					continue // do not overwrite PK on update
				}
				rows[r] = rows[r].with(col, q.Values[i])
			}
		}
	case storage.ActionDelete:
		idx := e.tableIndex(q.Table)
		if idx == -1 {
			return storage.Affected(0), nil
		}
		kept := e.tables[idx].rows[:0:0]
		for _, row := range e.tables[idx].rows {
			if !matchRow(row, q.Conditions) {
				kept = append(kept, row)
			}
		}
		affected = int64(len(e.tables[idx].rows) - len(kept))
		e.tables[idx].rows = kept
	}
	return storage.Affected(affected), nil
}

// isUniqueColumn reports whether col is declared unique in schema (a linear scan, no map: see isPKColumn).
func isUniqueColumn(schema model.Fields, col string) bool {
	for _, f := range schema {
		if f.Name == col {
			return f.IsUnique()
		}
	}
	return false
}

// isPKColumn reports whether col names the primary key of schema. A linear
// scan over a handful of fields, and no map: this package compiles wherever the
// storage layer does, and a map would buy nothing over a scan this short.
func isPKColumn(schema model.Fields, col string) bool {
	for _, f := range schema {
		if f.Name == col {
			return f.IsPK()
		}
	}
	return false
}

func (e *engine) QueryRow(query string, args ...any) storage.Scanner {
	p, err := planFrom(args)
	if err != nil {
		return &memScanner{err: err}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	q := p.q
	matched := e.match(q.Table, q.Conditions)
	var cols []string
	if len(q.Aggregates) > 0 {
		matched, cols = applyAggregates(matched, q)
	} else {
		cols = readColumns(q, p.m)
	}
	rows := applyOffsetLimit(applyOrder(matched, q.OrderBy), q.Offset, 1)
	if len(rows) == 0 {
		return &memScanner{err: storage.ErrNoRows}
	}
	return &memScanner{row: copyRow(rows[0]), columns: cols}
}

func (e *engine) Query(query string, args ...any) (storage.Rows, error) {
	p, err := planFrom(args)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	q := p.q
	matched := e.match(q.Table, q.Conditions)
	var cols []string
	if len(q.Aggregates) > 0 {
		matched, cols = applyAggregates(matched, q)
	} else {
		cols = readColumns(q, p.m)
	}
	rows := applyOffsetLimit(applyOrder(matched, q.OrderBy), q.Offset, q.Limit)
	out := make([]dbRow, len(rows))
	for i, r := range rows {
		out[i] = copyRow(r) // the caller scans after the lock is released
	}
	return &memRows{rows: out, columns: cols, idx: -1}, nil
}

// copyRow detaches a row from storage so a later Update cannot change what a caller is scanning.
func copyRow(r dbRow) dbRow {
	c := make(dbRow, len(r))
	copy(c, r)
	return c
}

func (e *engine) match(table string, conds []storage.Condition) []dbRow {
	idx := e.tableIndex(table)
	if idx == -1 {
		return nil
	}
	var out []dbRow
	for _, row := range e.tables[idx].rows {
		if matchRow(row, conds) {
			out = append(out, row)
		}
	}
	return out
}

// matchRow evaluates conds left-to-right; the first Logic() is ignored (mirrors real adapters).
func matchRow(row dbRow, conds []storage.Condition) bool {
	if len(conds) == 0 {
		return true
	}
	res := evalCond(row, conds[0])
	for _, c := range conds[1:] {
		if c.Logic() == "OR" {
			res = res || evalCond(row, c)
		} else {
			res = res && evalCond(row, c)
		}
	}
	return res
}

func evalCond(row dbRow, c storage.Condition) bool {
	v, ok := row.get(c.Field())
	switch c.Operator() {
	case "IS NOT NULL":
		return ok && v != nil
	case "IN":
		return inSlice(v, c.Value())
	case "LIKE":
		return likeMatch(toStr(v), toStr(c.Value()))
	case "ILIKE":
		return likeMatch(toStr(v), toStr(c.Value()))
	case "=":
		return equalAny(v, c.Value())
	case "!=":
		return !equalAny(v, c.Value())
	case ">":
		return compareAny(v, c.Value()) > 0
	case ">=":
		return compareAny(v, c.Value()) >= 0
	case "<":
		return compareAny(v, c.Value()) < 0
	case "<=":
		return compareAny(v, c.Value()) <= 0
	}
	// Unreachable: storage.Condition is sealed (operator is only ever set by the constructors
	// above, all of which are handled), but Go can't prove a string switch exhaustive.
	return false
}

func inSlice(v any, listVal any) bool {
	if listVal == nil {
		return false
	}
	switch l := listVal.(type) {
	case []any:
		for _, it := range l {
			if equalAny(v, it) {
				return true
			}
		}
	case []string:
		vs := toStr(v)
		for _, it := range l {
			if vs == it {
				return true
			}
		}
	case []int:
		for _, it := range l {
			if equalAny(v, it) {
				return true
			}
		}
	case []int64:
		for _, it := range l {
			if equalAny(v, it) {
				return true
			}
		}
	case []float64:
		for _, it := range l {
			if equalAny(v, it) {
				return true
			}
		}
	}
	return false
}

func applyOrder(rows []dbRow, orders []storage.Order) []dbRow {
	for oi := len(orders) - 1; oi >= 0; oi-- { // stable, last key least significant
		col, desc := orders[oi].Column(), orders[oi].Dir() == "DESC"
		for i := 1; i < len(rows); i++ {
			for j := i; j > 0; j-- {
				lv, _ := rows[j-1].get(col)
				rv, _ := rows[j].get(col)
				cmp := compareAny(lv, rv)
				if desc {
					cmp = -cmp
				}
				if cmp <= 0 {
					break
				}
				rows[j-1], rows[j] = rows[j], rows[j-1]
			}
		}
	}
	return rows
}

func applyOffsetLimit(rows []dbRow, offset, limit int) []dbRow {
	if offset > 0 {
		if offset >= len(rows) {
			return nil
		}
		rows = rows[offset:]
	}
	if limit > 0 && limit < len(rows) {
		rows = rows[:limit]
	}
	return rows
}

type memScanner struct {
	row     dbRow
	columns []string
	err     error
}

func (s *memScanner) Scan(dest ...any) error {
	if s.err != nil {
		return s.err
	}
	return scanInto(s.row, s.columns, dest)
}

type memRows struct {
	rows    []dbRow
	columns []string
	idx     int
}

func (r *memRows) Next() bool                 { r.idx++; return r.idx < len(r.rows) }
func (r *memRows) Scan(dest ...any) error     { return scanInto(r.rows[r.idx], r.columns, dest) }
func (r *memRows) Columns() ([]string, error) { return r.columns, nil }
func (r *memRows) Close() error               { return nil }
func (r *memRows) Err() error                 { return nil }

// readColumns is what a read returns, in order: the columns the query names, or the model's schema when it names none.
func readColumns(q storage.Query, m model.Model) []string {
	if len(q.Columns) > 0 {
		return q.Columns
	}
	schema := m.Schema()
	cols := make([]string, len(schema))
	for i, f := range schema {
		cols[i] = f.Name
	}
	return cols
}

func scanInto(row dbRow, columns []string, dest []any) error {
	for i, col := range columns {
		if i >= len(dest) {
			break
		}
		v, _ := row.get(col)
		if err := storage.ScanAny(v, dest[i]); err != nil {
			return err
		}
	}
	return nil
}

func toStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Convert(x).String()
	}
}

// toInt reports v as an int64 when it is an integer. Integers are compared as integers, never
// through float64: a float64 holds 53 bits of mantissa, so above 2^53 (every unix-ns timestamp)
// distinct integers round to the same float and Lt/Eq/In answer wrongly.
func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	}
	return 0, false
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

func equalAny(a, b any) bool {
	if as, ok := a.(string); ok {
		return as == toStr(b)
	}
	if ab, ok := a.(bool); ok {
		bb, _ := b.(bool)
		return ab == bb
	}
	if ai, aok := toInt(a); aok {
		if bi, bok := toInt(b); bok {
			return ai == bi
		}
	}
	if af, aok := toFloat(a); aok {
		if bf, bok := toFloat(b); bok {
			return af == bf
		}
	}
	return false
}

func compareAny(a, b any) int {
	if ai, aok := toInt(a); aok {
		if bi, bok := toInt(b); bok {
			switch {
			case ai < bi:
				return -1
			case ai > bi:
				return 1
			default:
				return 0
			}
		}
	}
	if af, aok := toFloat(a); aok {
		if bf, bok := toFloat(b); bok {
			switch {
			case af < bf:
				return -1
			case af > bf:
				return 1
			default:
				return 0
			}
		}
	}
	sa, sb := toStr(a), toStr(b)
	switch {
	case sa < sb:
		return -1
	case sa > sb:
		return 1
	default:
		return 0
	}
}

// likeMatch supports SQL LIKE with '%' wildcards.
func likeMatch(s, pattern string) bool {
	s = fmt.ToLower(s)
	pattern = fmt.ToLower(pattern)
	if findHelper(pattern, "%") == -1 {
		return s == pattern
	}
	if pattern == "%" {
		return true
	}

	var segments []string
	var current []byte
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '%' {
			if len(current) > 0 {
				segments = append(segments, string(current))
				current = nil
			}
		} else {
			current = append(current, pattern[i])
		}
	}
	if len(current) > 0 {
		segments = append(segments, string(current))
	}

	hasPrefix := pattern[0] != '%'
	hasSuffix := pattern[len(pattern)-1] != '%'

	if len(segments) == 0 {
		return true
	}

	str := s
	for i, seg := range segments {
		if i == 0 && hasPrefix {
			if !hasPrefixHelper(str, seg) {
				return false
			}
			str = str[len(seg):]
			continue
		}
		if i == len(segments)-1 && hasSuffix {
			return hasSuffixHelper(str, seg)
		}
		idx := findHelper(str, seg)
		if idx == -1 {
			return false
		}
		str = str[idx+len(seg):]
	}
	return true
}

func hasPrefixHelper(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	return s[:len(prefix)] == prefix
}

func hasSuffixHelper(s, suffix string) bool {
	if len(s) < len(suffix) {
		return false
	}
	return s[len(s)-len(suffix):] == suffix
}

func findHelper(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

var (
	_ storage.Executor        = (*engine)(nil)
	_ storage.Compiler        = (*engine)(nil)
	_ storage.Conn            = (*engine)(nil)
	_ storage.TxExecutor      = (*engine)(nil)
	_ storage.TxBoundExecutor = (*txEngine)(nil)
	_ storage.Scanner         = (*memScanner)(nil)
	_ storage.Rows            = (*memRows)(nil)
)

// applyAggregates computes COUNT(*) and SUM(col) grouped by q.GroupBy without using maps (TinyGo WASM-safe).
func applyAggregates(rows []dbRow, q storage.Query) ([]dbRow, []string) {
	cols := make([]string, 0, len(q.Columns)+len(q.Aggregates))
	cols = append(cols, q.Columns...)
	aggCols := make([]string, len(q.Aggregates))
	for i := range q.Aggregates {
		name := fmt.Sprintf("__agg_%d", i)
		aggCols[i] = name
		cols = append(cols, name)
	}
	if len(q.GroupBy) == 0 {
		out := make(dbRow, 0, len(cols))
		for i, a := range q.Aggregates {
			out = append(out, dbCell{col: aggCols[i], val: evalAggregate(rows, a)})
		}
		return []dbRow{out}, cols
	}
	type group struct {
		keys []any
		rows []dbRow
	}
	var groups []group
	for _, r := range rows {
		keys := make([]any, len(q.GroupBy))
		for i, col := range q.GroupBy {
			v, _ := r.get(col)
			keys[i] = v
		}
		found := -1
		for gi := range groups {
			same := true
			for ki := range keys {
				if !equalAny(groups[gi].keys[ki], keys[ki]) {
					same = false
					break
				}
			}
			if same {
				found = gi
				break
			}
		}
		if found == -1 {
			groups = append(groups, group{keys: keys, rows: []dbRow{r}})
		} else {
			groups[found].rows = append(groups[found].rows, r)
		}
	}
	result := make([]dbRow, 0, len(groups))
	for _, g := range groups {
		row := make(dbRow, 0, len(cols))
		for _, col := range q.Columns {
			v, _ := g.rows[0].get(col)
			row = append(row, dbCell{col: col, val: v})
		}
		for i, a := range q.Aggregates {
			row = append(row, dbCell{col: aggCols[i], val: evalAggregate(g.rows, a)})
		}
		result = append(result, row)
	}
	return result, cols
}

func evalAggregate(rows []dbRow, a storage.Aggregate) any {
	switch a.Op() {
	case storage.AggCount:
		return int64(len(rows))
	case storage.AggSum:
		var total float64
		for _, r := range rows {
			v, ok := r.get(a.Column())
			if !ok {
				continue
			}
			if f, ok := toFloat(v); ok {
				total += f
			}
		}
		return total
	}
	return int64(0)
}
