package rosm

import (
	"fmt"
	"sync"
	"testing"
)

func TestPluginFunctions(t *testing.T) {
	inner := t.Name() + ".inner"
	outer := t.Name() + ".outer"
	if err := RegisterFunc(inner, func(args []string) ([]any, error) { args[0] = "changed"; return []any{42, args[0]}, nil }); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFunc(outer, func(args []string) ([]any, error) { return CallFunc(inner, args) }); err != nil {
		t.Fatal(err)
	}
	input := []string{"original"}
	values, err := CallFunc(outer, input)
	if err != nil || values[0] != 42 || values[1] != "changed" || input[0] != "original" {
		t.Fatalf("nested call: %v, %v, input=%v", values, err, input)
	}
	if RegisterFunc(inner, func([]string) ([]any, error) { return nil, nil }) == nil {
		t.Fatal("duplicate registration succeeded")
	}
	if RegisterFunc("", nil) == nil {
		t.Fatal("invalid registration succeeded")
	}
	if _, err := CallFunc("missing", nil); err == nil {
		t.Fatal("missing function succeeded")
	}
	if err := RegisterFunc(t.Name()+".panic", func([]string) ([]any, error) { panic("broken") }); err != nil {
		t.Fatal(err)
	}
	if _, err := CallFunc(t.Name()+".panic", nil); err == nil {
		t.Fatal("panic not returned as error")
	}
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprintf("%s.concurrent.%d", t.Name(), i)
			if err := RegisterFunc(name, func([]string) ([]any, error) { return []any{i}, nil }); err != nil {
				t.Error(err)
				return
			}
			if _, err := CallFunc(outer, []string{"x"}); err != nil {
				t.Error(err)
			}
			if _, err := CallFunc(name, nil); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
