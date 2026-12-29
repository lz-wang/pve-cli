package pve

import (
	"os/exec"
	"strings"
	"testing"
)

// Exercise the actual embedded program with a synthetic host. No PVE,
// SSH, elevated privileges or filesystem changes are required.
func TestHostHelper(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python 3 unavailable")
	}
	code := strings.TrimSuffix(hostProgram, "print(json.dumps(main()))\n")
	test := `
from unittest.mock import patch, Mock
a = dict(VMID=100, Slot='mp0', Value='/mnt/test/app,mp=/data,backup=0',
         Digest='a'*40, Path='/mnt/test/app', Mount='/mnt/test',
         Exists=True, Inode=42, MountID=3, UUID='data')
def rejected(fn, expected):
    try:
        fn()
    except SystemExit as e:
        assert e.code == expected, e.code
    else:
        raise AssertionError('unexpected success')
info = dict(mountpoint='/mnt/test', read_only=False, is_root_filesystem=False,
            kind='directory', inode=42, mount_id=3, uuid='data')
with patch('os.geteuid',return_value=0), patch('__main__.walk',return_value=(8,a['Path'],True)), \
     patch('__main__.mounts',return_value={}), patch('__main__.inspect',return_value=info), \
     patch('__main__.run',return_value='status: stopped') as probe, patch('subprocess.run') as submit:
    submit.return_value.returncode=0
    assert bind(a)
    assert submit.call_args[0][0]==['/usr/sbin/pct','set','100','--digest','a'*40,'--mp0',a['Value']]
    info['is_root_filesystem']=True
    rejected(lambda:bind(a),42)
    info['is_root_filesystem']=False
    info['inode']=99
    rejected(lambda:bind(a),43)
    probe.return_value='status: running'
    rejected(lambda:bind(a),43)
    assert submit.call_count==1
    probe.return_value='status: stopped'
    a['Value']=''
    assert bind(a)
    assert submit.call_args[0][0][-2:]==['--delete','mp0']
    submit.return_value.returncode=1
    submit.return_value.stderr=b'configuration modified'
    rejected(lambda:bind(a),43)
with patch('__main__.checked_path',return_value=5), patch('os.mkdir') as mkdir, \
     patch('os.open',return_value=6), patch.object(os,'O_DIRECTORY',0,create=True), patch.object(os,'O_NOFOLLOW',0,create=True), patch('__main__.mount_id',return_value=3), \
     patch('os.fchown',create=True) as owner, patch('os.fchmod',create=True) as mode:
    assert directory(dict(a, Create=True,Exists=False,VMID=0,UID=100101,GID=100102,Mode='0700'))
    mkdir.assert_called_once_with('app',0o700,dir_fd=5)
    owner.assert_called_once_with(6,100101,100102)
    mode.assert_called_once_with(6,0o700)
with patch('os.open',return_value=7), patch('os.fstat',return_value=Mock(st_mode=stat.S_IFLNK)), \
     patch.object(os,'O_PATH',0,create=True), patch.object(os,'O_DIRECTORY',0,create=True), \
     patch.object(os,'O_NOFOLLOW',0,create=True):
    rejected(lambda:walk('/link/child'),41)
`
	cmd := exec.Command(python, "-I", "-B", "-")
	cmd.Stdin = strings.NewReader("import sys,socket\nsys.argv=['-',socket.gethostname().split('.')[0],'test','{}']\n" + code + test)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%s: %v", out, e)
	}
}
