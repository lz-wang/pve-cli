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
    return dict(node=node, path=path, exists=exists, resolved_parent=parent,
                source=m['source'], mountpoint=m['target'], fstype=m['fstype'],
                uuid=m['uuid'] or '', size=fs.f_blocks * unit,
                used=(fs.f_blocks - fs.f_bfree) * unit, available=fs.f_bavail * unit,
                read_only=bool(fs.f_flag & os.ST_RDONLY),
                is_root_filesystem=s.st_dev == os.stat('/').st_dev,
                uid=s.st_uid, gid=s.st_gid, mode='%04o' % stat.S_IMODE(s.st_mode),
                kind='directory' if stat.S_ISDIR(s.st_mode) else 'other')


def walk(path):
    fd = os.open('/', os.O_DIRECTORY)
    parent = '/'
    for name in path.split('/')[1:]:
        if not name:
            continue
        if name in ('.', '..'):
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


def main():
    if op == 'list':
        return filesystems()
    if op == 'stat':
        path = args['path']
        fd, parent, exists = walk(path)
        return inspect(fd, path, parent, exists, mounts())
    sys.exit(41)


print(json.dumps(main()))
