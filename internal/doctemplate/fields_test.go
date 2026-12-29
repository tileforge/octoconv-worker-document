package doctemplate

import "testing"

func TestFormat(t *testing.T) {
	t.Parallel()
	data, err := dataScope([]byte(`{"date":"2026-12-29","cost":-15879.625,"part":{"id":"007"},"bool":true}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, want string }{
		{name: "date|date", want: "29.12.2026"},
		{name: "date | date:en", want: "29 Dec 2026"},
		{name: "cost | currency:USD:en", want: "USD\u00a0-15,879.63"},
		{name: "cost | number:1", want: "-15\u00a0879,6"},
		{name: "part.id", want: "007"},
		{name: "bool", want: "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, err := data.format(tc.name)
			if err != nil || v != tc.want {
				t.Fatalf("%q, %v", v, err)
			}
		})
	}
}
