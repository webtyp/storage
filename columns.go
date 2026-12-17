package storage

import "webtyp.com/model"

// Columns is the column names of schema, in its order: what a read names so it comes back in the order Pointers
// scans.
//
//	q := storage.Query{Action: storage.ActionReadAll, Table: m.ModelName(), Columns: storage.Columns(m.Schema())}
func Columns(schema []model.Field) []string {
	out := make([]string, len(schema))
	for i, f := range schema {
		out[i] = f.Name
	}
	return out
}
