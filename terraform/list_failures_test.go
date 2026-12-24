// Copyright 2026, Jamf Software LLC

package terraform

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const listErrorEvent = `{"@level":"error","type":"diagnostic","diagnostic":{"severity":"error","summary":"Unable to list titles","detail":"status 500: {\n  \"httpStatus\" : 500\n}","address":"list.jamfplatform_pro_patch_software_title.all"}}` + "\n"

func TestParseListFailures(t *testing.T) {
	const wantMsg = `Unable to list titles: status 500: { "httpStatus" : 500 }`

	tests := []struct {
		name      string
		stream    string
		want      []ListFailure
		wantOther bool
	}{
		{"no errors", sampleEvents, nil, false},
		{"list error", listErrorEvent,
			[]ListFailure{{ResourceType: "jamfplatform_pro_patch_software_title", Messages: []string{wantMsg}}}, false},
		{"repeated error is reported once", listErrorEvent + listErrorEvent,
			[]ListFailure{{ResourceType: "jamfplatform_pro_patch_software_title", Messages: []string{wantMsg}}}, false},
		{"distinct errors for one type are grouped",
			listErrorEvent + `{"type":"diagnostic","diagnostic":{"severity":"error","summary":"second","address":"list.jamfplatform_pro_patch_software_title.all"}}`,
			[]ListFailure{{ResourceType: "jamfplatform_pro_patch_software_title", Messages: []string{wantMsg, "second"}}}, false},
		{"list warning is not a failure",
			`{"type":"diagnostic","diagnostic":{"severity":"warning","summary":"slow","address":"list.a.all"}}`, nil, false},
		{"plan error is not a list failure",
			`{"type":"diagnostic","diagnostic":{"severity":"error","summary":"Missing required argument","address":"jamfplatform_pro_app_installer.all_0"}}`, nil, true},
		{"error with no address",
			`{"type":"diagnostic","diagnostic":{"severity":"error","summary":"bad provider"}}`, nil, true},
		{"resource payload that looks like a diagnostic",
			`{"type":"list_resource_found","diagnostic":{"severity":"error","summary":"x","address":"list.a.all"}}`, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, other, err := parseListFailures(strings.NewReader(tt.stream))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("failures = %+v, want %+v", got, tt.want)
			}
			if other != tt.wantOther {
				t.Errorf("otherErrors = %t, want %t", other, tt.wantOther)
			}
		})
	}
}

// Each environment of a multi-env run records into the same slice, and the
// summary has to say which environment is missing the type.
func TestRecordListFailuresAccumulatesPerEnv(t *testing.T) {
	ListFailures = nil
	t.Cleanup(func() { ListFailures = nil })

	src := filepath.Join(t.TempDir(), "events.json")
	if err := os.WriteFile(src, []byte(listErrorEvent), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, env := range []string{"dev", "prod"} {
		if _, _, err := RecordListFailures(src, env); err != nil {
			t.Fatal(err)
		}
	}
	if len(ListFailures) != 2 || ListFailures[0].Env != "dev" || ListFailures[1].Env != "prod" {
		t.Errorf("ListFailures = %+v, want one each for dev and prod", ListFailures)
	}

	if _, _, err := RecordListFailures(filepath.Join(t.TempDir(), "absent"), ""); err == nil {
		t.Error("a missing events file must be reported")
	}
}

func TestWithListFailures(t *testing.T) {
	base := errors.New("exit status 1")
	if got := WithListFailures(base, nil); got != base {
		t.Errorf("no failures must leave the error unchanged, got %v", got)
	}
	got := WithListFailures(base, []ListFailure{{ResourceType: "jamfplatform_pro_policy", Messages: []string{"boom"}}})
	if !errors.Is(got, base) || !strings.Contains(got.Error(), "jamfplatform_pro_policy: boom") {
		t.Errorf("got %v, want the original error plus the failed type", got)
	}
}
