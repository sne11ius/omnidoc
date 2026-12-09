package css

import "testing"

func TestFontWeightValues(t *testing.T) {
	cases := []struct {
		value     string
		inherited int
		want      int
		ok        bool
	}{
		{"normal", 700, 400, true},
		{"bold", 400, 700, true},
		{"600", 400, 600, true},
		{" 350.4 ", 400, 350, true},
		{"bolder", 400, 700, true},
		{"bolder", 300, 400, true},
		{"bolder", 700, 900, true},
		{"lighter", 700, 400, true},
		{"lighter", 400, 100, true},
		{"heavy", 400, 0, false},
		{"0", 400, 0, false},
		{"1001", 400, 0, false},
	}
	for _, c := range cases {
		got, ok := fontWeight(c.value, c.inherited)
		if got != c.want || ok != c.ok {
			t.Errorf("fontWeight(%q, %d) = %d, %v; want %d, %v", c.value, c.inherited, got, ok, c.want, c.ok)
		}
	}
}
