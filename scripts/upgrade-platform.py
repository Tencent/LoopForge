"""Entrypoint for the detached official Compose upgrade worker."""
import fcntl
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile


OFFICIAL_REPO = 'https://github.com/Tencent/LoopForge.git'
TAG = re.compile(r'v(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}(?:\+[0-9]{8})?')


def output(*args):
    return subprocess.check_output(args, text=True).strip()


def platform_config(git, commit):
    compose_file = output(*git, 'show', commit + ':compose.yaml')
    config = json.loads(subprocess.check_output([
        'docker', 'compose', '--project-directory', os.getcwd(), '-f', '-',
        '--profile', 'platform', 'config', '--format', 'json',
    ], input=compose_file, text=True))
    return config['services']['platform']


def settings_match(config, container):
    # A host shell or --env-file may have overridden .env during installation.
    # Do not silently change the listen address, credentials or data directory.
    live = json.loads(output('docker', 'inspect', '--format', '{{json .}}', container))
    env = dict(entry.split('=', 1) for entry in live['Config']['Env'] if '=' in entry)
    if any(env.get(key) != value for key, value in config['environment'].items()):
        return False
    binds = {(m['Destination'], m['Source']) for m in live['Mounts'] if m['Type'] == 'bind'}
    expected_binds = {(v['target'], v['source']) for v in config.get('volumes', []) if v['type'] == 'bind'}
    missing = expected_binds - binds
    if missing:
        # From another container Docker Desktop reports VM paths for shared
        # files and for its proxy to the default host Docker socket.
        if output('docker', 'info', '--format', '{{.OperatingSystem}}') != 'Docker Desktop':
            return False
        desktop_binds = {
            (target, source[len('/host_mnt'):])
            for target, source in binds if source.startswith('/host_mnt/')
        }
        if ('/var/run/docker.sock', '/run/host-services/docker.proxy.sock') in binds:
            desktop_binds.add(('/var/run/docker.sock', '/var/run/docker.sock'))
        if not missing.issubset(desktop_binds):
            return False
    ports = {
        (key, p['HostIp'], p['HostPort'])
        for key, bindings in (live['HostConfig'].get('PortBindings') or {}).items()
        for p in bindings
    }
    expected = {
        (str(p['target']) + '/' + p['protocol'], p.get('host_ip', ''), str(p['published']))
        for p in config.get('ports', [])
    }
    return ports == expected


def upgrade(current_commit, target, container):
    if not TAG.fullmatch(target) or not Path('.git').is_dir() or not Path('.env').is_file():
        return 10
    # Keep checkout files, .env and database backups owned by the installer.
    # The socket group lets that user invoke Compose inside the helper.
    owner = Path('.git').stat()
    if os.getuid() == 0 and owner.st_uid != 0:
        os.setgroups([Path('/var/run/docker.sock').stat().st_gid])
        os.setgid(owner.st_gid)
        os.setuid(owner.st_uid)
    os.environ['HOME'] = tempfile.mkdtemp(prefix='loopforge-upgrade-')
    os.environ['GIT_TERMINAL_PROMPT'] = '0'
    local = Path('.local')
    local.mkdir(mode=0o700, exist_ok=True)
    with (local / 'compose-upgrade.lock').open('a') as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return 11
        # start.sh pull in the target release inherits and verifies this lock.
        os.dup2(lock.fileno(), 9)
        try:
            git = ['git', '-c', 'core.hooksPath=/dev/null']
            if output(*git, 'status', '--porcelain', '--untracked-files=no'):
                return 12
            if output('docker', 'compose', 'ps', '-q', 'platform') != container:
                return 10
            ref = 'refs/tags/' + target
            try:
                # The official tag wins over a stale local tag of the same name
                # (copied or migrated checkouts), which would otherwise reject
                # the update on every attempt.
                subprocess.run([*git, 'fetch', '--no-tags', OFFICIAL_REPO, '+'+ref+':'+ref], check=True, timeout=180)
                commit = output(*git, 'rev-parse', ref+'^{commit}')
            except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
                return 13
            # A default clone can be on main between releases. Only move it
            # forward along the official history, or retry an interrupted upgrade.
            head = output(*git, 'rev-parse', 'HEAD')
            if head != current_commit and subprocess.run([*git, 'merge-base', '--is-ancestor', head, commit]).returncode:
                return 12
            if not settings_match(platform_config(git, current_commit), container):
                return 10
            # Resolve the target with the same .env before touching the checkout.
            expected = 'ghcr.io/tencent/loopforge:' + target[1:].replace('+', '_')
            platform = platform_config(git, commit)
            if (platform['image'] != expected or platform.get('build') or
                    platform.get('environment', {}).get('AGENTFLOW_ISOLATED_IMAGE') != expected):
                return 10
            if subprocess.run([*git, 'checkout', '--detach', '--no-overwrite-ignore', commit]).returncode:
                return 12
            subprocess.run(['bash', 'start.sh', 'pull'], check=True, pass_fds=(9,))
            return 0
        finally:
            os.close(9)


if __name__ == '__main__':
    try:
        sys.exit(upgrade(*sys.argv[1:]))
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as exc:
        print(exc, file=sys.stderr)
        sys.exit(14)
