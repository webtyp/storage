package storage

import (
	"webtyp.com/fmt"
	"webtyp.com/time"
)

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
	return Condition{field: field, operator: "IN", value: columnList(value), logic: "AND"}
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

// columnValue turns a value into the type its column holds: an instant or a duration into int64, and the small
// numeric types into int64 or float64. Backends compare basic types only: given a time.Nano, the browser database and
// mem matched no row, without an error (outbox never pruned, 2026-12-31).
func columnValue(value any) any {
	switch v := value.(type) {
	case time.Nano:
		return int64(v)
	case time.Unix:
		return int64(v)
	case time.Duration:
		return int64(v)
	case int8:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case uint8:
		return int64(v)
	case uint16:
		return int64(v)
	case uint32:
		return int64(v)
	case float32:
		return float64(v)
	}
	return value
}

// columnList applies columnValue to each element of an In list, in a copy.
func columnList(value any) any {
	list, ok := value.([]any)
	if !ok {
		return value
	}
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = columnValue(v)
	}
	return out
}

// CheckConditionValues refuses a value that a Conn comparing rows itself (mem, the browser database) cannot compare.
// Such a Conn calls it in Compile: without it the query answers "no rows", as if nothing matched. SQL drivers
// convert values on their own and do not need it.
//
//	if err := storage.CheckConditionValues(q.Conditions); err != nil {
//		return storage.Plan{}, err
//	}
func CheckConditionValues(conds []Condition) error {
	for _, c := range conds {
		ok := true
		switch c.operator {
		case "IS NOT NULL":
		case "LIKE", "ILIKE":
			_, ok = c.value.(string)
		case "IN":
			switch list := c.value.(type) {
			case nil, []string, []int, []int64, []float64:
			case []any:
				for _, v := range list {
					ok = ok && comparable(v)
				}
			default:
				ok = false
			}
		default:
			ok = comparable(c.value)
		}
		if !ok {
			return fmt.Err("storage: column", c.field, "cannot be filtered with", c.operator, "and a value of this type; convert it to string, int64, float64, bool or []byte")
		}
	}
	return nil
}

func comparable(value any) bool {
	switch value.(type) {
	case nil, string, bool, int, int64, float64, []byte:
		return true
	}
	return false
}
