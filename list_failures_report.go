// Copyright 2026, Jamf Software LLC

package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Jamf-Concepts/jamformer/platform"
	"github.com/Jamf-Concepts/jamformer/terraform"
)

// reportListFailures names the resource types missing from the export because
// they could not be listed. It belongs in the final summary: the run still
// succeeds with what it did find, so without this a tick over the resource
// count reads as a complete export.
func reportListFailures(w io.Writer, failures []terraform.ListFailure) {
	if len(failures) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\n  %s⚠%s  %sIncomplete export: these resource types could not be listed, so some or all of their resources are missing.%s\n",
		uYellow, uReset, uBold, uReset)

	var keys []string
	for _, f := range failures {
		name, key := f.ResourceType, ""
		for _, r := range platform.Resources {
			if r.TFType == f.ResourceType {
				name, key = r.DisplayName, r.FilterKey
				break
			}
		}
		if f.Env != "" {
			name += " [" + f.Env + "]"
		}
		_, _ = fmt.Fprintf(w, "    %s•%s %s%s%s\n", uYellow, uReset, uBold, name, uReset)
		for _, m := range f.Messages {
			_, _ = fmt.Fprintf(w, "      %s%s%s\n", uDim, m, uReset)
		}
		if key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	if len(keys) > 0 {
		_, _ = fmt.Fprintf(w, "    %sRe-run to try again, or leave them out with -exclude-resources %q.%s\n",
			uDim, strings.Join(keys, " "), uReset)
	}
}
