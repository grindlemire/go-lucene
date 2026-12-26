package lucene

import (
	"reflect"
	"testing"

	"github.com/grindlemire/go-lucene/pkg/lucene/expr"
)

// Each bracket of a range sets its own end. A range with two different
// brackets used to be read as exclusive at both ends, so a:[1 TO 5} left out
// the value 1.
func TestParseRangeBrackets(t *testing.T) {
	tcs := map[string]struct {
		input string
		want  *expr.Expression
		sql   string
	}{
		"both_inclusive": {`a:[1 TO 5]`, expr.Rang("a", 1, 5, true), `"a" >= 1 AND "a" <= 5`},
		"both_exclusive": {`a:{1 TO 5}`, expr.Rang("a", 1, 5, false), `"a" > 1 AND "a" < 5`},
		"min_inclusive":  {`a:[1 TO 5}`, expr.RangBounds("a", 1, 5, true, false), `"a" >= 1 AND "a" < 5`},
		"max_inclusive":  {`a:{1 TO 5]`, expr.RangBounds("a", 1, 5, false, true), `"a" > 1 AND "a" <= 5`},
		"dates": {
			`a:[2024-01-01 TO 2025-01-01}`,
			expr.RangBounds("a", "2024-01-01", "2025-01-01", true, false),
			`"a" >= '2024-01-01' AND "a" < '2025-01-01'`,
		},
		"open_max":      {`a:[1 TO *}`, expr.RangBounds("a", 1, "*", true, false), `"a" >= 1`},
		"open_min":      {`a:{* TO 5]`, expr.RangBounds("a", "*", 5, false, true), `"a" <= 5`},
		"default_field": {`[1 TO 5}`, expr.RangBounds("d", 1, 5, true, false), `"d" >= 1 AND "d" < 5`},
		"negated":       {`-a:{1 TO 5]`, expr.MUSTNOT(expr.RangBounds("a", 1, 5, false, true)), `NOT("a" > 1 AND "a" <= 5)`},
		"field_group": {
			`a:([1 TO 5} OR {7 TO 9])`,
			expr.OR(expr.RangBounds("a", 1, 5, true, false), expr.RangBounds("a", 7, 9, false, true)),
			`("a" >= 1 AND "a" < 5) OR ("a" > 7 AND "a" <= 9)`,
		},
	}

	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			got, err := Parse(tc.input, WithDefaultField("d"))
			if err != nil {
				t.Fatalf("parse %q: %v", tc.input, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Parse(%q):\n    got  %#v\n    want %#v", tc.input, got, tc.want)
			}

			again, err := Parse(got.String(), WithDefaultField("d"))
			if err != nil || !reflect.DeepEqual(got, again) {
				t.Errorf("String() of %q is %q, which does not parse back to the same expression: %v", tc.input, got, err)
			}

			sql, err := ToPostgres(tc.input, WithDefaultField("d"))
			if err != nil || sql != tc.sql {
				t.Errorf("ToPostgres(%q): got %s, %v; want %s", tc.input, sql, err, tc.sql)
			}
		})
	}
}
