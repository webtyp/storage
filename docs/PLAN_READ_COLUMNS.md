---
PLAN: "fix: ninguna lectura depende del orden físico de la tabla — toda lectura nombra sus columnas y los adaptadores rechazan la que no (bug-fix-flow §2)"
EXECUTOR: local
REVIEWER: none
---

> Leer AGENTS.md en la raíz de cada repo antes de cambiar algo.
> **Ejecución local:** al pasar la verificación final, marcar el paso 59 `✅ local` en
> `webtyp/docs/EXECUTION_ORDER_MASTER_PLAN.md` (volver a leer el archivo del disco antes de guardarlo) y detenerse.
> Nunca push, tag ni publicar. Respetar el trabajo local de otras olas: nunca `git stash`, `git reset`,
> `git restore` ni `git checkout -- <archivo>`; nunca escribir hashes a mano en `go.mod`/`go.sum`. No preguntar a
> mitad de camino: lo que falle va a «Bloqueos» del master.

# Toda lectura nombra sus columnas

Va **después** del paso 58 (`changelog` ya pasa columnas). Repos, en este orden: `webtyp/storage`, `webtyp/postgres`,
`webtyp/sqlt`, `webtyp/sqlite` (solo `gotest`), `webtyp/orm`, `webtyp/changelog`, `webtyp/vectordb`, el barrido, y
`veltylabs/mjosefa-cms`.

## Tools

```bash
go install webtyp.com/devflow/cmd/gotest@latest
go install webtyp.com/lang/cmd/langc@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```

## Por qué

Medido (pasos 46, 52, 2026-12-15): toda edición de una ficha sincronizada daba 500 —
`sql: Scan error on column index 14, name "doctor_name_snapshot"` — y quedaba en «Sincronizando 1» para siempre.
`changelog` releía la fila con un `storage.Query` sin `Columns`; `postgres/translate.go:97` escribe entonces `SELECT *`
(orden **físico** de la tabla, que cambia cuando una migración borra o agrega columnas) y el código lee con
`Pointers()` (orden del **modelo**). `sqlt/translate.go:233` hace lo mismo, y la conformidad de `storage` lo enseña:
`storage/conformance/conformance.go:83` y `:424` leen sin columnas.

**Hueco (bug-fix-flow §2):** el contrato acepta una lectura sin columnas y cada adaptador la resuelve con `*`.
**Cierre:** todo adaptador rechaza al compilar una lectura sin `Columns`, con un error tipado; la conformidad lo exige
a cada adaptador; una sola función da los nombres de columnas de un modelo. Volver a escribir el defecto falla en
`gotest` del adaptador.

## Etapa 1 — `webtyp/storage`

`errors.go`, con el mismo patrón que `ErrNoRows` (aserción de tipo, sin `errors.Is`, por TinyGo):

```go
// readWithoutColumns is the concrete type of ErrReadWithoutColumns; IsReadWithoutColumns recognises it.
type readWithoutColumns struct{}

func (readWithoutColumns) Error() string {
	return "storage: a read must name its columns: the table's physical order is not the model's"
}

// ErrReadWithoutColumns is what every Conn's Compile returns for an ActionReadOne or ActionReadAll with no Columns:
// a SELECT * comes back in the table's physical order, which a migration changes, while callers scan in the
// model's order. Name them with Columns(m.Schema()).
var ErrReadWithoutColumns error = readWithoutColumns{}

// IsReadWithoutColumns reports whether err is ErrReadWithoutColumns.
func IsReadWithoutColumns(err error) bool {
	_, ok := err.(readWithoutColumns)
	return ok
}
```

Archivo nuevo `columns.go`:

```go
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
```

`mem/mem.go`, `Compile` (l. 105):

```go
func (e *engine) Compile(q storage.Query, m model.Model) (storage.Plan, error) {
	if (q.Action == storage.ActionReadOne || q.Action == storage.ActionReadAll) && len(q.Columns) == 0 {
		return storage.Plan{}, storage.ErrReadWithoutColumns
	}
	return storage.Plan{Mode: q.Action, Query: "mem", Args: []any{&memPlan{q: q, m: m}}}, nil
}
```

`conformance/conformance.go`: `readOne` (l. 82-89), `readAll` (l. ~91) y la lectura de l. 424 agregan
`Columns: storage.Columns(w.Schema())` (en l. 424, `e.Schema()`). Caso nuevo en `Run`, tras
`read_of_chosen_columns_returns_them_in_order` (l. 33):

```go
	t.Run("read_without_columns_is_refused", func(t *testing.T) { readWithoutColumnsIsRefused(t, f) })
```

