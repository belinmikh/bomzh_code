package tools

import "testing"

type dummy struct{ name string }

func (d dummy) Name() string { return d.name }
func (dummy) Schema() string { return "{}" }
func (dummy) Execute(map[string]string) (string, error) { return "", nil }

func TestRegistryOrderAndGet(t *testing.T) {
	r := New()
	r.Register(dummy{"a.x"})
	r.Register(dummy{"b.y"})
	if _, ok := r.Get("a.x"); !ok {
		t.Fatal("missing a.x")
	}
	if _, ok := r.Get("nope"); ok {
		t.Fatal("unexpected nope")
	}
	names := r.Names()
	if len(names) != 2 || names[0] != "a.x" || names[1] != "b.y" {
		t.Fatalf("names = %v", names)
	}
}

func TestRegistryDuplicatePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("want panic on duplicate")
		}
	}()
	r := New()
	r.Register(dummy{"a.x"})
	r.Register(dummy{"a.x"})
}
