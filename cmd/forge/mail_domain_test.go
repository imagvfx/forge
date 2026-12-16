package main

import (
	"reflect"
	"testing"
)

func TestRootDomain(t *testing.T) {
	cases := []struct {
		host string
		want string
	}{
		{"forge.example.com", "example.com"},
		{"example.com", "example.com"},
		{"a.b.example.co.kr", "example.co.kr"},
		{"127.0.0.1", ""},
		{"localhost", ""},
		{"", ""},
	}
	for _, c := range cases {
		got := rootDomain(c.host)
		if got != c.want {
			t.Errorf("%q: got %q, want %q", c.host, got, c.want)
		}
	}
}

func TestParseMailDomains(t *testing.T) {
	got := parseMailDomains(" A.com, ,b.com,")
	want := []string{"a.com", "b.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAllowEmail(t *testing.T) {
	cases := []struct {
		email   string
		domains []string
		want    bool
	}{
		{"a@example.com", []string{"example.com"}, true},
		{"a@Example.COM", []string{"example.com"}, true},
		{"a@b.com", []string{"example.com", "b.com"}, true},
		{"a@sub.example.com", []string{"example.com"}, false},
		{"a@example.com.evil", []string{"example.com"}, false},
		{"a@gmail.com", []string{"*"}, true},
		{"a@example.com", []string{}, false},
		{"example.com", []string{"example.com"}, false},
	}
	for _, c := range cases {
		got := allowEmail(c.email, c.domains)
		if got != c.want {
			t.Errorf("%q in %v: got %v, want %v", c.email, c.domains, got, c.want)
		}
	}
}

func TestHostedDomain(t *testing.T) {
	cases := []struct {
		domains []string
		want    string
	}{
		{[]string{"a.com"}, "a.com"},
		{[]string{"a.com", "b.com"}, "*"},
		{[]string{"*"}, ""},
		{[]string{"a.com", "*"}, ""},
		{[]string{}, ""},
	}
	for _, c := range cases {
		got := hostedDomain(c.domains)
		if got != c.want {
			t.Errorf("%v: got %q, want %q", c.domains, got, c.want)
		}
	}
}
