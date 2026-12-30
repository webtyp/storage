package storage

// AggregateOp names a supported SQL aggregation function.
type AggregateOp string

const (
	AggCount AggregateOp = "COUNT"
	AggSum   AggregateOp = "SUM"
)

// Aggregate is one computed column in a read query, such as COUNT(*) or SUM(amount).
// Construct values with CountAll or Sum; backends compile them into dialect-specific SQL.
//
// Example: storage.Query{Action: storage.ActionReadAll, Table: "reservation", Columns: []string{"status"}, Aggregates: []storage.Aggregate{storage.CountAll()}, GroupBy: []string{"status"}}
type Aggregate struct {
	op     AggregateOp
	column string
}

// Op returns the aggregation operator (COUNT or SUM).
func (a Aggregate) Op() AggregateOp { return a.op }

// Column returns the target column name, or "" for COUNT(*).
func (a Aggregate) Column() string { return a.column }

// CountAll counts every matched row in each group (COUNT(*)).
func CountAll() Aggregate { return Aggregate{op: AggCount} }

// Sum totals a numeric column in each group (COALESCE(SUM(column), 0)).
func Sum(column string) Aggregate { return Aggregate{op: AggSum, column: column} }
