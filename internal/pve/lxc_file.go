package pve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
)

// Positional arguments stay separate from the script. Publish only a complete
// verified file, using a hard link for exclusive creation even under contention.
const receiveFile = `set -eu
umask 077
dst=$1
tmp=$(mktemp "$dst.pve.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
cat > "$tmp"
sum=$(sha256sum < "$tmp")
[ "${sum%% *}" = "$2" ] || exit 65
if [ "$3" = true ]; then
  [ ! -L "$dst" ] && { [ ! -e "$dst" ] || [ -f "$dst" ]; } || exit 66
  mv -fT "$tmp" "$dst"
else
  ln -T "$tmp" "$dst" || exit 67
fi
printf '%s' "$2"`

type FileOptions struct {
	Node, Remote, Local, Expected string
	Pull, Overwrite               bool
}

func fileDigest(f *os.File) (string, int64, error) {
	if _, err := f.Seek(0, 0); err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func (s *LXCExecService) Transfer(ctx context.Context, id int, o FileOptions) (r output.FileResult, err error) {
	r = output.FileResult{VMID: id, Operation: "push", Destination: o.Remote, Status: "failed"}
	if o.Pull {
		r.Operation = "pull"
		r.Destination = o.Local
	}
	if !path.IsAbs(o.Remote) || o.Remote == "/" || path.Clean(o.Remote) != o.Remote || o.Local == "" {
		return r, fmt.Errorf("%w: specify a local file and a clean absolute container file path", ErrInvalid)
	}
	if o.Expected != "" {
		b, e := hex.DecodeString(o.Expected)
		if e != nil || len(b) != sha256.Size {
			return r, fmt.Errorf("%w: invalid SHA-256", ErrInvalid)
		}
	}
	guest, e := s.guests.resolve(ctx, id, o.Node)
	if e != nil {
		return r, e
	}
	r.Node = guest.Row().Node
	if e = requireSSHNodeBinding(s.sshNode, r.Node, id, "file transfer"); e != nil {
		return r, e
	}
	run := func(script string, in io.Reader, out io.Writer, args ...string) (string, error) {
		a := []string{"exec", fmt.Sprint(id), "--", "sh", "-c", script, "pve", o.Remote}
		res, e := s.runner.Run(ctx, in, out, nil, "pct", append(a, args...)...)
		if e != nil {
			return "", e
		}
		if script == receiveFile {
			switch res.ExitCode {
			case 65:
				return "", fmt.Errorf("%w: remote SHA-256 mismatch", ErrInvalid)
			case 66, 67:
				return "", fmt.Errorf("%w: destination rejected or exclusive creation failed", ErrInvalid)
			}
		}
		if res.ExitCode != 0 {
			return "", fmt.Errorf("container file operation exited with code %d", res.ExitCode)
		}
		return strings.TrimSpace(res.Stdout), nil
	}
	matches := func() bool { return o.Expected == "" || strings.EqualFold(r.SHA256, o.Expected) }
	if !o.Pull {
		f, e := os.Open(o.Local)
		if e != nil {
			return r, e
		}
		defer f.Close()
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() {
			return r, fmt.Errorf("%w: source must be a regular file", ErrInvalid)
		}
		r.SHA256, r.Bytes, e = fileDigest(f)
		if e != nil {
			return r, e
		}
		if !matches() {
			return r, errors.New("local SHA-256 mismatch")
		}
		if _, e = f.Seek(0, 0); e != nil {
			return r, e
		}
		sum, e := run(receiveFile, f, nil, r.SHA256, fmt.Sprint(o.Overwrite))
		if errors.Is(e, ErrInvalid) {
			return r, e
		}
		if e != nil || sum != r.SHA256 {
			r.Status = "unknown"
			return r, fmt.Errorf("%w: upload not confirmed (%v); check destination before retry", ErrUncertain, e)
		}
	} else {
		sum, e := run(`set -eu; test -f "$1"; test ! -L "$1"; sha256sum < "$1"`, nil, nil)
		if e != nil {
			return r, e
		}
		f, e := os.CreateTemp(filepath.Dir(o.Local), ".pve-*")
		if e != nil {
			return r, e
		}
		defer os.Remove(f.Name())
		defer f.Close()
		if _, e = run(`set -eu; test -f "$1"; test ! -L "$1"; cat < "$1"`, nil, ssh.StreamOnly{Writer: f}); e != nil {
			return r, e
		}
		r.SHA256, r.Bytes, e = fileDigest(f)
		if e != nil {
			return r, e
		}
		if !matches() || strings.SplitN(sum, " ", 2)[0] != r.SHA256 {
			return r, errors.New("download SHA-256 mismatch")
		}
		if e = f.Close(); e != nil {
			return r, e
		}
		if o.Overwrite {
			e = os.Rename(f.Name(), o.Local)
		} else {
			e = os.Link(f.Name(), o.Local)
		}
		if e != nil {
			return r, e
		}
	}
	r.Verified = true
	r.Status = "succeeded"
	return r, nil
}
