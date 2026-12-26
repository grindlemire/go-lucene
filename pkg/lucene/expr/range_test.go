package expr

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRangBounds(t *testing.T) {
	tcs := map[string]struct {
		min, max bool
		str      string
		verbose  string
		json     string
	}{
		"both_inclusive": {
			true, true, `a:[1 TO 5]`, `LITERAL(COLUMN(a)):[LITERAL(1) TO LITERAL(5)]`,
			`{"left":"a","operator":"RANGE","right":{"min":1,"max":5,"inclusive":true}}`,
		},
		"both_exclusive": {
			false, false, `a:{1 TO 5}`, `LITERAL(COLUMN(a)):{LITERAL(1) TO LITERAL(5)}`,
			`{"left":"a","operator":"RANGE","right":{"min":1,"max":5,"inclusive":false}}`,
		},
		"min_inclusive": {
			true, false, `a:[1 TO 5}`, `LITERAL(COLUMN(a)):[LITERAL(1) TO LITERAL(5)}`,
			`{"left":"a","operator":"RANGE","right":{"min":1,"max":5,"inclusive":false,"min_inclusive":true}}`,
		},
		"max_inclusive": {
			false, true, `a:{1 TO 5]`, `LITERAL(COLUMN(a)):{LITERAL(1) TO LITERAL(5)]`,
			`{"left":"a","operator":"RANGE","right":{"min":1,"max":5,"inclusive":false,"max_inclusive":true}}`,
		},
	}

	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			e := RangBounds("a", 1, 5, tc.min, tc.max)
			b := e.Right.(*RangeBoundary)
			if b.MinInclusive() != tc.min || b.MaxInclusive() != tc.max || b.Inclusive != (tc.min && tc.max) {
				t.Errorf("got MinInclusive %v, MaxInclusive %v, Inclusive %v", b.MinInclusive(), b.MaxInclusive(), b.Inclusive)
			}
			if got := e.String(); got != tc.str {
				t.Errorf("String(): got %s, want %s", got, tc.str)
			}
			if got := e.GoString(); got != tc.verbose {
				t.Errorf("GoString(): got %s, want %s", got, tc.verbose)
			}

			raw, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != tc.json {
				t.Errorf("JSON:\n    got  %s\n    want %s", raw, tc.json)
			}
			var back Expression
			if err := json.Unmarshal(raw, &back); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(e, &back) {
				t.Errorf("JSON round trip: got %#v, want %#v", &back, e)
			}

			// a boundary decoded without its expression keeps its ends too
			if raw, err = json.Marshal(b); err != nil {
				t.Fatal(err)
			}
			var alone RangeBoundary
			if err := json.Unmarshal(raw, &alone); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(b, &alone) {
				t.Errorf("boundary JSON round trip of %s: got %+v, want %+v", raw, alone, *b)
			}
		})
	}
}

// Rang and a RangeBoundary written in code set only Inclusive, and both ends
// follow it.
func TestInclusiveSetsBothEnds(t *testing.T) {
	for _, inclusive := range []bool{true, false} {
		for name, b := range map[string]*RangeBoundary{
			"rang":    Rang("a", 1, 5, inclusive).Right.(*RangeBoundary),
			"literal": {Min: Lit(1), Max: Lit(5), Inclusive: inclusive},
		} {
			if b.MinInclusive() != inclusive || b.MaxInclusive() != inclusive {
				t.Errorf("%s with Inclusive %v: got MinInclusive %v, MaxInclusive %v", name, inclusive, b.MinInclusive(), b.MaxInclusive())
			}
		}
	}
}

// JSON that marks each end reads as the same range Inclusive gives.
func TestUnmarshalBothEndsInclusive(t *testing.T) {
	var got Expression
	raw := `{"left":"a","operator":"RANGE","right":{"min":1,"max":5,"min_inclusive":true,"max_inclusive":true}}`
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if want := Rang("a", 1, 5, true); !reflect.DeepEqual(want, &got) {
		t.Errorf("got %#v, want %#v", &got, want)
	}
}

// Setting Inclusive on a range with one inclusive end makes both ends
// inclusive, and the JSON says only that.
func TestSetInclusiveOnMixedRange(t *testing.T) {
	b := RangBounds("a", 1, 5, true, false).Right.(*RangeBoundary)
	b.Inclusive = true
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"min":1,"max":5,"inclusive":true}`; string(raw) != want {
		t.Errorf("got %s, want %s", raw, want)
	}
}

// A JSON null leaves a boundary as it was, as it does for a plain struct.
func TestUnmarshalNullBoundary(t *testing.T) {
	got := struct{ B RangeBoundary }{RangeBoundary{Min: Lit(1), Max: Lit(5), Inclusive: true}}
	want := got
	if err := json.Unmarshal([]byte(`{"B":null}`), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
