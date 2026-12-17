package storage

// FastQueryTableMeasurer is an optional capability of a Conn: the database measures its tables
// (how many rows each has, which values they hold) so it can choose the fast way to look rows up.
//
// A table filled inside a transaction still looks empty to the database, which then picks a slow
// index and a lookup by key can take milliseconds instead of microseconds. Measuring in the middle
// of the transaction fixes it. Postgres and SQLite run ANALYZE. A Conn that does not need it
// simply does not implement it (type-assert it).
//
//	if m, ok := conn.(storage.FastQueryTableMeasurer); ok {
//		err = m.MeasureTablesForFastQueries()
//	}
type FastQueryTableMeasurer interface {
	MeasureTablesForFastQueries() error
}
