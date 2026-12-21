package pve

import (
	"bytes"
	"context"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

type fileShell struct{}

func (fileShell) Run(ctx context.Context, in io.Reader, out, stderr io.Writer, cmd string, a ...string) (ssh.Result, error) {
	c := exec.CommandContext(ctx, a[3], a[4:]...)
	c.Stdin = in
	var b bytes.Buffer
	if out == nil {
		out = &b
	}
	c.Stdout = out
	e := c.Run()
	return ssh.Result{Stdout: b.String()}, e
}
func TestFileRoundTrip(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux container tools")
	}
	_, s := newExecService(&fakeCommandRunner{})
	s.runner = fileShell{}
	d := t.TempDir()
	o := FileOptions{Local: filepath.Join(d, "input"), Remote: filepath.Join(d, "quoted ' file")}
	data := bytes.Repeat([]byte{0, 255, 10}, 14*1024*1024)
	if e := os.WriteFile(o.Local, data, 0600); e != nil {
		t.Fatal(e)
	}
	run := func(want bool) {
		t.Helper()
		r, e := s.Transfer(context.Background(), 101, o)
		if (e == nil) != want || r.Verified != want {
			t.Fatalf("%+v %v", r, e)
		}
	}
	run(true)
	run(false)
	o.Overwrite = true
	run(true)
	o.Overwrite = false
	o.Pull = true
	o.Local = filepath.Join(d, "out")
	run(true)
	b, e := os.ReadFile(o.Local)
	if e != nil || !bytes.Equal(b, data) {
		t.Fatal("binary mismatch")
	}
	o.Expected = "bad"
	run(false)
}

func TestUploadRejectionAndUncertainty(t *testing.T) {
	f := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(f, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	for code, want := range map[int]string{65: "failed", 66: "failed", 67: "failed", 1: "unknown", 0: "unknown"} {
		_, svc := newExecService(&fakeCommandRunner{result: ssh.Result{ExitCode: code}})
		r, err := svc.Transfer(context.Background(), 101, FileOptions{Local: f, Remote: "/tmp/data"})
		if err == nil || r.Status != want || r.Verified {
			t.Fatalf("%d: %+v %v", code, r, err)
		}
	}
}
