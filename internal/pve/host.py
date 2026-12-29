"""Fixed SSH helper. Receives JSON arguments. No user-supplied shell code."""
import json
import os
import socket
import stat
import subprocess
import sys

node, op, args = sys.argv[1:]
args = json.loads(args)
if socket.gethostname().split('.')[0] != node:
    sys.exit(40)


def run(*argv):
    return subprocess.check_output(argv, text=True, stdin=subprocess.DEVNULL)


def mounts():
    raw = run('/usr/bin/findmnt', '-Jlb', '-o', 'ID,TARGET,SOURCE,FSTYPE,UUID')
    return {int(m['id']): m for m in json.loads(raw)['filesystems']}


def mount_id(fd):
    with open('/proc/self/fdinfo/%d' % fd) as info:
        return next(int(x.split()[1]) for x in info if x.startswith('mnt_id:'))


def inspect(fd, path, parent, exists, table):
    m = table[mount_id(fd)]
    s = os.fstat(fd)
    fs = os.fstatvfs(fd)
    unit = fs.f_frsize
    return dict(inode=s.st_ino, mount_id=int(m["id"]), node=node, path=path, exists=exists, resolved_parent=parent,
                source=m['source'], mountpoint=m['target'], fstype=m['fstype'],
                uuid=m['uuid'] or '', size=fs.f_blocks * unit,
                used=(fs.f_blocks - fs.f_bfree) * unit, available=fs.f_bavail * unit,
                read_only=bool(fs.f_flag & os.ST_RDONLY),
                is_root_filesystem=s.st_dev == os.stat('/').st_dev,
                uid=s.st_uid, gid=s.st_gid, mode='%04o' % stat.S_IMODE(s.st_mode),
                kind='directory' if stat.S_ISDIR(s.st_mode) else 'other')


def walk(path, trusted=False):
    fd = os.open('/', os.O_DIRECTORY)
    parent = '/'
    for name in path.split('/')[1:]:
        if not name:
            continue
        if name in ('.', '..'):
            sys.exit(41)
        if trusted:
            parent_stat = os.fstat(fd)
            if parent_stat.st_uid != 0 or parent_stat.st_mode & 0o022:
                sys.exit(41)
        try:
            child = os.open(name, os.O_NOFOLLOW | os.O_PATH, dir_fd=fd)
        except FileNotFoundError:
            return fd, parent, False
        s = os.fstat(child)
        if stat.S_ISLNK(s.st_mode):
            sys.exit(41)
        os.close(fd)
        fd = child
        parent = os.path.join(parent, name)
    return fd, parent, True


def filesystems():
    table = mounts()
    rows = []
    for m in table.values():
        if m['fstype'] in ('sysfs','proc','devpts','cgroup2','securityfs','autofs',
                           'debugfs','tracefs','pstore','configfs','mqueue','devtmpfs',
                           'hugetlbfs','fusectl','binfmt_misc','bpf','efivarfs'):
            continue
        path = m['target']
        fd = os.open(path, os.O_PATH)
        if mount_id(fd) == int(m['id']):
            rows.append(inspect(fd, path, path, True, table))
        os.close(fd)
    return rows


def identity(vmid):
    vmid = str(int(vmid))
    conf = run('/usr/sbin/pct', 'config', vmid, '--current', '1')
    lines = [x.partition(':')[2].strip() for x in conf.splitlines()
             if x.startswith('lxc.idmap:')]
    # pct output can differ across versions. Compare custom lines with
    # the active local config. Ignore snapshots and pending sections.
    with open('/etc/pve/local/lxc/%s.conf' % vmid) as file:
        raw = file.read().split('\n[', 1)[0].splitlines()
    configured = [x.partition(':')[2].strip() for x in raw if x.startswith('lxc.idmap:')]
    if configured != lines or any(x.startswith('lxc.include:') for x in raw):
        sys.exit(45)
    data = dict(custom=lines, unprivileged='unprivileged: 1' in conf.splitlines())
    state = run('/usr/sbin/pct', 'status', vmid).strip()
    if state not in ('status: running', 'status: stopped'):
        sys.exit(45)
    if state == 'status: running':
        pid = int(run('/usr/bin/lxc-info', '-n', vmid, '-pH'))
        data['runtime'] = []
        for kind in ('uid', 'gid'):
            with open('/proc/%d/%s_map' % (pid, kind)) as f:
                data['runtime'].extend(kind[0] + ' ' + x.strip() for x in f)
    return data


