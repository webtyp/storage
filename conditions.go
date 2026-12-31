package storage

import "webtyp.com/time"

// Condition represents a filter for a query. Sealed value type constructed via helper functions.
type Condition struct {
	field    string
	operator string
	value    any
	logic    string
}

func (c Condition) Field() string    { return c.field }
func (c Condition) Operator() string { return c.operator }
func (c Condition) Value() any       { return c.value }
func (c Condition) Logic() string    { return c.logic }

// Eq creates a condition for checking equality.
func Eq(field string, value any) Condition {
	return Condition{field: field, operator: "=", value: columnValue(value), logic: "AND"}
}

// Neq creates a condition for checking inequality.
func Neq(field string, value any) Condition {
	return Condition{field: field, operator: "!=", value: columnValue(value), logic: "AND"}
}

// Gt creates a condition for checking if a value is greater than another.
func Gt(field string, value any) Condition {
	return Condition{field: field, operator: ">", value: columnValue(value), logic: "AND"}
}

// Gte creates a condition for checking if a value is greater than or equal to another.
func Gte(field string, value any) Condition {
	return Condition{field: field, operator: ">=", value: columnValue(value), logic: "AND"}
}

// Lt creates a condition for checking if a value is less than another.
func Lt(field string, value any) Condition {
	return Condition{field: field, operator: "<", value: columnValue(value), logic: "AND"}
}

// Lte creates a condition for checking if a value is less than or equal to another.
func Lte(field string, value any) Condition {
	return Condition{field: field, operator: "<=", value: columnValue(value), logic: "AND"}
}

// Like creates a condition for checking if a value matches a pattern.
func Like(field string, value any) Condition {
	return Condition{field: field, operator: "LIKE", value: value, logic: "AND"}
}

// ILike creates a condition that matches a pattern ignoring upper and lower case ("%an%" finds "Ana" and "ana"). Every
// backend honours it (the conformance suite checks it); Like does not promise that.
//
//	storage.ILike("name", "%"+text+"%")
func ILike(field string, value any) Condition {
	return Condition{field: field, operator: "ILIKE", value: value, logic: "AND"}
}

// In creates a condition for checking if a value is in a list of values.
func In(field string, value any) Condition {
	return Condition{field: field, operator: "IN", value: value, logic: "AND"}
}

// Or creates a condition with OR logic (wraps an existing condition).
func Or(c Condition) Condition {
	c.logic = "OR"
	return c
}

// IsNotNull creates a condition for checking if a value is not null.
func IsNotNull(field string) Condition {
	return Condition{field: field, operator: "IS NOT NULL", logic: "AND"}
}

// columnValue turns an instant or a duration into the int64 its column holds. Backends compare basic types only: given
// a time.Nano, the browser database and mem matched no row, without an error (outbox never pruned, 2026-12-31).
func columnValue(value any) any {
	switch v := value.(type) {
	case time.Nano:
		return int64(v)
	case time.Unix:
		return int64(v)
	case time.Duration:
		return int64(v)
	}
	return value
}
