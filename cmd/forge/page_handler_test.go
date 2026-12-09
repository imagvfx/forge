package main

import (
	"testing"

	"github.com/imagvfx/forge"
)

func TestBuildStatusSummary(t *testing.T) {
	entry := func(props map[string]string) *forge.Entry {
		m := make(map[string]*forge.Property)
		for k, v := range props {
			m[k] = &forge.Property{Name: k, Value: v, Eval: v}
		}
		return &forge.Entry{Property: m}
	}
	input := map[string]map[string][]*forge.Entry{
		"shot": {
			"": {
				entry(map[string]string{"status": "done"}),
				entry(map[string]string{"status": "done", "temp_status": ""}),
				entry(map[string]string{"status": "done", "temp_status": "  \t "}),
				entry(map[string]string{"status": "done", "temp_status": "1"}),
				entry(map[string]string{"temp_status": "maybe"}),
				entry(map[string]string{}),
			},
		},
		"asset": {
			"": {
				entry(map[string]string{"status": "inprogress", "temp_status": "temp"}),
			},
		},
	}
	got := buildStatusSummary(input)
	shotDone := got["shot"]["done"]
	if shotDone == nil {
		t.Fatal("shot done count is nil")
	}
	if shotDone.Normal != 3 || shotDone.Temp != 1 {
		t.Fatalf("shot done: want Normal=3 Temp=1, got %+v", *shotDone)
	}
	shotNone := got["shot"][""]
	if shotNone == nil {
		t.Fatal("shot empty status count is nil")
	}
	if shotNone.Normal != 1 || shotNone.Temp != 1 {
		t.Fatalf("shot empty: want Normal=1 Temp=1, got %+v", *shotNone)
	}
	assetInProgress := got["asset"]["inprogress"]
	if assetInProgress == nil {
		t.Fatal("asset inprogress count is nil")
	}
	if assetInProgress.Normal != 0 || assetInProgress.Temp != 1 {
		t.Fatalf("asset inprogress: want Normal=0 Temp=1, got %+v", *assetInProgress)
	}
}
