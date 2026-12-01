package tool

import (
	"encoding/json"
	"testing"
)

type inner struct {
	Code int `json:"code"`
}

type sample struct {
	Name    string   `json:"name" jsonschema:"description=the name;required"`
	Count   int      `json:"count"`
	Tags    []string `json:"tags"`
	Opt     *string  `json:"opt"`
	Nested  inner    `json:"nested"`
	Skipped string   `json:"-"`
}

func TestBuildSchemaShape(t *testing.T) {
	raw, err := buildSchema(reflectTypeOf[sample]())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	props := doc["properties"].(map[string]any)
	if _, ok := props["skipped"]; ok {
		t.Fatal("json:\"-\" field must be omitted")
	}
	if _, ok := props["nested"]; !ok {
		t.Fatal("nested struct field must appear")
	}
	required := map[string]bool{}
	for _, r := range doc["required"].([]any) {
		required[r.(string)] = true
	}
	for _, want := range []string{"name", "count", "nested"} {
		if !required[want] {
			t.Errorf("required missing %q: %v", want, doc["required"])
		}
	}
	for _, notWant := range []string{"tags", "opt", "skipped"} {
		if required[notWant] {
			t.Errorf("%q must not be required", notWant)
		}
	}
	name := props["name"].(map[string]any)
	if name["description"] != "the name" {
		t.Fatalf("description = %v", name["description"])
	}
}

func TestBuildSchemaUnsupportedTypeErrors(t *testing.T) {
	type bad struct {
		Ch chan int `json:"ch"`
	}
	if _, err := buildSchema(reflectTypeOf[bad]()); err == nil {
		t.Fatal("unsupported field type must return an error")
	}
}
