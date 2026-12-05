package ops

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func extensibleEnum(t *testing.T, schema string) []string {
	t.Helper()
	b, err := os.ReadFile("../contract/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "\n    "+schema+":\n")
	if i < 0 {
		t.Fatalf("contract has no schema %s", schema)
	}
	m := regexp.MustCompile(`x-extensible-enum: \[([^\]]*)\]`).FindStringSubmatch(s[i:])
	if m == nil {
		t.Fatalf("schema %s has no x-extensible-enum", schema)
	}
	var out []string
	for _, v := range strings.Split(m[1], ",") {
		out = append(out, strings.TrimSpace(v))
	}
	return out
}

func TestEnumsMatchContract(t *testing.T) {
	var problems, formats []string
	for _, p := range Problems {
		problems = append(problems, string(p))
	}
	for _, f := range InputFormats {
		formats = append(formats, string(f))
	}
	for _, c := range []struct {
		schema string
		got    []string
	}{{"ValueProblem", problems}, {"InputFormat", formats}, {"StripResult", Removed}} {
		if want := extensibleEnum(t, c.schema); !slices.Equal(c.got, want) {
			t.Errorf("%s: code has %v, contract lists %v", c.schema, c.got, want)
		}
	}
}
