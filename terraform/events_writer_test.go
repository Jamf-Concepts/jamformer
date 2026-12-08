package terraform

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type failingWriter struct{ err error }

func (f failingWriter) Write([]byte) (int, error) { return 0, f.err }

func TestTrackedWriterRecordsFirstError(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")
	tw := &trackedWriter{name: "x", w: failingWriter{first}}
	_, _ = tw.Write([]byte("a"))
	tw.w = failingWriter{second}
	_, _ = tw.Write([]byte("b"))
	if !errors.Is(tw.err, first) {
		t.Errorf("tw.err = %v, want the first error", tw.err)
	}
}

func TestAnnotateWriteErrors(t *testing.T) {
	base := errors.New("signal: broken pipe")

	if got := annotateWriteErrors(nil, &trackedWriter{err: errors.New("x")}); got != nil {
		t.Errorf("nil run error must stay nil, got %v", got)
	}
	if got := annotateWriteErrors(base, &trackedWriter{name: "ok"}, nil); got != base {
		t.Errorf("no writer error: got %v, want unchanged", got)
	}

	got := annotateWriteErrors(base, &trackedWriter{name: "events file /x/q.json", err: errors.New("disk gone")})
	if !errors.Is(got, base) {
		t.Errorf("annotated error must still wrap the original: %v", got)
	}
	if !strings.Contains(got.Error(), "events file /x/q.json") || !strings.Contains(got.Error(), "disk gone") {
		t.Errorf("annotation should name the writer and its error, got %q", got)
	}
}

// A writer that fails mid-stream makes the child die on SIGPIPE with nothing on
// stderr — the exact shape of the original report. The annotation must name it.
func TestBrokenWriterSurfacesAsAnnotatedSigpipe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SIGPIPE semantics are Unix-only")
	}
	cmd := exec.Command("sh", "-c", "head -c 5000000 /dev/zero")
	tw := &trackedWriter{name: "events file", w: failingWriter{errors.New("write refused")}}
	cmd.Stdout = io.MultiWriter(tw)
	runErr := annotateWriteErrors(cmd.Run(), tw)
	if runErr == nil {
		t.Fatal("expected the command to fail")
	}
	if !strings.Contains(runErr.Error(), "write refused") {
		t.Errorf("error should carry the writer failure, got %q", runErr)
	}
}

func TestNewEventsFileIsOutsideWorkingDir(t *testing.T) {
	name, err := NewEventsFile()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(name) }()
	if _, err := os.Stat(name); err != nil {
		t.Fatalf("events file should exist: %v", err)
	}
	if filepath.Dir(name) != filepath.Clean(os.TempDir()) {
		t.Errorf("events file %q should live in the OS temp dir %q", name, os.TempDir())
	}
}
