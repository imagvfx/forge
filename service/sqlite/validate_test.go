package sqlite

import "testing"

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
