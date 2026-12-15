package cmd

import (
	"bytes"
	"reflect"
	"testing"
)

func TestPrintOutputs(t *testing.T) {
	cases := []struct {
		commands, outputs []string
		want              string
	}{
		{[]string{"show clock"}, []string{"12:00\n"}, "12:00\n"},
		{[]string{"configure"}, []string{""}, ""},
		{
			[]string{"configure", "show clock"},
			[]string{"", "12:00"},
			"### configure ###\n\n### show clock ###\n12:00\n",
		},
	}
	for _, c := range cases {
		var out bytes.Buffer
		printOutputs(&out, c.commands, c.outputs)
		if out.String() != c.want {
			t.Errorf("got %q, want %q", out.String(), c.want)
		}
	}
}

func TestSimilarNames(t *testing.T) {
	got := similarNames([]string{"NYC-FW1", "NYC-SW1", "LAX-FW1"}, "fw1")
	if want := []string{"NYC-FW1", "LAX-FW1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