```go
// readWithoutColumnsIsRefused: a read that names no columns would come back in the table's physical order.
func readWithoutColumnsIsRefused(t *testing.T, f Factory) {
	conn := f.New(t) // el mismo constructor que usan los demás casos del archivo
	w := &Widget{}
	for _, a := range []storage.Action{storage.ActionReadOne, storage.ActionReadAll} {
		_, err := conn.Compile(storage.Query{Action: a, Table: w.ModelName()}, w)
		if !storage.IsReadWithoutColumns(err) {
			t.Fatalf("Compile(%v without Columns) = %v, want ErrReadWithoutColumns", a, err)
		}
	}
}
```

(Si el constructor de la fábrica no se llama `f.New(t)`, usar el mismo que usa `createThenReadOneByPK`.) Prueba de
`Columns` en `tests/`: `TestColumns_FollowSchemaOrder`. Fila en `docs/TESTS.md`. `langc sync .`: 0 sin traducir.
`gotest` verde (`storage/tests/mem_conformance_test.go` corre la conformidad sobre `mem`).

## Etapa 2 — `webtyp/postgres` y `webtyp/sqlt`

`postgres/translate.go:95-100` →

```go
	case storage.ActionReadOne, storage.ActionReadAll:
		if len(q.Columns) == 0 {
			return "", nil, storage.ErrReadWithoutColumns
		}
		sb.Write("SELECT ")
		sb.Write(fmt.Convert(quoteIdentList(q.Columns)).Join(", ").String())
```

`sqlt/translate.go`, `buildSelect` (l. 229-236): tras el chequeo de `q.Table`, `if len(q.Columns) == 0 { return "",
nil, storage.ErrReadWithoutColumns }` y `cols := fmt.Convert(q.Columns).Join(", ").String()` (sin `"*"`). Pruebas de
traducción: una por repo, `TestTranslate_ReadWithoutColumnsIsRefused`. Las pruebas que hoy traducen una lectura sin
columnas (`grep -rn 'SELECT \*' postgres sqlt --include=*_test.go`) pasan a nombrar columnas. `gotest` en `postgres`,
`sqlt` y `sqlite` (`sqlite/tests/sqlite_test.go:752` corre la conformidad).

## Etapa 3 — consumidores: una sola forma de nombrar columnas

- `orm/qb.go:108-111` y `:159-162`, y las lecturas de `orm/db.go` (`grep -n "ActionRead" orm/*.go`): el bucle que
  arma `columns` pasa a `columns := storage.Columns(schema)` (solo donde el bucle copia **todos** los campos; el de
  `db.go:~50`, que salta campos, se queda).
- `changelog`: lo que el paso 58 escribió a mano pasa a `storage.Columns(...)`.
- `vectordb/store.go:104` → `Columns: storage.Columns(ShardModel.Fields)`; `:145` → `storage.Columns(DocModel.Fields)`.
- Barrido: `grep -rn "ActionReadOne\|ActionReadAll" --include=*.go ~/Dev/Project/webtyp ~/Dev/Project/veltylabs | grep -v "_test\|/cdproto/"`;
  cada `storage.Query` de lectura sin `Columns` recibe `storage.Columns(<su modelo>.Schema())`. Al final ese grep no
  deja ninguna lectura sin `Columns` (anotar en el master la lista de archivos tocados).

`gotest` en cada repo tocado.

## Etapa 4 — `mjosefa-cms`

`replace` locales de `storage`, `postgres`, `orm`, `changelog` (y `vectordb`/`sqlt` si los usa). `gotest` (todo ✅
salvo `stories`, como antes). En vivo: repetir el paso 52 (ficha sin conexión → `stop_server` → escribir → 
`start_development`): el indicador queda vacío en menos de 60 s y `db_query` muestra la fila; `app_get_logs` sin
`Scan error`.

## Entrega

| Etapa | Repo | Verificación |
|---|---|---|
| 1 | `storage` | `gotest` verde; conformidad con `read_without_columns_is_refused`; `langc` 0 |
| 2 | `postgres`, `sqlt`, `sqlite` | `gotest` verde; sin `"*"` en `translate.go` (`grep -n '"\*"' postgres/translate.go sqlt/translate.go` → vacío) |
| 3 | `orm`, `changelog`, `vectordb` + barrido | `gotest` verde en cada uno; grep de lecturas sin `Columns` vacío |
| 4 | `mjosefa-cms` | `gotest`; en vivo sincroniza; sin `Scan error` |

Documentación: `storage/README.md` (en «Queries»: una lectura nombra sus columnas, `storage.Columns`) y
`storage/docs/ARCHITECTURE.md` (el contrato de `Compile` incluye el rechazo). Este archivo se borra en la Puerta C.
