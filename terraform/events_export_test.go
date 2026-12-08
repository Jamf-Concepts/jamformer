// Copyright 2026, Jamf Software LLC

package terraform

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleEvents = `{"@level":"info","type":"version","terraform":"1.14.0"}
{"@level":"info","type":"list_start","list_start":{"address":"list.a.all"}}
{"@level":"info","type":"list_resource_found","list_resource_found":{"resource_object":{"password":"hunter2"}}}
{"@level":"warn","type":"diagnostic","diagnostic":{"severity":"warning","summary":"slow"}}
{"@level":"error","type":"some_future_event","msg":"boom"}
{"@level":"info","type":"some_future_event","secret":"nope"}
not json at all
{"@level":"info","type":"list_complete","list_complete":{"address":"list.a.all","total":1}}
`

func TestFilterDiagnosticEvents(t *testing.T) {
	var out bytes.Buffer
	if err := FilterDiagnosticEvents(strings.NewReader(sampleEvents), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`"type":"version"`, `"type":"list_start"`, `"summary":"slow"`, `"msg":"boom"`, `"type":"list_complete"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
	for _, bad := range []string{"hunter2", "list_resource_found", "nope", "not json"} {
		if strings.Contains(got, bad) {
			t.Errorf("leaked %q in:\n%s", bad, got)
		}
	}
}

func TestFilterDiagnosticEventsHugeLine(t *testing.T) {
	huge := `{"type":"list_resource_found","pad":"` + strings.Repeat("x", 5<<20) + `"}` + "\n" +
		`{"type":"diagnostic"}` // no trailing newline
	var out bytes.Buffer
	if err := FilterDiagnosticEvents(strings.NewReader(huge), &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != `{"type":"diagnostic"}` {
		t.Errorf("got %q", got)
	}
}

func TestExportQueryEvents(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.json")
	if err := os.WriteFile(src, []byte(sampleEvents), 0o600); err != nil {
		t.Fatal(err)
	}
	QueryEventsPath = filepath.Join(dir, "sub", "raw.json")
	QueryDiagnosticsPath = filepath.Join(dir, "diag.json")
	t.Cleanup(func() { QueryEventsPath, QueryDiagnosticsPath = "", "" })

	if err := ExportQueryEvents(src, "prod"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "sub", "raw_prod.json"))
	if err != nil || string(raw) != sampleEvents {
		t.Fatalf("raw copy wrong: %v", err)
	}
	diag, err := os.ReadFile(filepath.Join(dir, "diag_prod.json"))
	if err != nil || strings.Contains(string(diag), "hunter2") || !strings.Contains(string(diag), "slow") {
		t.Fatalf("diagnostics wrong: %v\n%s", err, diag)
	}
	for _, p := range []string{filepath.Join(dir, "sub", "raw_prod.json"), filepath.Join(dir, "diag_prod.json")} {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("%s mode %v, want 0600", p, fi.Mode().Perm())
		}
	}
}

func TestExportQueryEventsDisabled(t *testing.T) {
	QueryEventsPath, QueryDiagnosticsPath = "", ""
	if err := ExportQueryEvents("/nonexistent", ""); err != nil {
		t.Fatalf("disabled export must be a no-op: %v", err)
	}
}

func TestLabelledPath(t *testing.T) {
	if got := labelledPath("/a/b.json", ""); got != "/a/b.json" {
		t.Error(got)
	}
	if got := labelledPath("/a/b.json", "dev"); got != "/a/b_dev.json" {
		t.Error(got)
	}
}
