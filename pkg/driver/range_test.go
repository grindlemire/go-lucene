package driver

import (
	"reflect"
	"strings"
	"testing"

	"github.com/grindlemire/go-lucene/pkg/lucene/expr"
)

// TestRenderRangeEnds checks that every driver compares each end of a range by
// that end's own bracket, with the bounds in the SQL and as parameters.
func TestRenderRangeEnds(t *testing.T) {
	tcs := map[string]struct {
		in     *expr.Expression
		sql    string
		param  string
		params []any
	}{
		"number_both":  {expr.RangBounds("a", 1, 5, true, true), `"a" >= 1 AND "a" <= 5`, `"a" >= ? AND "a" <= ?`, []any{1, 5}},
		"number_none":  {expr.RangBounds("a", 1, 5, false, false), `"a" > 1 AND "a" < 5`, `"a" > ? AND "a" < ?`, []any{1, 5}},
		"number_min":   {expr.RangBounds("a", 1, 5, true, false), `"a" >= 1 AND "a" < 5`, `"a" >= ? AND "a" < ?`, []any{1, 5}},
		"number_max":   {expr.RangBounds("a", 1, 5, false, true), `"a" > 1 AND "a" <= 5`, `"a" > ? AND "a" <= ?`, []any{1, 5}},
		"text_both":    {expr.RangBounds("a", "b", "d", true, true), `"a" BETWEEN 'b' AND 'd'`, `"a" BETWEEN ? AND ?`, []any{"b", "d"}},
		"text_none":    {expr.RangBounds("a", "b", "d", false, false), `"a" > 'b' AND "a" < 'd'`, `"a" > ? AND "a" < ?`, []any{"b", "d"}},
		"text_min":     {expr.RangBounds("a", "b", "d", true, false), `"a" >= 'b' AND "a" < 'd'`, `"a" >= ? AND "a" < ?`, []any{"b", "d"}},
		"text_max":     {expr.RangBounds("a", "b", "d", false, true), `"a" > 'b' AND "a" <= 'd'`, `"a" > ? AND "a" <= ?`, []any{"b", "d"}},
		"open_max_min": {expr.RangBounds("a", 1, "*", true, false), `"a" >= 1`, `"a" >= ?`, []any{1}},
		"open_max_max": {expr.RangBounds("a", 1, "*", false, true), `"a" > 1`, `"a" > ?`, []any{1}},
		"open_min_min": {expr.RangBounds("a", "*", 5, true, false), `"a" < 5`, `"a" < ?`, []any{5}},
		"open_min_max": {expr.RangBounds("a", "*", 5, false, true), `"a" <= 5`, `"a" <= ?`, []any{5}},
		"open_both":    {expr.RangBounds("a", "*", "*", true, false), `1=1`, `1=1`, nil},
	}

	for name, tc := range tcs {
		for driverName, d := range allDrivers {
			t.Run(name+"/"+driverName, func(t *testing.T) {
				wantSQL, wantParam := tc.sql, tc.param
				switch driverName {
				case "mysql":
					wantSQL = strings.ReplaceAll(wantSQL, `"`, "`")
					wantParam = strings.ReplaceAll(wantParam, `"`, "`")
				case "postgres":
					wantParam = strings.Replace(wantParam, "?", "$1", 1)
					wantParam = strings.Replace(wantParam, "?", "$2", 1)
				}

				sql, err := d.Render(tc.in)
				if err != nil || sql != wantSQL {
					t.Errorf("Render: got %s, %v; want %s", sql, err, wantSQL)
				}
				sql, params, err := d.RenderParam(tc.in)
				if err != nil || sql != wantParam {
					t.Errorf("RenderParam: got %s, %v; want %s", sql, err, wantParam)
				}
				if !reflect.DeepEqual(params, tc.params) {
					t.Errorf("RenderParam params: got %#v, want %#v", params, tc.params)
				}
			})
		}
	}
}
