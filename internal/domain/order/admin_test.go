package order

import "testing"

func TestSelection(t *testing.T) {
	if err := ValidateSelection([]Selection{{"PDT-A", 1}, {"PDT-B", 3}}); err != nil {
		t.Fatal(err)
	}
	for _, items := range [][]Selection{nil, {{"PDT-A", 1}, {"PDT-A", 2}}, {{"PDT-A", -1}}, {{"", 1}}} {
		if ValidateSelection(items) == nil {
			t.Errorf("%v", items)
		}
	}
}
