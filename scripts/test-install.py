import fcntl
import importlib.util
import hashlib
import io
import os
import pty
import select
import shlex
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from unittest.mock import patch


ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('install_address', ROOT / 'scripts/install-address.py')
address = importlib.util.module_from_spec(spec)
spec.loader.exec_module(address)
compose_spec = importlib.util.spec_from_file_location('install_compose', ROOT / 'scripts/install-compose.py')
compose_download = importlib.util.module_from_spec(compose_spec)
compose_spec.loader.exec_module(compose_download)


class InstallerTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        (self.root / 'scripts').mkdir()
        (self.root / 'migrations/seed').mkdir(parents=True)
        (self.root / 'migrations/postgres/seed').mkdir(parents=True)
        for name in ('install.sh', 'configure.sh', 'database.sh', 'docker-access.sh', 'load-env.sh', 'ghcr-mirror.sh', 'offline-images.sh', 'install-address.py', 'install-compose.py', 'install-observability-schema.sh', 'install-schema-extensions.sh', 'manual-migration-hints.sh'):
            shutil.copyfile(ROOT / 'scripts' / name, self.root / 'scripts' / name)
        shutil.copyfile(ROOT / 'start.sh', self.root / 'start.sh')
        for name in (
            '001_run_obs_generated_columns.sql',
            '033_generic_sop_mr_node.sql',
            '038_generic_sop_host_credentials.sql',
            '050_native_sandbox_inline_assets.sql',
            '057_loop_terminology.sql',
        ):
            (self.root / 'migrations' / name).write_text((ROOT / 'migrations' / name).read_text())
        artifact_migration = '054_run_artifacts_content_mediumtext.sql'
        shutil.copyfile(ROOT / 'migrations' / artifact_migration, self.root / 'migrations' / artifact_migration)
        (self.root / 'migrations/seed/001_test.sql').write_text('INSERT IGNORE INTO agents (id) VALUES (1);\n')
        shutil.copyfile(ROOT / 'migrations/postgres/001_baseline_extensions.sql', self.root / 'migrations/postgres/001_baseline_extensions.sql')
        for name in ('038_generic_sop_host_credentials.sql', '050_native_sandbox_inline_assets.sql', '057_loop_terminology.sql'):
            shutil.copyfile(ROOT / 'migrations/postgres' / name, self.root / 'migrations/postgres' / name)
        (self.root / 'migrations/postgres/seed/001_test.sql').write_text('INSERT INTO agents (id) VALUES (1) ON CONFLICT DO NOTHING;\n')
        (self.root / 'mock').mkdir()
        # The Docker group, sudo and Compose plugin cases exercise Linux. The
        # Docker Desktop case supplies its own Darwin response below.
        self.executable('uname', '#!/usr/bin/env bash\nif [[ "$1" == -s ]]; then echo Linux; else exec /usr/bin/uname "$@"; fi\n')
        self.executable('docker', '''#!/usr/bin/env bash
printf '%s %s\\n' "${MOCK_PRIVILEGED:-0}" "$*" >> "$MOCK_LOG"
if [[ "$1" == info ]]; then
  [[ "${MOCK_USER:-0}" == 0 || "${MOCK_PRIVILEGED:-0}" == 1 || "${MOCK_DIRECT:-0}" == 1 ]]
  exit
fi
if [[ "$*" == 'compose --profile platform '*'ps --all --quiet platform' ]]; then
  [[ -z "${MOCK_WORKSPACE_HOST:-}" ]] || echo container-to-upgrade
  exit 0
fi
if [[ "$1" == inspect && "${@: -1}" == container-to-upgrade ]]; then
  echo "$MOCK_WORKSPACE_HOST"
  exit 0
fi
if [[ "$*" == 'compose --profile platform '*'config --format json platform' ]]; then
  printf '{"services":{"mysql":{"image":"mysql:8.4"},"platform":{"image":"ghcr.io/example/target:next","environment":{"AGENTFLOW_BROWSER":"%s","AGENTFLOW_BROWSER_IMAGE":"%s"}}}}\\n' "${MOCK_BROWSER_ENABLED:-}" "${MOCK_BROWSER_OVERRIDE:-}"
  exit 0
fi
if [[ "$*" == 'compose --profile platform '*'config --images' ]]; then
  printf '%s\\n' mysql:8.4 ghcr.io/example/target:next mysql:8.4
  exit 0
fi
if [[ "$1" == image && "$2" == inspect && "$3" == --format ]]; then
  [[ "$5" == ghcr.io/example/target:next ]] || exit 1
  if [[ "$4" == *io.loopforge.browser-image* ]]; then
    printf '%s\\n' "${MOCK_BROWSER_IMAGE:-}"
  else
    printf '%s\\n' "${MOCK_SANDBOX_CATALOG:-}"
  fi
  exit 0
fi
if [[ "$1" == image && "$2" == inspect && "${MOCK_IMAGE_PRESENT:-0}" != 1 ]]; then exit 1; fi
if [[ "$1" == image && "$2" == pull && "${MOCK_BROWSER_PULL_FAIL:-0}" == 1 ]]; then exit 42; fi
if [[ "$1" == image && "$2" == save ]]; then printf 'image archive\\n'; exit 0; fi
if [[ "$1" == image && "$2" == load ]]; then cat > "$MOCK_LOG.loaded"; exit 0; fi
if [[ "$1" == pull && "${MOCK_PULL_FAIL:-0}" == 1 ]]; then exit 42; fi
if [[ "$1" == tag && "${MOCK_TAG_FAIL:-0}" == 1 ]]; then exit 1; fi
if [[ "$*" == 'compose version' && "${MOCK_COMPOSE_MISSING:-0}" == 1 && ! -f "$MOCK_COMPOSE_INSTALLED" ]]; then exit 1; fi
if [[ "$*" == *'ps --all --status running --status restarting --status paused --services platform' ]]; then
  case "${MOCK_MIGRATION_PLATFORM:-stopped}" in
    running) echo platform ;;
    error) exit 1 ;;
  esac
  exit 0
fi
if [[ "$*" == *'ps --status running'* ]]; then echo platform; fi
if [[ "$*" == *'config --format json'* ]]; then echo '{"services":{"platform":{"image":"mock/platform:1"}}}'; fi
if [[ "${MOCK_EXPIRE_AFTER_BUILD:-0}" == 1 && "$*" == *'build platform'* ]]; then touch "$MOCK_SUDO_EXPIRED_FILE"; fi
if [[ "$*" == *'exec -T mysql'* || "$*" == *'exec -T postgres'* ]]; then
  if [[ "$*" == *'count(*) from users'* ]]; then echo 0; exit 0; fi
  if [[ "$*" == *mysqldump* || "$*" == *pg_dump* ]]; then
    printf 'database backup\\n'
    [[ "${MOCK_BACKUP_FAILURE:-0}" != 1 ]]
    exit
  fi
  query=$(cat)
  if [[ "$query" == *'count(*) from users'* ]]; then echo 0; exit 0; fi
  printf '%s\n' "$query" >> "$MOCK_SQL_LOG"
  if [[ "$query" == *'information_schema.columns'* ]]; then printf '%s\n' "${MOCK_COLUMN_COUNT:-1}"; fi
  if [[ "$query" == 'SELECT COUNT(*) FROM information_schema.tables'* ]]; then
    printf '%s\\n' "${MOCK_LEGACY_SANDBOX_TABLES:-0}"
  fi
  if [[ "$query" == *'DROP TABLE'*'dockerfiles, environments;'* && "${MOCK_SANDBOX_MIGRATION_FAILURE:-0}" == 1 ]]; then
    exit 1
  fi
fi
''')
        self.executable('id', '#!/usr/bin/env bash\nif [[ "$1" == -u ]]; then echo "${MOCK_USER:-0}"; else /usr/bin/id "$@"; fi\n')
        self.executable('sudo', '''#!/usr/bin/env bash
[[ "${MOCK_SUDO_DENIED:-0}" != 1 ]] || exit 1
[[ -z "${MOCK_SUDO_EXPIRED_FILE:-}" || ! -e "$MOCK_SUDO_EXPIRED_FILE" ]] || exit 1
[[ "$1" == -n ]] && shift
export MOCK_PRIVILEGED=1
exec "$@"
''')
        self.environ = dict(os.environ, PATH=str(self.root / 'mock') + ':' + os.environ['PATH'], MOCK_LOG=str(self.root / 'docker.log'), MOCK_SQL_LOG=str(self.root / 'sql.log'), AGENTFLOW_HTTP_PORT='18765', LOOPFORGE_PUBLIC_URL='https://team.example.test', LOOPFORGE_BIND='0.0.0.0')
        for name in ('LOOPFORGE_DOCKER_USE_SUDO', 'LOOPFORGE_DATA_DIR', 'LOOPFORGE_IMAGE', 'COMPOSE_FILE', 'LOOPFORGE_BUILD_FROM_SOURCE', 'LOOPFORGE_PULL_POLICY', 'MIRROR', 'LOOPFORGE_DATABASE', 'MOCK_USER', 'MOCK_DIRECT', 'MOCK_SUDO_DENIED', 'MOCK_IMAGE_PRESENT', 'MOCK_PULL_FAIL', 'MOCK_TAG_FAIL', 'MOCK_MIRROR_GHCR', 'MOCK_MIRROR_NJU', 'MOCK_CURL_LOG'):
            self.environ.pop(name, None)
        self.environ.pop('MOCK_COLUMN_COUNT', None)
        self.environ.pop('MOCK_MIGRATION_PLATFORM', None)
        self.environ.pop('AGENTFLOW_PROJECT_CREDENTIAL_KEY', None)
        for name in ('MOCK_SANDBOX_CATALOG', 'MOCK_LEGACY_SANDBOX_TABLES', 'MOCK_BACKUP_FAILURE', 'MOCK_SANDBOX_MIGRATION_FAILURE'):
            self.environ.pop(name, None)

    def executable(self, name, contents):
        target = self.root / 'mock' / name
        target.write_text(contents)
        target.chmod(0o755)

    def shell(self):
        return os.environ.get('LOOPFORGE_TEST_BASH', 'bash')

    def bash32(self):
        candidates = []
        for name in ('LOOPFORGE_TEST_BASH32', 'LOOPFORGE_TEST_BASH'):
            value = os.environ.get(name)
            if value:
                candidates.append(value)
        candidates.append('/bin/bash')
        seen = set()
        for candidate in candidates:
            path = candidate if os.path.isabs(candidate) else shutil.which(candidate)
            if not path or path in seen:
                continue
            seen.add(path)
            version = subprocess.run([path, '-c', 'printf %s "${BASH_VERSINFO[0]}.${BASH_VERSINFO[1]}"'], capture_output=True, text=True)
            if version.returncode == 0 and version.stdout == '3.2':
                return path
        self.skipTest('Bash 3.2 is not available')

    def install(self, shell=None, **values):
        return subprocess.run([shell or self.shell(), 'scripts/install.sh'], cwd=self.root, env=dict(self.environ, **values), text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)

    def pull(self, db=None, **values):
        (self.root / '.env').touch()
        if db and 'LOOPFORGE_DATABASE=' not in (self.root / '.env').read_text():
            with (self.root / '.env').open('a') as env:
                env.write(f'LOOPFORGE_DATABASE={db}\n')
        return subprocess.run([self.shell(), 'start.sh', 'pull'], cwd=self.root,
            env=dict(self.environ, **values), text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)

    def test_pull_retains_the_existing_workspace_owner_across_recreates(self):
        for hostname in ('previous-platform', 'replacement-container'):
            result = self.pull(MOCK_WORKSPACE_HOST=hostname)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        owners = [line for line in (self.root / '.env').read_text().splitlines()
                  if line.startswith('LOOPFORGE_WORKSPACE_HOSTNAME=')]
        self.assertEqual(owners, ['LOOPFORGE_WORKSPACE_HOSTNAME=previous-platform'])

    def assert_success(self, result):
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('https://team.example.test', result.stdout)
        self.assertNotIn('running at http://127.0.0.1', result.stdout)

    def test_root_install_and_repeat_preserve_secrets(self):
        self.assert_success(self.install(MOCK_SANDBOX_CATALOG='inline', LOOPFORGE_DATABASE='mysql'))
        sql = (self.root / 'sql.log').read_text()
        self.assertIn('INSERT IGNORE', sql)
        self.assertNotIn('DROP TABLE IF EXISTS dockerfiles', sql)
        secrets = (self.root / '.env').read_text()
        self.assert_success(self.install())
        self.assertEqual((self.root / '.env').read_text(), secrets)
        self.assertEqual((self.root / '.env').stat().st_mode & 0o777, 0o600)

    def test_credential_key_generated_once_and_added_to_existing_env(self):
        import base64, re
        self.assert_success(self.install())
        env = self.root / '.env'
        match = re.search(r"^AGENTFLOW_CREDENTIAL_KEYS=k\d{6}:(\S+)$", env.read_text(), re.M)
        self.assertIsNotNone(match, env.read_text())
        self.assertEqual(len(base64.b64decode(match.group(1))), 32)
        # An installation from before chat Bots gains a key; an existing key is kept.
        env.write_text(''.join(l + '\n' for l in env.read_text().splitlines() if not l.startswith('AGENTFLOW_CREDENTIAL_KEYS=')))
        self.assert_success(self.install())
        first = env.read_text()
        self.assertEqual(first.count('AGENTFLOW_CREDENTIAL_KEYS='), 1)
        self.assert_success(self.install())
        self.assertEqual(env.read_text(), first)
        # Fork: a commented-out or empty line does not count as a key.
        kept = [l for l in first.splitlines() if not l.startswith('AGENTFLOW_CREDENTIAL_KEYS=')]
        for stale in ('# AGENTFLOW_CREDENTIAL_KEYS=old', 'AGENTFLOW_CREDENTIAL_KEYS='):
            env.write_text(''.join(l + '\n' for l in kept + [stale]))
            self.assert_success(self.install())
            self.assertIsNotNone(re.search(r"^AGENTFLOW_CREDENTIAL_KEYS=k\d{6}:\S+$", env.read_text(), re.M), stale)
        # Any non-empty active value is a configured key, as compose reads it:
        # nothing changes and the effective value stays the old one.
        import json, shutil, subprocess
        def effective():
            docker = shutil.which('docker')
            if not docker or subprocess.run([docker, 'compose', 'version'], capture_output=True).returncode:
                return None
            out = subprocess.run([docker, 'compose', '--env-file', str(env), '-f', str(ROOT / 'compose.yaml'), '--profile', 'postgres', '--profile', 'platform',
                                  'config', '--format', 'json'], cwd=ROOT, capture_output=True, text=True, timeout=120)
            self.assertEqual(out.returncode, 0, out.stderr)
            return json.loads(out.stdout)['services']['platform']['environment'].get('AGENTFLOW_CREDENTIAL_KEYS', '')
        for lines in (['export AGENTFLOW_CREDENTIAL_KEYS=k1:OLDKEY'], ['  AGENTFLOW_CREDENTIAL_KEYS=k1:OLDKEY'],
                      ["AGENTFLOW_CREDENTIAL_KEYS='k1:OLDKEY'"], ['AGENTFLOW_CREDENTIAL_KEYS=k1:OLDKEY # keep'],
                      ['AGENTFLOW_CREDENTIAL_KEYS=k1:OLDKEY', 'AGENTFLOW_CREDENTIAL_KEYS=']):
            with self.subTest(lines=lines):
                written = ''.join(l + '\n' for l in kept + lines)
                env.write_text(written)
                before = effective()
                self.assert_success(self.install())
                self.assertEqual(env.read_text(), written)
                self.assertEqual(effective(), before)
                if before is not None and len(lines) == 1:
                    self.assertEqual(before, 'k1:OLDKEY')
        compose = (ROOT / 'compose.yaml').read_text()
        for name in ('AGENTFLOW_CREDENTIAL_KEYS', 'AGENTFLOW_PUBLIC_URL', 'AGENTFLOW_BOT_WORKERS_ENABLED', 'AGENTFLOW_BOT_BODY_RETENTION_DAYS', 'AGENTFLOW_BOT_RECORD_RETENTION_DAYS'):
            self.assertIn(f'      {name}: ${{{name}:-', compose)

    def test_project_credential_key_is_generated_and_preserved(self):
        import base64
        result = self.install()
        self.assert_success(result)
        env = self.root / '.env'
        prefix = 'AGENTFLOW_PROJECT_CREDENTIAL_KEY='
        first = env.read_text()
        key, = [line[len(prefix):] for line in first.splitlines() if line.startswith(prefix)]
        self.assertEqual(len(base64.b64decode(key, validate=True)), 32)
        self.assertNotIn(key, result.stdout + result.stderr)
        self.assert_success(self.install())
        self.assertEqual(env.read_text(), first)

        old_env = '\n'.join(line for line in first.splitlines() if not line.startswith(prefix))
        env.write_text(old_env + '\n# ' + prefix + 'example\n')
        provided = base64.b64encode(bytes(32)).decode()
        self.assert_success(self.install(AGENTFLOW_PROJECT_CREDENTIAL_KEY=provided))
        self.assertIn(prefix + provided, env.read_text().splitlines())
        self.assert_success(self.install())
        self.assertIn(prefix + provided, env.read_text().splitlines())

    def test_non_root_without_docker_group_uses_sudo_everywhere(self):
        self.assert_success(self.install(MOCK_USER='1000'))
        lines = (self.root / 'docker.log').read_text().splitlines()
        operations = [line for line in lines if 'compose' in line]
        self.assertTrue(operations)
        self.assertTrue(all(line.startswith('1 ') for line in operations), operations)
        self.assertTrue(any('exec -T postgres' in line for line in operations))

    def test_non_root_with_direct_access_never_uses_sudo(self):
        self.assert_success(self.install(MOCK_USER='1000', MOCK_DIRECT='1', MOCK_SUDO_DENIED='1'))
        self.assertNotIn('1 compose', (self.root / 'docker.log').read_text())

    def test_noninteractive_without_sudo_fails_immediately(self):
        result = self.install(MOCK_USER='1000', MOCK_SUDO_DENIED='1')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('sudo -v', result.stderr)
        self.assertFalse((self.root / '.env').exists())

    def test_expired_sudo_after_build_has_actionable_error(self):
        result = self.install(MOCK_USER='1000', LOOPFORGE_BUILD_FROM_SOURCE='1', MOCK_EXPIRE_AFTER_BUILD='1', MOCK_SUDO_EXPIRED_FILE=str(self.root / 'sudo-expired'))
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('sudo -v', result.stderr)
        self.assertNotIn('up -d --no-build', (self.root / 'docker.log').read_text())

    def env_values(self):
        values = {}
        for line in (self.root / '.env').read_text().splitlines():
            key, _, value = line.partition('=')
            values[key] = ' '.join(shlex.split(value))
        return values

    def start(self, *args, **values):
        return subprocess.run(['bash', 'start.sh', *args], cwd=self.root, env=dict(self.environ, **values), text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)

    def test_new_install_defaults_to_postgres(self):
        self.assert_success(self.install())
        env = self.env_values()
        password = env['LOOPFORGE_DB_PASSWORD']
        self.assertEqual(env['LOOPFORGE_DATABASE'], 'postgres')
        self.assertEqual(env['LOOPFORGE_COMPOSE_DSN'], f'postgres://loopforge:{password}@postgres:5432/loopforge?sslmode=disable')
        self.assertEqual(env['AGENTFLOW_DATABASE_DSN'], f'postgres://loopforge:{password}@127.0.0.1:35432/loopforge?sslmode=disable')
        self.assertNotIn('AGENTFLOW_MYSQL_DSN', env)
        self.assertEqual(env['COMPOSE_PROFILES'], 'postgres')
        log = (self.root / 'docker.log').read_text()
        self.assertIn('compose --profile platform --profile postgres up -d --no-build --wait', log)
        self.assertNotIn('exec -T mysql', log)
        sql = (self.root / 'sql.log').read_text()
        # Baseline before seed, both from migrations/postgres; no MySQL script.
        self.assertLess(sql.index('ADD COLUMN IF NOT EXISTS adapter'), sql.index('ON CONFLICT DO NOTHING'))
        self.assertNotIn('INSERT IGNORE', sql)
        self.assertNotIn('python3-pip', sql)
        self.assertLess(log.index('up -d --no-build --wait'), log.index('exec -T postgres'))

    def test_mysql_install_keeps_the_mysql_schema_steps(self):
        self.assert_success(self.install(LOOPFORGE_DATABASE='mysql', MOCK_COLUMN_COUNT='0'))
        env = self.env_values()
        password = env['LOOPFORGE_DB_PASSWORD']
        self.assertEqual(env['LOOPFORGE_DATABASE'], 'mysql')
        self.assertEqual(env['LOOPFORGE_COMPOSE_DSN'], f'loopforge:{password}@tcp(mysql:3306)/loopforge')
        self.assertEqual(env['AGENTFLOW_DATABASE_DSN'], f'loopforge:{password}@tcp(127.0.0.1:33315)/loopforge')
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform mysql', log)
        self.assertIn('compose --profile platform --profile mysql up -d', log)
        self.assertNotIn('postgres', log)
        sql = (self.root / 'sql.log').read_text()
        self.assertIn('ALTER TABLE run_telemetry', sql)
        self.assertIn('INSERT IGNORE', sql)
        self.assertNotIn('UPDATE dockerfiles', sql)
        # 033 is replayed now; the hints check 037/038 and the Git token cutover.
        self.assertIn('JSON_ARRAY_APPEND', sql)
        self.assertIn("'$.Agents[4].prompt'", sql)
        self.assertIn("JSON_EXTRACT(payload, '$.Workflow.nodes[3]')", sql)
        self.assertIn("SHA2('github.com', 256)", sql)
        # Fork: legacy sandbox tables left behind (an upgrade without pull) are named.
        self.assertIn("table_schema = DATABASE() AND (table_name = 'dockerfiles' OR table_name = 'environments')", sql)

    def test_postgres_checks_only_the_038_manual_migration(self):
        self.assert_success(self.install())
        sql = (self.root / 'sql.log').read_text()
        self.assertNotIn('JSON_ARRAY_APPEND', sql)
        self.assertNotIn("'$.Agents[4].prompt'", sql)
        self.assertIn("payload::jsonb -> 'Workflow' -> 'nodes' -> 3", sql)
        self.assertIn("encode(sha256(convert_to('github.com', 'UTF8')), 'hex')", sql)
        self.assertIn("table_schema = current_schema() AND (table_name = 'dockerfiles' OR table_name = 'environments')", sql)
        # The MR roles' Git credential instructions are replayed on PostgreSQL too.
        self.assertIn('git credential fill', sql)

    def test_unknown_database_is_refused_before_creating_config(self):
        result = self.install(LOOPFORGE_DATABASE='sqlite')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('postgres or mysql', result.stderr)
        self.assertFalse((self.root / '.env').exists())

    def legacy_mysql_env(self):
        # The .env configure.sh wrote before PostgreSQL became the default.
        (self.root / '.env').write_text(
            "LOOPFORGE_DB_PASSWORD=legacypw\nLOOPFORGE_DB_ROOT_PASSWORD=legacyroot\nLOOPFORGE_MYSQL_PORT=33315\n"
            "COMPOSE_PROJECT_NAME=loopforge\nAGENTFLOW_HTTP_PORT=18765\n"
            "AGENTFLOW_MYSQL_DSN='loopforge:legacypw@tcp(127.0.0.1:33315)/loopforge'\nAGENTFLOW_SESSION_SECRET=legacysecret\n"
            f"AGENTFLOW_AUTH_REQUIRED=true\nLOOPFORGE_DATA_DIR={shlex.quote(str(self.root / 'data'))}\nLOOPFORGE_BIND=0.0.0.0\n"
            "LOOPFORGE_PUBLIC_URL=https://team.example.test\nLOOPFORGE_IMAGE=''\nAGENTFLOW_GITHUB_CLIENT_ID=''\n")
        (self.root / '.env').chmod(0o600)

    def test_existing_mysql_install_keeps_mysql(self):
        self.legacy_mysql_env()
        result = self.install(LOOPFORGE_DATABASE='postgres')
        self.assert_success(result)
        self.assertIn('Existing MySQL installation: keeping MySQL', result.stdout)
        env = self.env_values()
        self.assertEqual(env['LOOPFORGE_DATABASE'], 'mysql')
        self.assertEqual(env['LOOPFORGE_DB_PASSWORD'], 'legacypw')
        self.assertEqual(env['AGENTFLOW_SESSION_SECRET'], 'legacysecret')
        self.assertEqual(env['LOOPFORGE_COMPOSE_DSN'], 'loopforge:legacypw@tcp(mysql:3306)/loopforge')
        self.assertEqual(env['COMPOSE_PROFILES'], 'mysql')
        self.assertNotIn('AGENTFLOW_DATABASE_DSN', env)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform mysql', log)
        self.assertNotIn('postgres', log)
        config = (self.root / '.env').read_text()
        second = self.install()
        self.assert_success(second)
        self.assertNotIn('Existing MySQL installation', second.stdout)
        self.assertEqual((self.root / '.env').read_text(), config)

    def test_start_pull_on_an_existing_mysql_install_refreshes_mysql(self):
        self.legacy_mysql_env()
        result = self.start('pull')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('Existing MySQL installation: keeping MySQL', result.stdout)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('compose --profile platform --profile mysql pull --ignore-buildable --policy always', log)
        self.assertIn('exec -T mysql', log)
        self.assertNotIn('postgres', log)

    def test_editing_the_database_in_env_rewrites_only_the_dsns(self):
        self.assert_success(self.install())
        env = self.env_values()
        config = self.root / '.env'
        config.write_text(config.read_text().replace('LOOPFORGE_DATABASE=postgres', 'LOOPFORGE_DATABASE=mysql'))
        result = self.install()
        self.assert_success(result)
        self.assertIn('Updated .env: LOOPFORGE_COMPOSE_DSN, COMPOSE_PROFILES, AGENTFLOW_DATABASE_DSN', result.stdout)
        switched = self.env_values()
        self.assertEqual(switched['LOOPFORGE_DB_PASSWORD'], env['LOOPFORGE_DB_PASSWORD'])
        self.assertEqual(switched['AGENTFLOW_SESSION_SECRET'], env['AGENTFLOW_SESSION_SECRET'])
        self.assertTrue(switched['LOOPFORGE_COMPOSE_DSN'].endswith('@tcp(mysql:3306)/loopforge'))
        self.assertTrue(switched['AGENTFLOW_DATABASE_DSN'].endswith('@tcp(127.0.0.1:33315)/loopforge'))
        self.assertIn('platform mysql', (self.root / 'docker.log').read_text())

    def pinned_image(self):
        text = (ROOT / 'compose.yaml').read_text()
        import re
        return re.search(r'image:\s*\$\{LOOPFORGE_IMAGE:-([^}]+)\}', text).group(1).strip()

    def use_compose_file(self):
        shutil.copyfile(ROOT / 'compose.yaml', self.root / 'compose.yaml')

    def test_default_install_pulls_pinned_release(self):
        self.assert_success(self.install())
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('build platform', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertNotIn('LOOPFORGE_IMAGE=', (self.root / '.env').read_text())

    def test_offline_install_keeps_local_images_and_persists_setting(self):
        self.use_compose_file()
        browser = 'ghcr.io/example/target-browser:next'
        self.assert_success(self.install(LOOPFORGE_OFFLINE='1', MOCK_IMAGE_PRESENT='1', MOCK_BROWSER_IMAGE=browser))
        log = (self.root / 'docker.log').read_text()
        # Fork: the database profile starts with the platform.
        self.assertIn('compose --profile platform --profile postgres up -d --no-build --wait --wait-timeout 180 --pull never', log)
        self.assertIn(f'image inspect {browser}', log)
        self.assertNotIn('compose --profile platform pull', log)
        self.assertNotIn('image pull ', log)
        self.assertIn('LOOPFORGE_OFFLINE=1', (self.root / '.env').read_text().splitlines())

    def test_offline_install_reports_missing_images_before_starting(self):
        self.use_compose_file()
        result = self.install(LOOPFORGE_OFFLINE='1')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Offline image ghcr.io/example/target:next is missing', result.stderr)
        self.assertNotIn('up -d', (self.root / 'docker.log').read_text())

    def test_offline_source_request_preserves_release_configuration(self):
        self.use_compose_file()
        result = self.install(LOOPFORGE_OFFLINE='1', LOOPFORGE_BUILD_FROM_SOURCE='1', MOCK_IMAGE_PRESENT='1')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Offline installation uses the packaged release images', result.stderr)
        self.assertNotIn('COMPOSE_FILE=', (self.root / '.env').read_text())
        self.assertNotIn('build platform', (self.root / 'docker.log').read_text())

    def test_offline_install_reads_quoted_setting_before_installing_prerequisites(self):
        self.use_compose_file()
        (self.root / '.env').write_text('LOOPFORGE_OFFLINE="1" # air-gapped host\n')
        result = self.install(MOCK_COMPOSE_MISSING='1', LOOPFORGE_YES='0')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Install the Docker Compose plugin before starting the offline install', result.stderr)

    def test_export_and_load_archive_keep_named_images(self):
        self.use_compose_file()
        browser = 'ghcr.io/example/target:browser-next'
        env = dict(self.environ, MOCK_IMAGE_PRESENT='1', MOCK_BROWSER_IMAGE=browser)
        command = [self.shell(), 'start.sh']
        save = subprocess.run(command + ['export-images', 'offline.tar'], cwd=self.root, env=env, text=True, capture_output=True, timeout=15)
        self.assertEqual(save.returncode, 0, save.stdout + save.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertIn(f'image save ghcr.io/example/target:next mysql:8.4 {browser}', log)
        self.assertEqual((self.root / 'offline.tar').read_text(), 'image archive\n')
        load = subprocess.run(command + ['load-images', 'offline.tar'], cwd=self.root, env=env, text=True, capture_output=True, timeout=15)
        self.assertEqual(load.returncode, 0, load.stdout + load.stderr)
        self.assertEqual((self.root / 'docker.log.loaded').read_text(), 'image archive\n')

    def test_mirror_host_replaces_ghcr_and_tags_the_pinned_name(self):
        self.use_compose_file()
        image = self.pinned_image()
        for mirror_env, host in (('GHCR.NJU.EDU.CN', 'ghcr.nju.edu.cn'), ('mirror.example.test:5000', 'mirror.example.test:5000')):
            with self.subTest(host=host):
                if (self.root / 'docker.log').exists():
                    (self.root / 'docker.log').unlink()
                mirror = host + '/' + image[len('ghcr.io/'):]
                self.assert_success(self.install(MIRROR=mirror_env))
                log = (self.root / 'docker.log').read_text()
                self.assertLess(log.index(f'pull {mirror}'), log.index(f'tag {mirror} {image}'))
                self.assertLess(log.index(f'tag {mirror} {image}'), log.index('pull --policy missing platform postgres'))
                self.assertNotIn('MIRROR=', (self.root / '.env').read_text())

    def test_mirror_keeps_a_local_image(self):
        self.use_compose_file()
        result = self.install(MIRROR='ghcr.nju.edu.cn', MOCK_IMAGE_PRESENT='1')
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertIn('Using local image', result.stdout)

    def test_install_and_upgrade_prefetch_browser_through_the_mirror(self):
        self.use_compose_file()
        browser = 'ghcr.io/example/target:browser-next'
        mirror_browser = 'mirror.example.test/example/target:browser-next'
        log_path = self.root / 'docker.log'
        env = dict(MIRROR='mirror.example.test', MOCK_BROWSER_IMAGE=browser)
        self.assert_success(self.install(**env))
        install_log = log_path.read_text()
        log_path.unlink()
        upgrade = subprocess.run([self.shell(), 'start.sh', 'pull'], cwd=self.root,
                                 env=dict(self.environ, **env, MOCK_IMAGE_PRESENT='1'),
                                 text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(upgrade.returncode, 0, upgrade.stdout + upgrade.stderr)
        for log in (install_log, log_path.read_text()):
            pull = log.index(f'pull {mirror_browser}')
            tag = log.index(f'tag {mirror_browser} {browser}')
            self.assertLess(pull, tag)
            self.assertLess(tag, log.index('up -d --no-build'))
            self.assertNotIn(f'pull {browser}', log)

    def test_browser_prefetch_honors_disabled_and_explicit_images(self):
        self.use_compose_file()
        browser = 'registry.example.test/loopforge/browser:custom'
        log_path = self.root / 'docker.log'
        env = dict(MIRROR='mirror.example.test', MOCK_BROWSER_OVERRIDE=browser)
        self.assert_success(self.install(**env, MOCK_BROWSER_ENABLED='off'))
        self.assertNotIn(browser, log_path.read_text())
        log_path.unlink()
        self.assert_success(self.install(**env))
        self.assertIn(f'image pull {browser}', log_path.read_text())

    def test_unavailable_upstream_browser_image_can_be_retried_after_startup(self):
        browser = 'ghcr.io/example/target:browser-next'
        result = self.install(MIRROR='ghcr.io', MOCK_BROWSER_IMAGE=browser, MOCK_BROWSER_PULL_FAIL='1')
        self.assert_success(result)
        self.assertIn(f'Browser image {browser} is unavailable', result.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertLess(log.index(f'image pull {browser}'), log.index('up -d --no-build'))

    def test_mirror_always_refreshes_from_the_configured_host(self):
        self.use_compose_file()
        self.assert_success(self.install(MIRROR='mirror.example.test', LOOPFORGE_PULL_POLICY='always', MOCK_IMAGE_PRESENT='1'))
        log = (self.root / 'docker.log').read_text()
        image = self.pinned_image()
        mirror = 'mirror.example.test/' + image[len('ghcr.io/'):]
        self.assertIn(f'pull {mirror}', log)
        self.assertIn('pull --policy missing platform', log)
        self.assertIn('pull --policy always postgres', log)
        self.assertNotIn('pull --policy always platform', log)

    def test_upstream_mirror_host_keeps_the_direct_pull(self):
        self.use_compose_file()
        self.assert_success(self.install(MIRROR='ghcr.io'))
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn(' tag ', log)

    def mirror_probe_curl(self):
        self.executable('curl', r'''#!/usr/bin/env bash
printf '%s\n' "$*" >> "${MOCK_CURL_LOG:?}"
body=""
header_file=""
prev=""
url=""
for arg in "$@"; do
  case "$prev" in
    -o) body=$arg ;;
    -D) header_file=$arg ;;
  esac
  prev=$arg
  url=$arg
done
mode=ok
case "$url" in
  https://cdn.example.test/*) spec="${MOCK_MIRROR_GHCR:?}"; host=cdn.example.test ;;
  https://ghcr.nju.edu.cn/*) spec="${MOCK_MIRROR_NJU:?}"; host=ghcr.nju.edu.cn ;;
  https://ghcr.io/*) spec="${MOCK_MIRROR_GHCR:?}"; host=ghcr.io ;;
  *) printf 'unexpected %s\n' "$url" >&2; exit 1 ;;
esac
case "$spec" in
  timeout) exit 28 ;;
  fail) exit 22 ;;
  redirect:*) mode=redirect; spec=${spec#redirect:} ;;
  blobtimeout:*) mode=blobtimeout; spec=${spec#blobtimeout:} ;;
esac
digest=${spec#ok:}
seconds=${digest##*:}
digest=${digest%:*}
case "$url" in
  */token\?*)
    printf '%s' '{"token":"t"}' > "$body"
    printf 'HTTP/1.1 200 OK\r\n\r\n' > "$header_file"
    printf '200 %s 0.01\n' "$(wc -c < "$body")"
    ;;
  */blobs/*|https://cdn.example.test/*)
    if [[ "$mode" == blobtimeout && "$url" != https://cdn.example.test/* ]]; then exit 28; fi
    if [[ "$mode" == redirect && "$url" != https://cdn.example.test/* ]]; then
      : > "$body"
      printf 'HTTP/1.1 307 Temporary Redirect\r\nLocation: https://cdn.example.test/v2/blob\r\n\r\n' > "$header_file"
      printf '307 0 0.01\n'
      exit 0
    fi
    printf 'x' > "$body"
    printf 'HTTP/1.1 206 Partial Content\r\n\r\n' > "$header_file"
    printf '206 262144 %s\n' "$seconds"
    ;;
  */manifests/*)
    printf '%s' '{"schemaVersion":2,"layers":[{"digest":"sha256:layer","size":1048576}]}' > "$body"
    printf 'HTTP/1.1 200 OK\r\nDocker-Content-Digest: %s\r\n\r\n' "$digest" > "$header_file"
    printf '200 %s 0.01\n' "$(wc -c < "$body")"
    ;;
  */v2/)
    : > "$body"
    printf 'HTTP/1.1 401 Unauthorized\r\nWWW-Authenticate: Bearer realm="https://%s/token",service="%s"\r\n\r\n' "$host" "$host" > "$header_file"
    printf '401 0 0.01\n'
    ;;
  *)
    printf 'unhandled %s\n' "$url" >&2
    exit 1
    ;;
esac
''')

    DIGEST = 'sha256:' + ('ab' * 32)
    OTHER = 'sha256:' + ('cd' * 32)

    def probe_env(self, ghcr, nju):
        return {
            'MOCK_CURL_LOG': str(self.root / 'curl.log'),
            'MOCK_MIRROR_GHCR': ghcr,
            'MOCK_MIRROR_NJU': nju,
        }

    def timed(self, digest, seconds):
        return f'ok:{digest}:{seconds}'

    def test_explicit_mirror_does_not_probe(self):
        self.use_compose_file()
        self.executable('curl', '#!/usr/bin/env bash\nprintf \'%s\\n\' "$*" >> "$MOCK_CURL_LOG"\nexit 99\n')
        curl_log = self.root / 'curl.log'
        result = self.install(MIRROR='ghcr.nju.edu.cn', MOCK_CURL_LOG=str(curl_log))
        self.assert_success(result)
        self.assertFalse(curl_log.exists())
        self.assertIn('pull ghcr.nju.edu.cn/goodloris/loopforge:', (self.root / 'docker.log').read_text())
        self.assertNotIn('Fastest registry', result.stdout)

    def test_faster_nju_mirror_is_pulled_and_tagged(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env(self.timed(self.DIGEST, '0.40'), self.timed(self.DIGEST, '0.10')))
        self.assert_success(result)
        image = self.pinned_image()
        mirror = 'ghcr.nju.edu.cn/goodloris/loopforge@' + self.DIGEST
        log = (self.root / 'docker.log').read_text()
        self.assertLess(log.index(f'pull {mirror}'), log.index(f'tag {mirror} {image}'))
        self.assertNotIn('pull ghcr.nju.edu.cn/goodloris/loopforge:', log)
        self.assertIn('Fastest registry is ghcr.nju.edu.cn', result.stdout)
        self.assertIn('ghcr.io was', result.stdout)
        self.assertNotIn('MIRROR=', (self.root / '.env').read_text())

    def test_faster_ghcr_keeps_the_direct_pull(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env(self.timed(self.DIGEST, '0.10'), self.timed(self.DIGEST, '0.40')))
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertIn('Fastest registry is ghcr.io', result.stdout)

    def test_digest_mismatch_keeps_the_direct_pull(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env(self.timed(self.DIGEST, '0.40'), self.timed(self.OTHER, '0.05')))
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertIn('Registry digests differ; using ghcr.io', result.stdout)

    def test_both_mirrors_unreachable_keeps_the_direct_pull(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env('timeout', 'fail'))
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertIn('Could not verify the ghcr.io digest; using ghcr.io', result.stdout)

    def test_missing_official_digest_keeps_the_direct_pull(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env('timeout', self.timed(self.DIGEST, '0.20')))
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertIn('Could not verify the ghcr.io digest', result.stdout)

    def test_verified_mirror_wins_when_the_ghcr_sample_times_out(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env('blobtimeout:' + self.timed(self.DIGEST, '0.40'), self.timed(self.DIGEST, '0.10')))
        self.assert_success(result)
        self.assertIn('pull ghcr.nju.edu.cn/goodloris/loopforge@' + self.DIGEST, (self.root / 'docker.log').read_text())
        self.assertIn('ghcr.io timed out', result.stdout)

    def test_ghcr_blob_redirect_is_timed_without_sending_the_token(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env('redirect:' + self.timed(self.DIGEST, '0.10'), self.timed(self.DIGEST, '0.40')))
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        curl_log = (self.root / 'curl.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertIn('Fastest registry is ghcr.io', result.stdout)
        cdn = [line for line in curl_log.splitlines() if 'https://cdn.example.test/' in line]
        self.assertTrue(cdn, curl_log)
        self.assertNotIn('Authorization:', cdn[0])
        self.assertTrue(any('Authorization:' in line and '/blobs/' in line for line in curl_log.splitlines()))

    def test_auto_mirror_pull_failure_uses_ghcr(self):
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(**self.probe_env(self.timed(self.DIGEST, '0.40'), self.timed(self.DIGEST, '0.10')), MOCK_PULL_FAIL='1')
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull ghcr.nju.edu.cn/goodloris/loopforge@' + self.DIGEST, log)
        self.assertNotIn(' tag ', log)
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertIn('Could not pull', result.stdout)

    def test_bash32_cold_install_continues_when_the_image_is_missing(self):
        shell = self.bash32()
        self.use_compose_file()
        self.mirror_probe_curl()
        result = self.install(shell=shell, **self.probe_env('timeout', 'timeout'))
        self.assert_success(result)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('image inspect ', log)
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)

    def test_bash32_auto_pull_failure_falls_back(self):
        shell = self.bash32()
        self.assert_success(self.install(shell=shell))
        self.use_compose_file()
        self.mirror_probe_curl()
        (self.root / 'docker.log').unlink()
        result = subprocess.run(
            [shell, 'start.sh', 'pull'], cwd=self.root,
            env=dict(self.environ, **self.probe_env(self.timed(self.DIGEST, '0.40'), self.timed(self.DIGEST, '0.10')), MOCK_PULL_FAIL='1'),
            text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull ghcr.nju.edu.cn/goodloris/loopforge@' + self.DIGEST, log)
        self.assertNotIn(' tag ', log)
        self.assertIn('pull --ignore-buildable --policy always', log)
        self.assertIn('Could not pull', result.stdout)

    def test_local_image_skips_the_speed_test(self):
        self.use_compose_file()
        self.executable('curl', '#!/usr/bin/env bash\nprintf \'%s\\n\' "$*" >> "$MOCK_CURL_LOG"\nexit 99\n')
        curl_log = self.root / 'curl.log'
        result = self.install(MOCK_IMAGE_PRESENT='1', MOCK_CURL_LOG=str(curl_log))
        self.assert_success(result)
        self.assertFalse(curl_log.exists())
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)
        self.assertNotIn('Fastest registry', result.stdout)

    def test_start_pull_uses_the_faster_nju_mirror(self):
        self.assert_success(self.install())
        self.use_compose_file()
        self.mirror_probe_curl()
        (self.root / 'docker.log').unlink()
        result = subprocess.run(
            [self.shell(), 'start.sh', 'pull'], cwd=self.root,
            env=dict(self.environ, **self.probe_env(self.timed(self.DIGEST, '0.40'), self.timed(self.DIGEST, '0.10'))),
            text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        image = self.pinned_image()
        mirror = 'ghcr.nju.edu.cn/goodloris/loopforge@' + self.DIGEST
        log = (self.root / 'docker.log').read_text()
        self.assertIn(f'pull {mirror}', log)
        self.assertIn(f'tag {mirror} {image}', log)
        self.assertIn('pull --policy always postgres', log)
        self.assertNotIn('pull --ignore-buildable --policy always', log)
        self.assertIn('Fastest registry is ghcr.nju.edu.cn', result.stdout)

    def test_invalid_mirror_fails_before_pull(self):
        self.use_compose_file()
        for mirror in ('NJU', 'https://ghcr.nju.edu.cn', 'ghcr.nju.edu.cn/tencent'):
            with self.subTest(mirror=mirror):
                if (self.root / 'docker.log').exists():
                    (self.root / 'docker.log').unlink()
                result = self.install(MIRROR=mirror)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn('ghcr.nju.edu.cn', result.stderr)
                self.assertNotIn('pull --policy', (self.root / 'docker.log').read_text())

    def test_start_pull_without_mirror_is_unchanged(self):
        self.assert_success(self.install())
        (self.root / 'docker.log').unlink()
        result = subprocess.run([self.shell(), 'start.sh', 'pull'], cwd=self.root, env=self.environ, text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --ignore-buildable --policy always', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)

    def test_start_pull_configures_project_credential_key_once(self):
        import base64

        env = self.root / '.env'
        key_name = 'AGENTFLOW_PROJECT_CREDENTIAL_KEY'
        legacy = "COMPOSE_PROJECT_NAME=existing\nAGENTFLOW_SESSION_SECRET=existing-session\n"
        provided = base64.b64encode(bytes(32)).decode()
        scenarios = (
            ('missing', '', '', None),
            ('empty', f'{key_name}=\n', '', None),
            ('quoted empty', f'{key_name}="" # project key\n', '', None),
            ('provided', '', provided, provided),
            ('configured', f'{key_name}={provided}\n', '', provided),
        )
        for name, setting, override, expected in scenarios:
            with self.subTest(name=name):
                env.write_text(legacy + setting)
                env.chmod(0o600)
                result = self.pull(MIRROR='ghcr.io', AGENTFLOW_PROJECT_CREDENTIAL_KEY=override)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                configured = env.read_text()
                self.assertTrue(configured.startswith(legacy))
                entries = [line for line in configured.splitlines() if line.startswith(key_name + '=')]
                self.assertEqual(len(entries), 1)
                key = shlex.split(entries[0], comments=True)[0].split('=', 1)[1]
                self.assertEqual(len(base64.b64decode(key, validate=True)), 32)
                if expected is not None:
                    self.assertEqual(key, expected)
                self.assertNotIn(key, result.stdout + result.stderr)
                self.assertNotIn('LOOPFORGE_DATA_DIR=', configured)
                self.assertNotIn('AGENTFLOW_CREDENTIAL_KEYS=', configured)
                self.assertEqual(env.stat().st_mode & 0o777, 0o600)
                result = self.pull(MIRROR='ghcr.io')
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertEqual(env.read_text(), configured)

    def test_start_pull_reapplies_schema_extensions_after_containers_are_up(self):
        self.assert_success(self.install(LOOPFORGE_DATABASE='mysql'))
        (self.root / 'docker.log').unlink()
        result = subprocess.run([self.shell(), 'start.sh', 'pull'], cwd=self.root, env=dict(self.environ, MOCK_COLUMN_COUNT='0'), text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        log = (self.root / 'docker.log').read_text()
        sql = (self.root / 'sql.log').read_text()
        self.assertIn('Installed: run_telemetry.adapter', result.stdout)
        self.assertIn('Installed: run_logs.level', result.stdout)
        self.assertIn('ALTER TABLE run_telemetry', sql)
        self.assertIn('ALTER TABLE run_logs', sql)
        self.assertIn('INSERT IGNORE', sql)
        self.assertNotIn('DROP TABLE IF EXISTS dockerfiles', sql)
        self.assertNotIn('UPDATE dockerfiles', sql)
        # The 「发起 MR」 node of the code delivery LOOPs is replayed too, instead
        # of waiting for an operator to run migration 033 by hand.
        self.assertIn('JSON_ARRAY_APPEND', sql)
        self.assertIn('git credential fill', sql)
        self.assertLess(sql.index('JSON_ARRAY_APPEND'), sql.index('SET @new_mr_auth'))
        self.assertLess(sql.index('SET @new_mr_auth'), sql.index('-- Align shipped template names'))
        # Recreated containers come first; the old volume then gets the columns.
        self.assertLess(log.index('up -d --no-build --wait'), log.index('exec -T mysql'))

    def test_live_install_fixture_copies_every_replayed_migration(self):
        # test-install-live.sh runs install.sh from a trimmed copy of the repo,
        # so each migration the installer replays has to be in its copy list.
        replayed = set()
        for name in ('install-schema-extensions.sh', 'install-observability-schema.sh'):
            replayed.update(re.findall(r'migrations/(\d{3}_[\w-]+\.sql)', (ROOT / 'scripts' / name).read_text()))
        self.assertIn('057_loop_terminology.sql', replayed)
        live = (ROOT / 'scripts/test-install-live.sh').read_text()
        copy = re.search(r'^\s*cp (migrations/\d{3}_.*?)"\$fixture/migrations/"', live, re.M | re.S)
        self.assertIsNotNone(copy, 'test-install-live.sh no longer copies migrations into the fixture')
        copied = set(re.findall(r'migrations/(\d{3}_[\w-]+\.sql)', copy.group(1)))
        self.assertEqual(replayed - copied, set())

    def test_start_pull_migrates_legacy_sandboxes_before_startup(self):
        result = self.pull('mysql', MOCK_SANDBOX_CATALOG='inline', MOCK_LEGACY_SANDBOX_TABLES='2')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        log = (self.root / 'docker.log').read_text()
        steps = (
            'pull --ignore-buildable',
            'image inspect --format',
            'up -d --no-build --no-recreate --wait --wait-timeout 180 --pull never mysql',
            'stop platform',
            'mysqldump',
            'ps --all --status running',
            'up -d --no-build --wait --wait-timeout 180 --pull never',
        )
        offsets = [log.index(step) for step in steps]
        self.assertEqual(offsets, sorted(offsets))
        migration_start = log.index('exec -T mysql', offsets[-2])
        self.assertLess(migration_start, offsets[-1])
        sql = (self.root / 'sql.log').read_text()
        self.assertLess(sql.index('FROM information_schema.tables'), sql.index('DROP TABLE IF EXISTS dockerfiles'))
        self.assertLess(sql.index('DROP TABLE IF EXISTS dockerfiles'), sql.index('INSERT IGNORE'))
        backup, = (self.root / '.local').glob('loopforge-before-050.*/loopforge.sql')
        self.assertEqual(backup.read_text(), 'database backup\n')
        self.assertEqual(backup.stat().st_mode & 0o777, 0o600)

    def test_start_pull_migrates_legacy_sandboxes_on_postgres(self):
        result = self.pull('postgres', MOCK_SANDBOX_CATALOG='inline', MOCK_LEGACY_SANDBOX_TABLES='2')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        log = (self.root / 'docker.log').read_text()
        steps = ('up -d --no-build --no-recreate --wait --wait-timeout 180 --pull never postgres', 'stop platform', 'pg_dump', 'up -d --no-build --wait --wait-timeout 180 --pull never')
        offsets = [log.index(step) for step in steps]
        self.assertEqual(offsets, sorted(offsets))
        self.assertNotIn('mysqldump', log)
        sql = (self.root / 'sql.log').read_text()
        self.assertIn('WHERE table_schema = current_schema()', sql)
        self.assertIn((ROOT / 'migrations/postgres/050_native_sandbox_inline_assets.sql').read_text(), sql)
        self.assertNotIn('JSON_MERGE_PATCH', sql)
        backup, = (self.root / '.local').glob('loopforge-before-050.*/loopforge.sql')
        self.assertEqual(backup.stat().st_mode & 0o777, 0o600)

    def test_start_pull_skips_migration_for_legacy_images_and_current_schemas(self):
        for target, legacy_tables in (('', '2'), ('inline', '0')):
            with self.subTest(target=target, legacy_tables=legacy_tables):
                (self.root / 'docker.log').unlink(missing_ok=True)
                (self.root / 'sql.log').unlink(missing_ok=True)
                result = self.pull('mysql', MOCK_SANDBOX_CATALOG=target, MOCK_LEGACY_SANDBOX_TABLES=legacy_tables)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                log = (self.root / 'docker.log').read_text()
                self.assertNotIn('stop platform', log)
                self.assertNotIn('mysqldump', log)
                sql = (self.root / 'sql.log').read_text()
                self.assertEqual("table_name IN ('dockerfiles', 'environments')" in sql, target == 'inline')
                self.assertNotIn('DROP TABLE IF EXISTS dockerfiles', sql)
                self.assertIn('INSERT IGNORE', sql)

    def test_start_pull_keeps_platform_stopped_on_backup_or_migration_failure(self):
        for failure, message in (('MOCK_BACKUP_FAILURE', 'Database backup failed'), ('MOCK_SANDBOX_MIGRATION_FAILURE', 'Sandbox migration 050 failed')):
            with self.subTest(failure=failure):
                (self.root / 'docker.log').unlink(missing_ok=True)
                (self.root / 'sql.log').unlink(missing_ok=True)
                result = self.pull('mysql', MOCK_SANDBOX_CATALOG='inline', MOCK_LEGACY_SANDBOX_TABLES='1', **{failure: '1'})
                self.assertNotEqual(result.returncode, 0)
                self.assertIn(message, result.stderr)
                log = (self.root / 'docker.log').read_text()
                self.assertIn('stop platform', log)
                self.assertNotIn('up -d --no-build --wait', log)
                sql = (self.root / 'sql.log').read_text()
                self.assertNotIn('INSERT IGNORE', sql)
                has_backup = any((self.root / '.local').glob('loopforge-before-050.*'))
                self.assertEqual(has_backup, failure == 'MOCK_SANDBOX_MIGRATION_FAILURE')

        result = self.pull('mysql', MOCK_SANDBOX_CATALOG='inline', MOCK_LEGACY_SANDBOX_TABLES='1')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('Applied sandbox migration 050', result.stdout)
        self.assertEqual(len(list((self.root / '.local').glob('loopforge-before-050.*/loopforge.sql'))), 2)

    def test_start_pull_and_manual_sandbox_migration_share_an_upgrade_lock(self):
        (self.root / '.local').mkdir()
        with (self.root / '.local/compose-upgrade.lock').open('a') as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            pull = self.pull('mysql', MOCK_SANDBOX_CATALOG='inline', MOCK_LEGACY_SANDBOX_TABLES='2')
            migrate = subprocess.run([self.shell(), 'start.sh', 'migrate-sandboxes'], cwd=self.root,
                env=self.environ, text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        for result in (pull, migrate):
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('Could not lock the installation', result.stderr)
        self.assertFalse((self.root / 'sql.log').exists())

    def test_migrate_sandboxes_requires_a_stopped_platform(self):
        (self.root / '.env').write_text('LOOPFORGE_DATABASE=mysql\n')
        command = [self.shell(), 'start.sh', 'migrate-sandboxes']
        for state in ('running', 'error'):
            with self.subTest(platform=state):
                result = subprocess.run(command, cwd=self.root,
                    env=dict(self.environ, MOCK_MIGRATION_PLATFORM=state),
                    text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
                self.assertNotEqual(result.returncode, 0)
                if state == 'running':
                    self.assertIn('stop platform', result.stderr)
                self.assertFalse((self.root / 'sql.log').exists())

        result = subprocess.run([self.shell(), 'start.sh', 'stop', 'platform'],
            cwd=self.root, env=self.environ, text=True, capture_output=True,
            stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('stop platform', (self.root / 'docker.log').read_text())

        result = subprocess.run(command, cwd=self.root, env=self.environ,
            text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        migration = self.root / 'migrations/050_native_sandbox_inline_assets.sql'
        self.assertEqual((self.root / 'sql.log').read_text(), migration.read_text())

    def test_start_pull_names_the_migration_when_columns_cannot_be_checked(self):
        self.assert_success(self.install(LOOPFORGE_DATABASE='mysql'))
        result = subprocess.run([self.shell(), 'start.sh', 'pull'], cwd=self.root, env=dict(self.environ, MOCK_COLUMN_COUNT='?'), text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Could not inspect run_telemetry.adapter', result.stderr)
        self.assertIn('migrations/001_run_obs_generated_columns.sql', result.stderr)

    def test_start_pull_with_nju_mirror_does_not_contact_ghcr_for_platform(self):
        self.assert_success(self.install())
        self.use_compose_file()
        (self.root / 'docker.log').unlink()
        result = subprocess.run([self.shell(), 'start.sh', 'pull'], cwd=self.root, env=dict(self.environ, MIRROR='ghcr.nju.edu.cn'), text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        image = self.pinned_image()
        mirror = 'ghcr.nju.edu.cn/' + image[len('ghcr.io/'):]
        log = (self.root / 'docker.log').read_text()
        self.assertIn(f'pull {mirror}', log)
        self.assertIn(f'tag {mirror} {image}', log)
        self.assertIn('pull --policy always postgres', log)
        self.assertNotIn('pull --ignore-buildable --policy always', log)

    def test_mirror_uses_the_last_image_assignment_in_env(self):
        self.assert_success(self.install())
        self.use_compose_file()
        env = self.root / '.env'
        env.write_text(env.read_text() + 'LOOPFORGE_IMAGE=ghcr.io/example/ignored:1\nLOOPFORGE_IMAGE=ghcr.io/example/chosen:9\n')
        (self.root / 'docker.log').unlink()
        result = subprocess.run([self.shell(), 'start.sh', 'pull'], cwd=self.root, env=dict(self.environ, MIRROR='ghcr.nju.edu.cn'), text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull ghcr.nju.edu.cn/example/chosen:9', log)
        self.assertIn('tag ghcr.nju.edu.cn/example/chosen:9 ghcr.io/example/chosen:9', log)
        self.assertNotIn('example/ignored', log)
        self.assertNotIn('ghcr.nju.edu.cn/goodloris/loopforge', log)

    def test_failed_mirror_pull_does_not_retag_or_start(self):
        self.use_compose_file()
        result = self.install(MIRROR='ghcr.nju.edu.cn', MOCK_PULL_FAIL='1')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Could not pull', result.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull ghcr.nju.edu.cn/goodloris/loopforge:', log)
        self.assertNotIn(' tag ', log)
        self.assertNotIn('up -d --no-build', log)

    def test_failed_mirror_refresh_does_not_retag_a_cached_image(self):
        self.assert_success(self.install())
        self.use_compose_file()
        (self.root / 'docker.log').unlink()
        result = subprocess.run(
            [self.shell(), 'start.sh', 'pull'], cwd=self.root,
            env=dict(self.environ, MIRROR='ghcr.nju.edu.cn', MOCK_PULL_FAIL='1', MOCK_IMAGE_PRESENT='1'),
            text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('Could not pull', result.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull ghcr.nju.edu.cn/goodloris/loopforge:', log)
        self.assertNotIn(' tag ', log)
        self.assertNotIn('up -d --no-build', log)

    def test_failed_mirror_tag_stops_before_startup(self):
        self.use_compose_file()
        result = self.install(MIRROR='ghcr.nju.edu.cn', MOCK_TAG_FAIL='1')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Could not tag', result.stderr)
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull ghcr.nju.edu.cn/goodloris/loopforge:', log)
        self.assertIn(' tag ', log)
        self.assertNotIn('up -d --no-build', log)

    def test_source_build_ignores_nju_mirror(self):
        self.use_compose_file()
        self.assert_success(self.install(LOOPFORGE_BUILD_FROM_SOURCE='1', MIRROR='ghcr.nju.edu.cn'))
        log = (self.root / 'docker.log').read_text()
        self.assertIn('build platform', log)
        self.assertNotIn('ghcr.nju.edu.cn', log)

    def test_source_build_persists_dev_compose_file(self):
        self.assert_success(self.install(LOOPFORGE_BUILD_FROM_SOURCE='1'))
        self.assertIn('build platform', (self.root / 'docker.log').read_text())
        config = (self.root / '.env').read_text()
        self.assertEqual(config.count('COMPOSE_FILE='), 1)
        self.assertIn('COMPOSE_FILE=compose.yaml:compose.dev.yaml', config)
        (self.root / 'docker.log').unlink()
        self.assert_success(self.install())
        self.assertIn('build platform', (self.root / 'docker.log').read_text())

    def test_start_switches_source_build_back_to_release(self):
        self.assert_success(self.install(LOOPFORGE_BUILD_FROM_SOURCE='1'))
        (self.root / 'docker.log').unlink()
        result = subprocess.run([self.shell(), 'start.sh', 'release'], cwd=self.root, env=self.environ, text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assert_success(result)
        self.assertNotIn('COMPOSE_FILE=', (self.root / '.env').read_text())
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('build platform', log)

    def test_start_refuses_local_build(self):
        result = subprocess.run([self.shell(), 'start.sh', 'build'], cwd=self.root, env=self.environ, text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=15)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('./start.sh dev', result.stderr)

    def test_prebuilt_image_skips_build(self):
        self.assert_success(self.install(LOOPFORGE_IMAGE='registry.example.test/loopforge:tested'))
        log = (self.root / 'docker.log').read_text()
        self.assertIn('pull --policy missing platform postgres', log)
        self.assertNotIn('build platform', log)
        self.assertIn('--no-build --wait --wait-timeout 180', log)

    def test_missing_python_and_curl_are_installed_with_supported_package_managers(self):
        state = self.root / 'packages'
        state.mkdir()
        shell_env = self.root / 'package-env.sh'
        shell_env.write_text('''command() {
  if [[ "$1" == -v ]]; then
    case "$2" in
      python3|curl) [[ -e "$MOCK_PACKAGE_STATE/$2" ]] || return 1 ;;
      apt-get|dnf|yum) [[ "$2" == "$MOCK_PACKAGE_MANAGER" ]] || return 1 ;;
    esac
  fi
  builtin command "$@"
}
''')
        for manager in ('apt-get', 'dnf', 'yum'):
            self.executable(manager, '''#!/usr/bin/env bash
printf 'package-manager %s %s\\n' "${0##*/}" "$*" >> "$MOCK_LOG"
printf 'package-environment %s %s\\n' "${DEBIAN_FRONTEND:-}" "${NEEDRESTART_MODE:-}" >> "$MOCK_LOG"
if [[ "$*" == *'install'* ]]; then touch "$MOCK_PACKAGE_STATE/python3" "$MOCK_PACKAGE_STATE/curl"; fi
''')
        for manager in ('apt-get', 'dnf', 'yum'):
            with self.subTest(manager=manager):
                for item in state.iterdir():
                    item.unlink()
                self.assert_success(self.install(BASH_ENV=str(shell_env), MOCK_PACKAGE_STATE=str(state), MOCK_PACKAGE_MANAGER=manager, LOOPFORGE_YES='1'))
                self.assertTrue((state / 'python3').exists())
                self.assertTrue((state / 'curl').exists())
                log = (self.root / 'docker.log').read_text()
                self.assertIn('install -y python3 curl ca-certificates', log)
                if manager == 'apt-get':
                    self.assertIn('package-environment noninteractive a', log)
                    self.assertIn('-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold', log)

    def test_unusable_macos_python_is_replaced_before_configuring(self):
        ready = self.root / 'python-ready'
        self.executable('python3', '#!/usr/bin/env bash\n[[ -f "$MOCK_PYTHON_READY" ]] || exit 1\nexec ' + shlex.quote(sys.executable) + ' "$@"\n')
        self.executable('uname', '#!/usr/bin/env bash\nif [[ "$1" == -s ]]; then echo Darwin; else echo x86_64; fi\n')
        self.executable('brew', '#!/usr/bin/env bash\nprintf "brew %s\\n" "$*" >> "$MOCK_LOG"\ntouch "$MOCK_PYTHON_READY"\n')
        shell_env = self.root / 'macos-env.sh'
        shell_env.write_text('''command() {
  if [[ "$1" == -v && "$2" =~ ^(apt-get|dnf|yum)$ ]]; then return 1; fi
  builtin command "$@"
}
''')
        self.assert_success(self.install(BASH_ENV=str(shell_env), MOCK_PYTHON_READY=str(ready), LOOPFORGE_YES='1'))
        self.assertIn('brew install python3', (self.root / 'docker.log').read_text())

    def mock_compose_install(self, fail_download=False):
        # Exercise the shell wiring without writing a plugin to the host.
        (self.root / 'scripts/install-compose.py').write_text(
            "raise SystemExit('simulated download failure')\n" if fail_download else
            "import pathlib,sys; pathlib.Path(sys.argv[1]).write_text('test plugin')\n")
        self.executable('install', '''#!/usr/bin/env bash
printf 'plugin-install %s\\n' "$*" >> "$MOCK_LOG"
if [[ "${MOCK_PLUGIN_FAIL_OPERATION:-}" == "$1" ]]; then exit 1; fi
if [[ "${!#}" == */docker-compose ]]; then touch "$MOCK_COMPOSE_INSTALLED"; fi
''')
        home = self.root / 'home'
        home.mkdir()
        return dict(HOME=str(home), MOCK_COMPOSE_MISSING='1', MOCK_COMPOSE_INSTALLED=str(self.root / 'compose-installed'), LOOPFORGE_YES='1')

    def test_missing_compose_is_installed_where_root_and_sudo_docker_find_it(self):
        values = self.mock_compose_install()
        self.assert_success(self.install(**values, MOCK_USER='1000'))
        self.assertIn('plugin-install -m 0755', (self.root / 'docker.log').read_text())
        self.assertIn('/usr/local/lib/docker/cli-plugins/docker-compose', (self.root / 'docker.log').read_text())

    def test_missing_compose_uses_user_config_with_direct_docker_access(self):
        values = self.mock_compose_install()
        config = self.root / 'custom-docker-config'
        self.assert_success(self.install(**values, MOCK_USER='1000', MOCK_DIRECT='1', MOCK_SUDO_DENIED='1', DOCKER_CONFIG=str(config)))
        self.assertIn(str(config / 'cli-plugins/docker-compose'), (self.root / 'docker.log').read_text())

    def test_failed_compose_download_stops_before_creating_deployment_config(self):
        temporary = self.root / 'plugin temporary'
        temporary.mkdir()
        result = self.install(**self.mock_compose_install(fail_download=True), TMPDIR=str(temporary))
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Docker Compose download failed', result.stderr)
        self.assertFalse((self.root / '.env').exists())
        self.assertNotIn('pull --policy', (self.root / 'docker.log').read_text())
        self.assertEqual(list(temporary.iterdir()), [])

    def test_failed_compose_copy_cleans_download_and_reports_plugin_directory(self):
        values = self.mock_compose_install()
        temporary = self.root / 'plugin temporary'
        temporary.mkdir()
        for direct in ('0', '1'):
            for operation in ('-d', '-m'):
                with self.subTest(direct=direct, operation=operation):
                    result = self.install(**values, TMPDIR=str(temporary), MOCK_USER='1000', MOCK_DIRECT=direct, MOCK_PLUGIN_FAIL_OPERATION=operation)
                    self.assertNotEqual(result.returncode, 0)
                    directory = str(Path(values['HOME']) / '.docker/cli-plugins') if direct == '1' else '/usr/local/lib/docker/cli-plugins'
                    self.assertIn('Could not install Docker Compose in ' + directory, result.stderr)
                    self.assertEqual(list(temporary.iterdir()), [])
                    self.assertFalse((self.root / '.env').exists())

    def test_declining_compose_install_does_not_start_deployment(self):
        values = self.mock_compose_install()
        values['LOOPFORGE_YES'] = '0'
        result = self.install(**values)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Docker Compose is required', result.stderr)
        self.assertFalse((self.root / '.env').exists())

    def test_invalid_public_url_fails_before_build(self):
        result = self.install(LOOPFORGE_PUBLIC_URL='javascript:alert(1)')
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn('up -d', (self.root / 'docker.log').read_text())

    def test_invalid_public_port_fails_before_build(self):
        result = self.install(LOOPFORGE_PUBLIC_URL='https://team.example.test:invalid')
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn('up -d', (self.root / 'docker.log').read_text())

    def test_public_url_with_unsupported_subpath_fails_before_build(self):
        result = self.install(LOOPFORGE_PUBLIC_URL='https://team.example.test/loopforge')
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn('up -d', (self.root / 'docker.log').read_text())

    def test_configuration_quotes_paths_without_shell_execution(self):
        data = str(self.root / 'spaces $(touch should-not-exist)')
        self.assert_success(self.install(LOOPFORGE_DATA_DIR=data))
        self.assertTrue(Path(data, 'home').is_dir())
        self.assertFalse((self.root / 'should-not-exist').exists())

    def test_install_without_public_url_binds_all_interfaces_without_prompting(self):
        self.environ.pop('LOOPFORGE_BIND')
        result = self.install(LOOPFORGE_PUBLIC_URL='')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertNotIn('Team URL', result.stdout)
        config = (self.root / '.env').read_text()
        self.assertNotIn('LOOPFORGE_BIND=', config)
        self.assertNotIn('LOOPFORGE_PUBLIC_URL=', config)

    def test_existing_empty_url_can_be_set_without_rotating_secrets(self):
        self.assert_success(self.install())
        config = self.root / '.env'
        original = config.read_text()
        config.write_text(original.replace('https://team.example.test', "''"))
        self.assert_success(self.install())
        self.assertEqual(config.read_text(), original)

    def test_team_url_rejects_loopback_and_listening_addresses(self):
        for url in ('http://127.0.0.1:8090', 'http://localhost:8090', 'http://0.0.0.0:8090', 'http://[::]:8090', 'http://169.254.1.2:8090'):
            with self.subTest(url=url):
                result = self.install(LOOPFORGE_PUBLIC_URL=url)
                self.assertNotEqual(result.returncode, 0)
                self.assertNotIn('up -d', (self.root / 'docker.log').read_text())

class AddressTests(unittest.TestCase):
    def test_public_url_and_loopback_proxy(self):
        urls, note = address.access_addresses('8090', {'LOOPFORGE_BIND': '127.0.0.1', 'LOOPFORGE_PUBLIC_URL': 'https://team.example.test/'})
        self.assertEqual(urls, [('Access', 'https://team.example.test')])
        self.assertIn('reverse proxy', note)

    def test_ipv6_and_local_mode(self):
        with patch.object(address, 'container_host', return_value=False):
            self.assertEqual(address.access_addresses('8090', {'LOOPFORGE_BIND': '2001:db8::1'})[0], [('LAN', 'http://[2001:db8::1]:8090')])
            urls, note = address.access_addresses('8090', {'LOOPFORGE_BIND': '127.0.0.1'})
        self.assertEqual(urls, [('This machine', 'http://127.0.0.1:8090')])
        self.assertIn('Local access only', note)

    def interfaces(self, *hosts):
        return patch.object(address.socket, 'gethostbyname_ex', return_value=('host', [], ['127.0.0.1', *hosts]))

    def test_private_address_is_labelled_lan_without_a_detected_public_ip(self):
        with patch.object(address, 'container_host', return_value=False), patch.object(address.socket, 'socket', side_effect=OSError), self.interfaces('10.0.0.126'):
            urls, note = address.access_addresses('8090', {})
        self.assertEqual(urls, [('LAN', 'http://10.0.0.126:8090'), ('This machine', 'http://localhost:8090')])
        self.assertIn('No public IP detected', note)

    def test_detected_public_ip_comes_first(self):
        with patch.object(address, 'container_host', return_value=False), patch.object(address.socket, 'socket', side_effect=OSError), self.interfaces('10.0.0.126'):
            urls, note = address.access_addresses('8090', {}, public_ip='43.160.231.118')
        self.assertEqual(urls, [('Public', 'http://43.160.231.118:8090'), ('LAN', 'http://10.0.0.126:8090'), ('This machine', 'http://localhost:8090')])
        self.assertIn('security group', note)

    def test_metadata_answers_must_be_global_ipv4(self):
        self.assertEqual(address.global_ipv4(' 43.160.231.118\n'), '43.160.231.118')
        for answer in ('10.0.0.126', '<html>404</html>', '', '2001:4860::1'):
            self.assertEqual(address.global_ipv4(answer), '')

    def test_public_ip_detection_is_bounded(self):
        def hang(url, headers):
            threading.Event().wait(5)
        with patch.object(address, 'metadata_public_ipv4', side_effect=hang):
            started = time.monotonic()
            self.assertEqual(address.detect_public_ipv4(timeout=0.2), '')
        self.assertLess(time.monotonic() - started, 1)
        with patch.object(address, 'metadata_public_ipv4', side_effect=lambda url, headers: '43.160.231.118' if '169.254.0.23' in url else ''):
            self.assertEqual(address.detect_public_ipv4(), '43.160.231.118')

    def test_container_does_not_publish_its_bridge_address(self):
        with patch.object(address, 'container_host', return_value=True):
            urls, note = address.access_addresses('8090', {})
        self.assertEqual(urls, [])
        self.assertIn('published port', note)


class ComposeDownloadTests(unittest.TestCase):
    def test_pinned_download_verifies_checksum_for_both_architectures(self):
        payload = b'verified compose fixture'
        checksum = hashlib.sha256(payload).hexdigest()
        for architecture, asset in (('amd64', 'x86_64'), ('arm64', 'aarch64')):
            with self.subTest(architecture=architecture), tempfile.TemporaryDirectory() as root:
                calls = []
                def fetch(url, timeout):
                    calls.append((url, timeout))
                    return io.BytesIO(payload)
                target = Path(root) / 'docker-compose'
                with patch.dict(compose_download.SHA256, {asset: checksum}):
                    compose_download.download(target, architecture, fetch)
                self.assertEqual(target.read_bytes(), payload)
                self.assertEqual(calls, [('https://github.com/docker/compose/releases/download/' + compose_download.VERSION + '/docker-compose-linux-' + asset, 120)])

    def test_bad_checksum_preserves_existing_plugin_and_removes_partial_file(self):
        with tempfile.TemporaryDirectory() as root:
            target = Path(root) / 'docker-compose'
            target.write_bytes(b'existing plugin')
            with self.assertRaisesRegex(ValueError, 'checksum mismatch'):
                compose_download.download(target, 'x86_64', lambda *a, **kw: io.BytesIO(b'corrupt download'))
            self.assertEqual(target.read_bytes(), b'existing plugin')
            self.assertFalse(target.with_suffix('.download').exists())

    def test_failed_transfer_removes_partial_download(self):
        class BrokenTransfer(io.BytesIO):
            def read(self, *args):
                raise OSError('connection lost')
        with tempfile.TemporaryDirectory() as root:
            target = Path(root) / 'docker-compose'
            with self.assertRaisesRegex(OSError, 'connection lost'):
                compose_download.download(target, 'aarch64', lambda *a, **kw: BrokenTransfer())
            self.assertFalse(target.exists())
            self.assertFalse(target.with_suffix('.download').exists())

    def test_unsupported_architecture_does_not_download(self):
        with tempfile.TemporaryDirectory() as root:
            with self.assertRaisesRegex(ValueError, 'architecture'):
                compose_download.download(Path(root) / 'docker-compose', 'unknown', lambda *a, **kw: self.fail('unexpected download'))


class ComposeFileTests(unittest.TestCase):
    """Every compose file parses strictly: a merge that leaves a key twice
    (docker compose refuses "mapping key ... already defined") fails here
    before ./start.sh does."""

    FILES = sorted(p for p in ROOT.rglob('*.y*ml')
                   if re.fullmatch(r'(docker-)?compose(\.[\w-]+)?\.ya?ml', p.name)
                   and 'node_modules' not in p.parts and '.git' not in p.parts)

    def test_compose_files_have_no_duplicate_keys(self):
        try:
            import yaml
        except ImportError:
            self.skipTest('PyYAML not installed')

        class StrictLoader(yaml.SafeLoader):
            pass

        def mapping(loader, node, deep=False):
            seen = set()
            for key_node, _ in node.value:
                key = loader.construct_object(key_node, deep=deep)
                if key in seen:
                    raise yaml.constructor.ConstructorError(None, None, f'duplicate key {key!r}', key_node.start_mark)
                seen.add(key)
            return loader.construct_mapping(node, deep)

        StrictLoader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG, mapping)
        self.assertIn(ROOT / 'compose.yaml', self.FILES)
        for path in self.FILES:
            with self.subTest(path=str(path.relative_to(ROOT))):
                yaml.load(path.read_text(), Loader=StrictLoader)

    def test_docker_compose_accepts_the_install_files(self):
        import shutil, subprocess
        if not shutil.which('docker') or subprocess.run(['docker', 'compose', 'version'], capture_output=True).returncode:
            self.skipTest('docker compose not available')
        env = {**os.environ, 'AGENTFLOW_SESSION_SECRET': 'x', 'LOOPFORGE_DATA_DIR': '/tmp/compose-check',
               'LOOPFORGE_DB_PASSWORD': 'x', 'LOOPFORGE_DB_ROOT_PASSWORD': 'x', 'LOOPFORGE_COMPOSE_DSN': 'x'}
        for files in (['compose.yaml'], ['compose.yaml', 'compose.dev.yaml']):
            for profile in ('postgres', 'mysql'):
                with self.subTest(files=files, profile=profile):
                    args = ['docker', 'compose', '--profile', profile, '--profile', 'platform']
                    for f in files:
                        args += ['-f', str(ROOT / f)]
                    result = subprocess.run(args + ['config', '-q'], cwd=ROOT, env=env, capture_output=True, text=True, timeout=120)
                    self.assertEqual(result.returncode, 0, result.stderr)
        for path in self.FILES:
            if path.name == 'compose.dev.yaml' or path == ROOT / 'compose.yaml':
                continue
            with self.subTest(path=str(path.relative_to(ROOT))):
                result = subprocess.run(['docker', 'compose', '-f', str(path), 'config', '-q'], cwd=path.parent, env=env, capture_output=True, text=True, timeout=120)
                self.assertEqual(result.returncode, 0, result.stderr)


if __name__ == '__main__':
    unittest.main()
