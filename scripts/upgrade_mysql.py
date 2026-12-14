"""MySQL deployment transport. Both adapters use one non-reconnecting session."""

import os
import re
import secrets
import subprocess
import tempfile
from pathlib import Path
from urllib.parse import parse_qsl


class UpgradeError(Exception):
    pass


def docker(*args):
    sudo = ["sudo", "-n"] if os.getenv("LOOPFORGE_DOCKER_USE_SUDO") == "1" else []
    return sudo + ["docker", *args]


def compose(*args):
    return docker("compose", "--profile", "platform", *args)


def client_args():
    # Parse only known DSN forms. Never pass the DSN/password in argv or
    # silently downgrade a TLS connection to a plaintext one.
    dsn = os.getenv("AGENTFLOW_MYSQL_DSN", "")
    match = re.fullmatch(r"([\w.-]+)(?::(.*))?@(tcp|unix)\(([^)]+)\)/([A-Za-z0-9_]+)(?:\?(.*))?", dsn)
    if not match:
        raise UpgradeError("Set AGENTFLOW_MYSQL_DSN to a tcp(host:port) or unix(/path) MySQL DSN.")
    user, password, network, address, database, query = match.groups()
    args = ["--no-defaults", "--user=" + user]
    if network == "tcp":
        host, _, port = address.rpartition(":")
        if not host or not port.isdigit() or not 0 < int(port) < 65536:
            raise UpgradeError("A TCP DSN must include a host and port.")
        args.extend(["--protocol=TCP", "--host=" + host.strip("[]"), "--port=" + port])
    else:
        if not address.startswith("/"):
            raise UpgradeError("The MySQL socket path must be absolute.")
        args.extend(["--protocol=SOCKET", "--socket=" + address])
    for key, value in parse_qsl(query or "", keep_blank_values=True):
        if key == "tls" and value == "true":
            args.append("--ssl-mode=VERIFY_IDENTITY")
            if os.getenv("LOOPFORGE_MYSQL_CA"):
                args.append("--ssl-ca=" + os.environ["LOOPFORGE_MYSQL_CA"])
        elif key == "tls" and value == "false":
            args.append("--ssl-mode=DISABLED")
        elif key not in {"parseTime", "charset", "loc", "timeout", "readTimeout", "writeTimeout"}:
            raise UpgradeError("Unsupported MySQL DSN option. See docs/upgrade-runtime.zh-CN.md.")
    return args, database, password or ""


def mysql_client(use_compose, dump=False):
    executable = "mysqldump" if dump else "mysql"
    opts = (["--single-transaction", "--quick", "--no-tablespaces", "--hex-blob",
             "--set-gtid-purged=OFF"] if dump else
            ["--batch", "--skip-column-names", "--skip-reconnect", "--skip-force",
             "--binary-mode", "--unbuffered", "--default-character-set=utf8mb4", "--connect-timeout=15"])
    if use_compose:
        command = 'MYSQL_PWD="$MYSQL_PASSWORD" exec ' + " ".join([executable, "--no-defaults", *opts, "-u", "loopforge", "loopforge"])
        return compose("exec", "-T", "mysql", "sh", "-c", command), None
    args, database, password = client_args()
    env = dict(os.environ, MYSQL_PWD=password, MYSQL_TEST_LOGIN_FILE=os.devnull)
    env.pop("AGENTFLOW_MYSQL_DSN", None)
    return [executable, *args, *opts, database], env


def backup(use_compose, label, directory):
    cmd, env = mysql_client(use_compose, dump=True)
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    root = Path(tempfile.mkdtemp(prefix="loopforge-before-" + label + ".", dir=str(directory)))
    temporary = root / "loopforge.sql.partial"
    try:
        with open(os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "wb") as target:
            subprocess.run(cmd, env=env, stdout=target, check=True)
            target.flush()
            os.fsync(target.fileno())
            if target.tell() == 0:
                raise UpgradeError("Empty database backup.")
        final = temporary.with_suffix("")
        temporary.rename(final)
    except (OSError, subprocess.CalledProcessError, UpgradeError) as error:
        if temporary.exists():
            temporary.unlink()
        root.rmdir()
        raise UpgradeError("Database backup failed. Fix the error and retry with all writers stopped.") from error
    print("Saved the database backup at %s." % final.resolve())


class Session:
    def __init__(self, use_compose, lock_timeout):
        self.use_compose = use_compose
        self.lock_timeout = lock_timeout

    def __enter__(self):
        args, env = mysql_client(self.use_compose)
        self.proc = subprocess.Popen(args, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        try:
            lock = "SHA2(CONCAT('lf:upgrade:',DATABASE()),256)"
            if self.sql("SELECT GET_LOCK(%s,%d);" % (lock, self.lock_timeout)) != ["1"]:
                raise UpgradeError("Database upgrade lock unavailable. Wait for the other upgrader to finish.")
            return self
        except BaseException:
            self.close()
            raise

    def close(self):
        # A disconnect releases the session lock, even after an SQL failure.
        try:
            self.proc.stdin.close()
        except BrokenPipeError:
            pass
        self.proc.stdout.close()
        self.proc.wait()

    def __exit__(self, *_):
        self.close()

    def sql(self, script):
        marker = "lf_result_" + secrets.token_hex(16)
        query = script + "\nSELECT '" + marker + "';\n"
        rows = []
        try:
            self.proc.stdin.write(query.encode())
            self.proc.stdin.flush()
            for raw in self.proc.stdout:
                line = raw.rstrip(b"\r\n").decode("utf-8", errors="replace")
                if line == marker:
                    return rows
                if "skill_md_path_collision" in line or "body_exceeds_10_mib" in line:
                    print(line, flush=True)
                rows.append(line)
        except BrokenPipeError:
            pass
        raise UpgradeError("MySQL stopped before confirming the operation. Check the SQL error or connection.")
