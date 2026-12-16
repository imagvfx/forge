package main

import (
	"html/template"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
)

const xss = `<img/src=x/onerror='alert(1)'>`

// TestInfoValueElementEscapes checks that no value can add an element or
// break out of an attribute.
func TestInfoValueElementEscapes(t *testing.T) {
	cases := []struct {
		typ  string
		eval string
	}{
		{"text", xss},
		{"tag", xss},
		{"entry_link", "/a/" + xss},
		{"search", xss + "|" + xss},
		{"search", "name|" + xss},
	}
	for _, c := range cases {
		got := string(infoValueElement(&forge.Property{Name: "p", Type: c.typ, Eval: c.eval, EntryPath: "/a"}))
		if strings.Contains(got, "<img") || strings.Contains(got, "'alert") {
			t.Errorf("%v: got %v", c.typ, got)
		}
	}
	got := string(infoValueElement(&forge.Property{ValueError: &forge.NotFoundError{}, Eval: xss}))
	if strings.Contains(got, "<img") {
		t.Errorf("value error: got %v", got)
	}
}

func TestInfoValueElementEntryLink(t *testing.T) {
	cases := []struct {
		eval string
		link bool
	}{
		{"/show/shot/a", true},
		{"javascript:alert(1)", false},
		{"//example.com/x", false},
		{"https://example.com", false},
	}
	for _, c := range cases {
		got := string(infoValueElement(&forge.Property{Type: "entry_link", Eval: c.eval}))
		if strings.Contains(got, "href=") != c.link {
			t.Errorf("%v: got %v", c.eval, got)
		}
	}
}

func TestPageFuncsEscape(t *testing.T) {
	entryName := pageHandlerFuncs["entryName"].(func(string) template.HTML)
	got := string(entryName("ab_" + xss))
	if strings.Contains(got, "<img") {
		t.Errorf("entryName: got %v", got)
	}
	for _, name := range []string{"handleAsset", "handleKeyshot"} {
		f := pageHandlerFuncs[name].(func(string) template.HTML)
		got := string(f("/a/" + xss + "\n/b/x'y"))
		if strings.Contains(got, "<img") || strings.Contains(got, "x'y") {
			t.Errorf("%v: got %v", name, got)
		}
	}
}
