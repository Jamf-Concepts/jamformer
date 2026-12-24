// Copyright 2026, Jamf Software LLC

package terraform

import (
	"bufio"
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// ListFailure is one resource type `terraform query` could not list. Its
// objects are missing from the export, wholly or in part, and nothing later in
// the pipeline can put them back.
type ListFailure struct {
	ResourceType string
	// Env names the environment in a multi-env run. Empty for single-env.
	Env string
	// Messages holds each distinct error reported for the type, on one line.
	Messages []string
}

// ListFailures accumulates every failure RecordListFailures has seen, across
// all environments of a multi-env run, for the end-of-run summary.
var ListFailures []ListFailure

type diagnosticEvent struct {
	Type       string `json:"type"`
	Diagnostic struct {
		Severity string `json:"severity"`
		Summary  string `json:"summary"`
		Detail   string `json:"detail"`
		Address  string `json:"address"`
	} `json:"diagnostic"`
}

// RecordListFailures reads the event stream written by QueryWithEvents, appends
// the resource types that could not be listed to ListFailures, and returns
// them. otherErrors reports whether the stream also holds an error that does
// not belong to a list block, such as generated config that did not plan.
//
// The stream is the only place these errors exist: under -json terraform writes
// diagnostics to stdout, leaving stderr empty and the caller with nothing but
// "exit status 1".
func RecordListFailures(eventsFile, env string) (failures []ListFailure, otherErrors bool, err error) {
	f, err := os.Open(eventsFile)
	if err != nil {
		return nil, false, fmt.Errorf("reading query events: %w", err)
	}
	defer func() { _ = f.Close() }()

	failures, otherErrors, err = parseListFailures(f)
	for i := range failures {
		failures[i].Env = env
	}
	ListFailures = append(ListFailures, failures...)
	return failures, otherErrors, err
}

// parseListFailures groups the error diagnostics in r by the list block they
// came from, in stream order. Lines are read without a length limit, as in
// FilterDiagnosticEvents.
func parseListFailures(r io.Reader) (failures []ListFailure, otherErrors bool, err error) {
	br := bufio.NewReader(r)
	for {
		line, readErr := br.ReadBytes('\n')
		var ev diagnosticEvent
		// The substring check spares decoding every multi-megabyte
		// list_resource_found line; the type check below is what decides.
		if bytes.Contains(line, []byte(`"diagnostic"`)) && json.Unmarshal(line, &ev) == nil &&
			ev.Type == "diagnostic" && ev.Diagnostic.Severity == "error" {
			if resourceType, ok := listBlockType(ev.Diagnostic.Address); ok {
				failures = addListFailure(failures, resourceType, oneLine(ev.Diagnostic.Summary, ev.Diagnostic.Detail))
			} else {
				otherErrors = true
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return failures, otherErrors, nil
			}
			return failures, otherErrors, readErr
		}
	}
}

// listBlockType returns the resource type of a list block address
// ("list.<type>.<label>"), and false for any other address.
func listBlockType(address string) (string, bool) {
	rest, ok := strings.CutPrefix(address, "list.")
	if !ok {
		return "", false
	}
	resourceType, _, _ := strings.Cut(rest, ".")
	return resourceType, resourceType != ""
}

func addListFailure(failures []ListFailure, resourceType, message string) []ListFailure {
	i := slices.IndexFunc(failures, func(f ListFailure) bool { return f.ResourceType == resourceType })
	if i < 0 {
		return append(failures, ListFailure{ResourceType: resourceType, Messages: []string{message}})
	}
	if !slices.Contains(failures[i].Messages, message) {
		failures[i].Messages = append(failures[i].Messages, message)
	}
	return failures
}

// oneLine joins a diagnostic's summary and detail and collapses whitespace: the
// detail often quotes a pretty-printed JSON error body.
func oneLine(summary, detail string) string {
	if detail != "" {
		summary += ": " + detail
	}
	return strings.Join(strings.Fields(summary), " ")
}

// WithListFailures adds the failed types and their errors to a fatal query
// error. It returns err unchanged when there are none.
func WithListFailures(err error, failures []ListFailure) error {
	if err == nil || len(failures) == 0 {
		return err
	}
	var b strings.Builder
	for _, f := range failures {
		for _, m := range f.Messages {
			fmt.Fprintf(&b, "\n  %s: %s", f.ResourceType, m)
		}
	}
	return fmt.Errorf("%w%s", err, b.String())
}
