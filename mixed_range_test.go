package lucene

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/grindlemire/go-lucene/pkg/lucene/expr"
)

// A range can have one inclusive and one exclusive end. It used to be read
// as exclusive at both ends, so a:[1 TO 5} left out the value 1.
func TestMixedBracketRanges(t *testing.T) {
	tcs := map[string]struct {
		input  string
		str    string
		sql    string
		params []any
	}{
		"inclusive_min": {
			`a:[1 TO 5}`, `a:[1 TO 5}`,
			`"a" >= 1 AND "a" < 5`, []any{1, 5},
		},
		"inclusive_max": {
			`a:{1 TO 5]`, `a:{1 TO 5]`,
			`"a" > 1 AND "a" <= 5`, []any{1, 5},
		},
		"both_inclusive": {
			`a:[1 TO 5]`, `a:[1 TO 5]`,
			`"a" >= 1 AND "a" <= 5`, []any{1, 5},
		},
		"both_exclusive": {
			`a:{1 TO 5}`, `a:{1 TO 5}`,
			`"a" > 1 AND "a" < 5`, []any{1, 5},
		},
		"string_inclusive_min": {
			`a:[b TO d}`, `a:[b TO d}`,
			`"a" >= 'b' AND "a" < 'd'`, []any{"b", "d"},
		},
		"string_inclusive_max": {
			`a:{b TO d]`, `a:{b TO d]`,
			`"a" > 'b' AND "a" <= 'd'`, []any{"b", "d"},
		},
		"open_max_inclusive_min": {
			`a:[1 TO *}`, `a:[1 TO *}`,
			`"a" >= 1`, []any{1},
		},
		"open_max_exclusive_min": {
			`a:{1 TO *]`, `a:{1 TO *]`,
			`"a" > 1`, []any{1},
		},
		"open_min_inclusive_max": {
			`a:{* TO 5]`, `a:{* TO 5]`,
			`"a" <= 5`, []any{5},
		},
		"open_min_exclusive_max": {
			`a:[* TO 5}`, `a:[* TO 5}`,
			`"a" < 5`, []any{5},
		},
	}

	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			e, err := Parse(tc.input)
			if err != nil {
				t.Fatalf("parse %q: %v", tc.input, err)
			}
			if got := e.String(); got != tc.str {
				t.Errorf("String() of %q: got %s, want %s", tc.input, got, tc.str)
			}

			again, err := Parse(e.String())
			if err != nil || !reflect.DeepEqual(e, again) {
				t.Errorf("String() of %q does not parse back to the same expression: %v", tc.input, err)
			}

			sql, err := ToPostgres(tc.input)
			if err != nil || sql != tc.sql {
				t.Errorf("ToPostgres(%q): got %q, %v; want %q", tc.input, sql, err, tc.sql)
			}

			_, params, err := ToParameterizedPostgres(tc.input)
			if err != nil || !reflect.DeepEqual(params, tc.params) {
				t.Errorf("ToParameterizedPostgres(%q) params: got %#v, %v; want %#v", tc.input, params, err, tc.params)
			}

			// the JSON form keeps which end is inclusive
			b, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			var back expr.Expression
			if err := json.Unmarshal(b, &back); err != nil {
				t.Fatal(err)
			}
			if got := back.String(); got != tc.str {
				t.Errorf("after a JSON round trip of %q: got %s, want %s", tc.input, got, tc.str)
			}
		})
	}
}
