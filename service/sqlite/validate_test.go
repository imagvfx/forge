package sqlite

import (
	"context"
	"testing"

	"github.com/imagvfx/forge"
)

func TestValidatePropertyName(t *testing.T) {
	cases := []struct {
		name    string
		wantErr bool
	}{
		{name: "status", wantErr: false},
		{name: "3d_lead", wantErr: false},
		{name: "SHOT_PATH", wantErr: false},
		{name: ".sub_entry_types", wantErr: false},
		{name: ".predefined_sub_entries", wantErr: false},
		{name: "", wantErr: true},
		{name: " ", wantErr: true},
		{name: ".", wantErr: true},
		{name: "..a", wantErr: true},
		{name: "$env", wantErr: true},
		{name: "a b", wantErr: true},
		{name: "a.b", wantErr: true},
		{name: "a=b", wantErr: true},
		{name: "a:b", wantErr: true},
		{name: "a-b", wantErr: true},
	}
	for _, c := range cases {
		err := validatePropertyName(c.name)
		if c.wantErr && err == nil {
			t.Errorf("%q: want error, got nil", c.name)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%q: unexpected error: %v", c.name, err)
		}
	}
}

func TestValidateAccessMode(t *testing.T) {
	for _, mode := range []string{"r", "rw"} {
		err := validateAccessMode(mode)
		if err != nil {
			t.Errorf("%q: unexpected error: %v", mode, err)
		}
	}
	for _, mode := range []string{"", "w", "x"} {
		err := validateAccessMode(mode)
		if err == nil {
			t.Errorf("%q: want error, got nil", mode)
		}
	}
}

// TestEmptyArguments checks that empty arguments fail before touching the db.
func TestEmptyArguments(t *testing.T) {
	ctx := context.Background()
	empty := ""
	cases := []struct {
		want string
		call func() error
	}{
		{"entry path not specified", func() error { return AddEntry(nil, ctx, &forge.Entry{}) }},
		{"entry path not specified", func() error { _, err := SubEntries(nil, ctx, ""); return err }},
		{"entry type name not specified", func() error { _, err := Defaults(nil, ctx, ""); return err }},
		{"global type not specified", func() error {
			return UpdateGlobal(nil, ctx, forge.GlobalUpdater{EntryType: "shot", Name: "a", Type: &empty})
		}},
		{"unknown access type", func() error {
			return AddAccess(nil, ctx, &forge.Access{EntryPath: "/a", Name: "b", Value: "w"})
		}},
		{"nil user", func() error { return AddUser(nil, ctx, nil) }},
		{"new name of group not specified", func() error {
			return UpdateGroup(nil, ctx, forge.GroupUpdater{Name: "a", NewName: &empty})
		}},
	}
	for _, c := range cases {
		err := c.call()
		if err == nil || err.Error() != c.want {
			t.Errorf("want %q, got %v", c.want, err)
		}
	}
}
