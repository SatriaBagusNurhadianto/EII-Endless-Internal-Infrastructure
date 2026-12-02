package tool

import (
	"errors"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

func TestToolErrorAndSpecsAndUnsupported(t *testing.T) {
	base := errors.New("x")
	te := &ToolError{Name: "n", Err: base}
	if te.Error() == "" || !errors.Is(te, base) {
		t.Fatalf("ToolError=%v", te)
	}
	if (&ToolError{Name: "n"}).Error() == "" {
		t.Fatal("nil err")
	}

	r := NewRegistry()
	_ = r.Register(NewRawTool("b", "", nil, nil))
	_ = r.Register(NewRawTool("a", "", nil, nil))
	specs := r.Specs()
	if len(specs) != 2 || specs[0].Name != "a" || specs[1].Name != "b" {
		t.Fatalf("specs sorted=%+v", specs)
	}

	type bad struct {
		Ch chan int `json:"ch"`
	}
	if _, err := buildSchema(reflectTypeOf[bad]()); err == nil {
		t.Fatal("unsupported")
	} else if err.Error() == "" {
		t.Fatal("empty err")
	}
	_ = core.ToolSpec{}
}
