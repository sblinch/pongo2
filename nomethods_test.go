//go:build pongo2nomethods

package pongo2

import (
	"flag"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// methodCallTests are the tests that call methods of context values. Builds
// with -tags pongo2nomethods do not support method calls, so these tests are
// skipped there. Each entry is a -test.skip pattern.
var methodCallTests = []string{
	`^TestBanMethodCallsBlocksMethods$`,
	`^TestBugChainedSubscripts$/^method_call_after_subscript$`,
	`^TestComplexVariableResolution$/^chain_of_method_calls$`,
	`^TestOptionsDisableFunctions$/^method_`,
	`^TestTemplates$/-template_tests$/^complex(_trim_blocks)?\.tpl$`,
	`^TestTests$/^callable2$`,
	`^TestVariableSafetyAndEdgeCases$/^pointer-receiver_method_on_nil_ptr_still_works$`,
}

func TestMain(m *testing.M) {
	flag.Parse()
	skip := strings.Join(methodCallTests, "|")
	if s := flag.Lookup("test.skip").Value.String(); s != "" {
		skip = s + "|" + skip
	}
	if err := flag.Set("test.skip", skip); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

type noMethodsValue struct{ Name string }

func (noMethodsValue) Greet() string { return "hello" }

// TestNoMethodCalls checks that methods of context values are not found, while
// fields and block.Super still work.
func TestNoMethodCalls(t *testing.T) {
	set := NewSet(t.Name(), NewFSLoader(fstest.MapFS{
		"base.html":  {Data: []byte(`{% block b %}base{% endblock %}`)},
		"child.html": {Data: []byte(`{% extends "base.html" %}{% block b %}[{{ block.Super }}|{{ v.Name }}|{{ v.Greet }}]{% endblock %}`)},
	}))
	tpl, err := set.FromFile("child.html")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := tpl.Execute(Context{"v": noMethodsValue{Name: "n"}})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if want := "[base|n|]"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}
