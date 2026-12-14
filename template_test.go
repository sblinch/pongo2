package pongo2

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestTemplateExecuteWriter(t *testing.T) {
	tpl, err := FromString("Hello {{ name }}!")
	if err != nil {
		t.Fatalf("FromString failed: %v", err)
	}

	var buf bytes.Buffer
	err = tpl.ExecuteWriter(Context{"name": "World"}, &buf)
	if err != nil {
		t.Fatalf("ExecuteWriter failed: %v", err)
	}

	if buf.String() != "Hello World!" {
		t.Errorf("ExecuteWriter result = %q, want %q", buf.String(), "Hello World!")
	}
}

func TestTemplateExecuteWriterUnbuffered(t *testing.T) {
	tpl, err := FromString("Hello {{ name }}!")
	if err != nil {
		t.Fatalf("FromString failed: %v", err)
	}

	var buf bytes.Buffer
	err = tpl.ExecuteWriterUnbuffered(Context{"name": "World"}, &buf)
	if err != nil {
		t.Fatalf("ExecuteWriterUnbuffered failed: %v", err)
	}

	if buf.String() != "Hello World!" {
		t.Errorf("ExecuteWriterUnbuffered result = %q, want %q", buf.String(), "Hello World!")
	}
}

func TestMust(t *testing.T) {
	t.Run("successful Must", func(t *testing.T) {
		tpl := Must(FromString("test"))
		if tpl == nil {
			t.Error("Must should return template on success")
		}
	})

	t.Run("Must with error", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("Must should panic on error")
			}
		}()
		Must(FromString("{% invalid %}"))
	})
}

func TestTokenString(t *testing.T) {
	token := &Token{
		Typ:      TokenHTML,
		Val:      "test",
		Line:     1,
		Col:      5,
		Filename: "test.tpl",
	}

	str := token.String()
	if !strings.Contains(str, "test") {
		t.Errorf("Token.String() should contain value, got %q", str)
	}
}

// TestTemplateExecuteWriterUnbufferedContext verifies that an execution with a context.Context
// renders normally, and that every loop stops when the context is canceled or its deadline
// passes, also in included templates, deep-resolved templates and buffering tags.
func TestTemplateExecuteWriterUnbufferedContext(t *testing.T) {
	const loops = "{% for a in items %}{% for b in items %}{% for c in items %}{% endfor %}{% endfor %}{% endfor %}"

	set := NewSet("context-test", NewFSLoader(fstest.MapFS{
		"loops.tpl": &fstest.MapFile{Data: []byte(loops)},
	}))
	set.Options.DeepResolve = true

	deep, err := set.FromString(loops)
	if err != nil {
		t.Fatalf("FromString failed: %v", err)
	}
	data := func() Context {
		return Context{"items": make([]int, 10000), "name": "World", "deep": deep}
	}

	tpl, err := set.FromString("Hello {{ name }}!")
	if err != nil {
		t.Fatalf("FromString failed: %v", err)
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteWriterUnbufferedContext(context.Background(), data(), &buf); err != nil {
		t.Fatalf("ExecuteWriterUnbufferedContext failed: %v", err)
	}
	if buf.String() != "Hello World!" {
		t.Errorf("ExecuteWriterUnbufferedContext result = %q, want %q", buf.String(), "Hello World!")
	}

	for name, src := range map[string]string{
		"for":       loops,
		"include":   `{% include "loops.tpl" %}`,
		"ssi":       `{% ssi "loops.tpl" parsed %}`,
		"deep":      "{{ deep }}",
		"filter":    "{% filter lower %}" + loops + "{% endfilter %}",
		"spaceless": "{% spaceless %}" + loops + "{% endspaceless %}",
		"ifchanged": "{% ifchanged %}" + loops + "{% endifchanged %}",
	} {
		t.Run(name, func(t *testing.T) {
			tpl, err := set.FromString(src)
			if err != nil {
				t.Fatalf("FromString failed: %v", err)
			}

			canceled, cancel := context.WithCancel(context.Background())
			cancel()
			err = tpl.ExecuteWriterUnbufferedContext(canceled, data(), io.Discard)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("canceled context: error = %v, want %v", err, context.Canceled)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			start := time.Now()
			err = tpl.ExecuteWriterUnbufferedContext(ctx, data(), io.Discard)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("deadline: error = %v, want %v", err, context.DeadlineExceeded)
			}
			if elapsed := time.Since(start); elapsed > 5*time.Second {
				t.Errorf("deadline: execution took %v after a deadline of 20ms", elapsed)
			}
		})
	}
}