def checked_path(a, create=False):
    if os.geteuid() != 0:
        sys.exit(44)
    p = a['Path']
    fd, parent, exists = walk(p, trusted=True)
    info = inspect(fd, p, parent, exists, mounts())
    if not exists and (not create or os.path.dirname(p) != parent):
        sys.exit(41)
    if (info['mountpoint'] != a['Mount'] or info['is_root_filesystem']
            or info['read_only'] or info['kind'] != 'directory'
            or (a['UUID'] and info['uuid'] != a['UUID'])):
        sys.exit(42)
    if (info['inode'], info['mount_id'], exists) != (a['Inode'], a['MountID'], a['Exists']):
        sys.exit(43)
    return fd


def directory(a):
    fd = checked_path(a, create=a['Create'])
    if a['VMID'] and identity(a['VMID']) != a['Identity']:
        sys.exit(43)
    if a['Create']:
        if a['Exists']:
            sys.exit(43)
        name = os.path.basename(a['Path'])
        os.mkdir(name, 0o700, dir_fd=fd)
        fd = os.open(name, os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
    else:
        # Reopen the pinned O_PATH directory for fchown and fchmod.
        fd = os.open('.', os.O_DIRECTORY, dir_fd=fd)
        s = os.fstat(fd)
        if [s.st_uid, s.st_gid, stat.S_IMODE(s.st_mode)] != a['Before']:
            sys.exit(43)
    if mount_id(fd) != a['MountID']:
        sys.exit(1)
    os.fchown(fd, a['UID'], a['GID'])
    os.fchmod(fd, int(a['Mode'], 8))
    return True


def bind(a):
    vmid = str(int(a['VMID']))
    if os.geteuid() != 0:
        sys.exit(44)
    if run('/usr/sbin/pct', 'status', vmid).strip() != 'status: stopped':
        sys.exit(43)
    if a['Value']:
        checked_path(a)
        change = ['--' + a['Slot'], a['Value']]
    else:
        change = ['--delete', a['Slot']]
    result = subprocess.run(['/usr/sbin/pct', 'set', vmid, '--digest', a['Digest'], *change],
                            stdin=subprocess.DEVNULL, capture_output=True)
    if result.returncode:
        if b'digest' in result.stderr or b'modified' in result.stderr:
            sys.exit(43)
        sys.exit(1)
    return True


def live_mount(vmid, target, source, readonly):
    pid = int(run('/usr/bin/lxc-info', '-n', str(int(vmid)), '-pH'))
    fd, _, exists = walk(source)
    if not exists:
        return False
    with open('/proc/%d/mountinfo' % pid) as f:
        entries = [line.split() for line in f if line.split()[4] == target]
    if len(entries) != 1 or ('ro' in entries[0][5].split(',')) != readonly:
        return False
    # Never follow links from a container namespace into the host.
    root = os.open('/proc/%d/root' % pid, os.O_DIRECTORY)
    for name in target.split('/')[1:]:
        if name in ('', '.', '..'):
            return False
        root = os.open(name, os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=root)
    return os.path.samestat(os.fstat(root), os.fstat(fd))


def capabilities():
    def probe(*argv):
        try:
            return run(*argv)
        except (OSError, subprocess.CalledProcessError):
            return ''
    try:
        fs = bool(mounts())
    except (OSError, ValueError, subprocess.CalledProcessError):
        fs = False
    help_text = probe('/usr/sbin/pct', 'help', 'set', '--verbose')
    root = os.geteuid() == 0
    return {'SSH_DISK': bool(probe('/usr/bin/lsblk', '-J', '-o', 'NAME,TYPE')),
            'SSH_FILESYSTEM': fs, 'SSH_DIR_STAT': fs and hasattr(os, 'O_PATH'),
            'SSH_DIR_MANAGE': fs and root and os.mkdir in os.supports_dir_fd,
            'SSH_LXC_CONFIG': bool(probe('/usr/sbin/pct', 'help', 'config')),
            'SSH_LXC_BIND': fs and root and '--digest' in help_text and '--mp[n]' in help_text,
            'SSH_LXC_IDMAP': root and os.access('/usr/bin/lxc-info', os.X_OK)}


def main():
    if op == 'capabilities':
        return capabilities()
    if op == 'runtime':
        return live_mount(*args)
    if op == 'bind':
        return bind(args)
    if op == 'list':
        return filesystems()
    if op == 'stat':
        path = args['path']
        fd, parent, exists = walk(path)
        return inspect(fd, path, parent, exists, mounts())
    if op == 'identity':
        return identity(args)
    if op == 'directory':
        return directory(args)
    if op == 'preflight':
        checked_path(args, args['Create'])
        return True
    sys.exit(41)


print(json.dumps(main()))
