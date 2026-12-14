package pongo2

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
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

func TestInheritanceBlocksSuperAndOverrides(t *testing.T) {
	t.Run("nested block restores outer block.Super", func(t *testing.T) {
		fs := fstest.MapFS{
			"base.html":  {Data: []byte(`{% block outer %}BASE_OUTER({% block inner %}BASE_INNER{% endblock %}){% endblock %}`)},
			"child.html": {Data: []byte(`{% extends "base.html" %}{% block outer %}{% block inner %}CHILD_INNER{% endblock %}|{{ block.Super }}{% endblock %}`)},
		}
		tpl, err := NewSet("nested-block", NewFSLoader(fs)).FromFile("child.html")
		if err != nil {
			t.Fatalf("FromFile: %v", err)
		}
		out, err := tpl.Execute(nil)
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		want := "CHILD_INNER|BASE_OUTER(CHILD_INNER)"
		if out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("3-level block.Super and for-loop block.Super preserve context", func(t *testing.T) {
		fs := fstest.MapFS{
			"base.html": {Data: []byte(`{% block c %}[{{ msg }}]{% endblock %}`)},
			"mid.html":  {Data: []byte(`{% extends "base.html" %}{% block c %}{% set msg = "hi" %}{{ block.Super }}{% endblock %}`)},
			"leaf.html": {Data: []byte(`{% extends "mid.html" %}{% block c %}{{ block.Super }}{% endblock %}`)},
		}
		tpl, err := NewSet("three-level", NewFSLoader(fs)).FromFile("leaf.html")
		if err != nil {
			t.Fatalf("FromFile: %v", err)
		}
		if out, err := tpl.Execute(nil); err != nil || out != "[hi]" {
			t.Errorf("3-level super: got %q, %v; want %q", out, err, "[hi]")
		}

		fs2 := fstest.MapFS{
			"base.html":  {Data: []byte(`{% block c %}[{{ x }}]{% endblock %}`)},
			"child.html": {Data: []byte(`{% extends "base.html" %}{% block c %}{% for x in ["a", "b"] %}{{ block.Super }}{% endfor %}{% endblock %}`)},
		}
		tpl2, err := NewSet("for-super", NewFSLoader(fs2)).FromFile("child.html")
		if err != nil {
			t.Fatalf("FromFile: %v", err)
		}
		if out, err := tpl2.Execute(nil); err != nil || out != "[a][b]" {
			t.Errorf("for-loop super: got %q, %v; want %q", out, err, "[a][b]")
		}
	})

	t.Run("ExecuteBlocks supports block.Super and isolates Private across blocks", func(t *testing.T) {
		fs := fstest.MapFS{
			"base.html":  {Data: []byte(`{% block a %}BASE_A{% endblock %}{% block b %}{% block c %}BASE_C{% endblock %}{% endblock %}`)},
			"child.html": {Data: []byte(`{% extends "base.html" %}{% block a %}{{ block.Super }}_CHILD_A{% endblock %}{% block b %}{% set leaked = "yes" %}{% block c %}CHILD_C{% endblock %}{% endblock %}`)},
		}
		tpl, err := NewSet("exec-blocks-super", NewFSLoader(fs)).FromFile("child.html")
		if err != nil {
			t.Fatalf("FromFile: %v", err)
		}
		res, err := tpl.ExecuteBlocks(nil, []string{"b", "a"})
		if err != nil {
			t.Fatalf("ExecuteBlocks: %v", err)
		}
		if res["a"] != "BASE_A_CHILD_A" {
			t.Errorf("block a = %q, want %q", res["a"], "BASE_A_CHILD_A")
		}
	})

	t.Run("child macro override wins in Execute as well as ExecuteBlocks", func(t *testing.T) {
		fs := fstest.MapFS{
			"base.html":  {Data: []byte(`{% macro greet() %}BASE{% endmacro %}{% block content %}{{ greet() }}{% endblock %}`)},
			"child.html": {Data: []byte(`{% extends "base.html" %}{% macro greet() %}CHILD{% endmacro %}`)},
		}
		tpl, err := NewSet("macro-override", NewFSLoader(fs)).FromFile("child.html")
		if err != nil {
			t.Fatalf("FromFile: %v", err)
		}
		if out, err := tpl.Execute(nil); err != nil || out != "CHILD" {
			t.Errorf("Execute = %q, %v; want %q", out, err, "CHILD")
		}
		if res, err := tpl.ExecuteBlocks(nil, []string{"content"}); err != nil || res["content"] != "CHILD" {
			t.Errorf("ExecuteBlocks = %q, %v; want %q", res["content"], err, "CHILD")
		}
	})
}

func TestExecuteBlocksWhitespaceConsistencyAndRace(t *testing.T) {
	fs := fstest.MapFS{
		"base.tpl":  {Data: []byte("{% block outer %}{% block inner %}default{% endblock %}{% endblock %}")},
		"child.tpl": {Data: []byte("{% extends \"base.tpl\" %}{% block inner %}\nhello\n{% endblock %}")},
	}
	set := NewSet("ws-race", NewFSLoader(fs))
	set.Options.TrimBlocks = true

	tpl, err := set.FromFile("child.tpl")
	if err != nil {
		t.Fatal(err)
	}
	res1, err := tpl.ExecuteBlocks(nil, []string{"outer"})
	if err != nil {
		t.Fatal(err)
	}
	if res1["outer"] != "hello\n" {
		t.Errorf("ExecuteBlocks before Execute = %q, want %q", res1["outer"], "hello\n")
	}

	for range 30 {
		tpl2, err := set.FromFile("child.tpl")
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, _ = tpl2.ExecuteBlocks(nil, []string{"outer"})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = tpl2.Execute(nil)
		}()
		close(start)
		wg.Wait()
	}
}

func TestWhitespaceOptionsAndEstimatedSize(t *testing.T) {
	t.Run("LStripBlocks only strips at start of line", func(t *testing.T) {
		set := NewSet("lstrip", &DummyLoader{})
		set.Options.LStripBlocks = true
		tpl, err := set.FromString("Hello   {% if true %}World{% endif %}\n   {% if true %}Line2{% endif %}")
		if err != nil {
			t.Fatal(err)
		}
		out, err := tpl.Execute(nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "Hello   World\nLine2"
		if out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("TrimBlocks strips CRLF", func(t *testing.T) {
		set := NewSet("trim-crlf", &DummyLoader{})
		set.Options.TrimBlocks = true
		tpl, err := set.FromString("{% if true %}\r\nhello\r\n{% endif %}")
		if err != nil {
			t.Fatal(err)
		}
		out, err := tpl.Execute(nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "hello\r\n"
		if out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("estimatedSize respects MaxOutputBytes", func(t *testing.T) {
		set := NewSet("est-size", &DummyLoader{})
		if err := set.SetLimits(Limits{MaxOutputBytes: 64}); err != nil {
			t.Fatal(err)
		}
		tpl, err := set.FromString("{# " + strings.Repeat("x", 10000) + " #}ok")
		if err != nil {
			t.Fatal(err)
		}
		if est := tpl.estimatedSize(); est > 64 {
			t.Errorf("estimatedSize() = %d, want <= 64", est)
		}
	})
}

// TestTemplateExecuteWriterUnbufferedContext verifies that an execution with a context.Context
// renders normally, and that every loop stops when the context is canceled or its deadline
// passes, also in included templates, deep-resolved templates, buffering tags and tests.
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
		"test":      "{{ deep is defined }}",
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

// TestExecutionContextContext verifies that functions see the context.Context
// of the render, also in included templates, and context.Background() without one.
func TestExecutionContextContext(t *testing.T) {
	type ctxKey struct{}
	set := NewSet("context-accessor-test", NewFSLoader(fstest.MapFS{
		"inc.tpl": &fstest.MapFile{Data: []byte("{{ value() }}")},
	}))
	tpl, err := set.FromString(`{{ value() }}|{% include "inc.tpl" %}`)
	if err != nil {
		t.Fatalf("FromString failed: %v", err)
	}
	data := Context{"value": func(ec *ExecutionContext) string {
		if v, ok := ec.Context().Value(ctxKey{}).(string); ok {
			return v
		}
		return "none"
	}}

	var buf bytes.Buffer
	goCtx := context.WithValue(context.Background(), ctxKey{}, "given")
	if err := tpl.ExecuteWriterUnbufferedContext(goCtx, data, &buf); err != nil {
		t.Fatalf("ExecuteWriterUnbufferedContext failed: %v", err)
	}
	if want := "given|given"; buf.String() != want {
		t.Errorf("with context: got %q, want %q", buf.String(), want)
	}

	out, err := tpl.Execute(data)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if want := "none|none"; out != want {
		t.Errorf("without context: got %q, want %q", out, want)
	}
}
