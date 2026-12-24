// Copyright 2026, Jamf Software LLC

package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Jamf-Concepts/jamformer/terraform"
)

func TestReportListFailures(t *testing.T) {
	var out bytes.Buffer
	reportListFailures(&out, nil)
	if out.Len() != 0 {
		t.Errorf("a complete export must print nothing, got %q", out.String())
	}

	reportListFailures(&out, []terraform.ListFailure{
		{ResourceType: "jamfplatform_pro_patch_software_title", Env: "dev", Messages: []string{"status 504"}},
		{ResourceType: "jamfplatform_pro_patch_software_title", Env: "prod", Messages: []string{"status 500"}},
		{ResourceType: "jamfplatform_unknown", Messages: []string{"boom"}},
	})
	got := out.String()
	for _, want := range []string{
		"Incomplete export", "[dev]", "[prod]", "status 504", "status 500", "jamfplatform_unknown", "boom",
		`-exclude-resources "patch_software_title"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
