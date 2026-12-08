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
	"path/filepath"
	"strings"
)

// QueryEventsPath, when set, receives a verbatim copy of the
// `terraform query -json` event stream. The stream carries every discovered
// resource body, which can include secrets, so this is opt-in and the file is
// written 0600. Empty disables it.
var QueryEventsPath string

// QueryDiagnosticsPath, when set, receives the event stream with every
// resource payload removed: diagnostics, log messages, and per-type list
// start/complete markers. Safe to hand to a CI log or a script. Empty
// disables it.
var QueryDiagnosticsPath string

// diagnosticEventTypes are the event types that carry no discovered resource
// data. list_resource_found is deliberately absent: it holds the full resource
// object. The filter is an allowlist so an event type added by a future
// Terraform release is dropped rather than leaked — unless it is warn/error
// level, which is exactly what an operator scripting error checks needs.
var diagnosticEventTypes = map[string]bool{
	"version":       true,
	"list_start":    true,
	"list_complete": true,
	"diagnostic":    true,
	"log":           true,
}

type eventEnvelope struct {
	Type  string `json:"type"`
	Level string `json:"@level"`
}

// keepAsDiagnostic reports whether a single event line is free of resource
// payloads. Unparseable lines are dropped: a line that cannot be classified
// cannot be shown to be safe.
func keepAsDiagnostic(line []byte) bool {
	var ev eventEnvelope
	if err := json.Unmarshal(line, &ev); err != nil {
		return false
	}
	if ev.Type == "list_resource_found" {
		return false
	}
	if diagnosticEventTypes[ev.Type] {
		return true
	}
	return ev.Level == "warn" || ev.Level == "error"
}

// FilterDiagnosticEvents copies the NDJSON event stream from r to w, keeping
// only events that carry no resource payload. Lines are read without a length
// limit — a single list_resource_found line can run to megabytes.
func FilterDiagnosticEvents(r io.Reader, w io.Writer) error {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 && keepAsDiagnostic(trimmed) {
			if _, werr := w.Write(append(append([]byte(nil), trimmed...), '\n')); werr != nil {
				return werr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// labelledPath inserts "_<label>" before the extension so per-environment
// runs in a multi-env export do not overwrite each other. An empty label
// returns path unchanged.
func labelledPath(path, label string) string {
	if label == "" {
		return path
	}
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "_" + label + ext
}

func createPrivate(path string) (*os.File, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
}

// ExportQueryEvents writes the opted-in copies of the temp events file
// produced by QueryWithEvents: the raw stream to QueryEventsPath and the
// payload-free stream to QueryDiagnosticsPath. Call it straight after
// QueryWithEvents returns, before acting on its error — a failed or partial
// query is when the file matters most. label distinguishes environments in a
// multi-env run. A failure here is returned for the caller to warn about; it
// must not fail the export.
func ExportQueryEvents(eventsFile, label string) error {
	if QueryEventsPath == "" && QueryDiagnosticsPath == "" {
		return nil
	}
	var errs []error
	if QueryEventsPath != "" {
		errs = append(errs, copyFilePrivate(eventsFile, labelledPath(QueryEventsPath, label)))
	}
	if QueryDiagnosticsPath != "" {
		errs = append(errs, writeDiagnostics(eventsFile, labelledPath(QueryDiagnosticsPath, label)))
	}
	return errors.Join(errs...)
}

func copyFilePrivate(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("reading query events: %w", err)
	}
	defer func() { _ = in.Close() }()
	out, err := createPrivate(dst)
	if err != nil {
		return fmt.Errorf("writing %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("writing %s: %w", dst, err)
	}
	return out.Close()
}

func writeDiagnostics(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("reading query events: %w", err)
	}
	defer func() { _ = in.Close() }()
	out, err := createPrivate(dst)
	if err != nil {
		return fmt.Errorf("writing %s: %w", dst, err)
	}
	if err := FilterDiagnosticEvents(in, out); err != nil {
		_ = out.Close()
		return fmt.Errorf("writing %s: %w", dst, err)
	}
	return out.Close()
}
