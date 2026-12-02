#!/usr/bin/env bash
# Create .env with unique local secrets, or bring an existing one up to date
# without rotating anything. LOOPFORGE_DATABASE picks the database of a new
# installation: postgres (default) or mysql. An existing .env without that key
# is a MySQL installation from before PostgreSQL became the default and keeps
# MySQL. Editing LOOPFORGE_DATABASE in .env and rerunning rewrites only the
# DSNs whose dialect no longer matches it.
#
# The credential keys (AGENTFLOW_CREDENTIAL_KEYS for chat Bot secrets,
# AGENTFLOW_PROJECT_CREDENTIAL_KEY for project sandbox credentials) are only
# ever added when missing or empty, never replaced: rows sealed with a key
# cannot be read without it. Keep .env with the database backups.
#
# --project-credential-key only fills AGENTFLOW_PROJECT_CREDENTIAL_KEY
# (./start.sh pull runs it before pulling a release that needs the key).
set -euo pipefail
cd "$(dirname "$0")/.."
python3 - "$@" <<'PY'
import os,re,secrets,pathlib,shlex,sys,base64,datetime,stat,tempfile
p=pathlib.Path('.env')
data_dir=os.path.abspath(os.environ.get('LOOPFORGE_DATA_DIR','.data'))
project_key_name='AGENTFLOW_PROJECT_CREDENTIAL_KEY'
project_key_only=sys.argv[1:] == ['--project-credential-key']
offline=os.environ.get('LOOPFORGE_OFFLINE')
if offline not in (None, '', '0', '1'):
 sys.exit('LOOPFORGE_OFFLINE must be 0 or 1')
def random_credential_key():
 return base64.b64encode(secrets.token_bytes(32)).decode()
def credential_keys():
 # AES-256 key sealing chat Bot secrets; keep it with the database backups.
 return f"k{datetime.date.today():%Y%m}:{random_credential_key()}"
def project_credential_key():
 return os.environ.get(project_key_name) or random_credential_key()

def fill_credential_key(text, name, generate):
 # Active lines include export and indentation, as compose reads them. Any
 # non-empty value means the key is configured: nothing changes (data sealed
 # with it needs it to decrypt). Only when every line is empty (or there is
 # none, commented-out lines do not count) is the last empty line filled in
 # place, else one is appended. A non-empty line is never rewritten.
 matches = list(re.finditer(rf'(?m)^[ \t]*(?:export[ \t]+)?{name}[ \t]*=([^\r\n]*)', text))
 if not matches:
  return text.rstrip('\n') + f'\n{name}={shlex.quote(generate())}\n'
 empties = [(m, re.fullmatch(r"""[ \t]*(?:""|'')?(?:[ \t]+(#.*))?[ \t]*""", m[1])) for m in matches]
 if any(empty is None for _, empty in empties):
  return text
 match, empty = empties[-1]
 value = shlex.quote(generate())
 if empty[1]:
  value += ' ' + empty[1]
 return text[:match.start(1)] + value + text[match.end(1):]

def configure_project_credential(text):
 return fill_credential_key(text, project_key_name, project_credential_key)

def save_existing_env(text):
 target = p.resolve()
 mode = stat.S_IMODE(target.stat().st_mode)
 fd, temporary = tempfile.mkstemp(prefix=f'{target.name}.', dir=target.parent)
 try:
  with os.fdopen(fd, 'w', newline='') as env:
   env.write(text)
   os.fchmod(env.fileno(), mode)
  os.replace(temporary, target)
 finally:
  pathlib.Path(temporary).unlink(missing_ok=True)

def dsns(db,password,mysql_port,postgres_port):
 if db=='postgres':
  return (f'postgres://loopforge:{password}@postgres:5432/loopforge?sslmode=disable',
          f'postgres://loopforge:{password}@127.0.0.1:{postgres_port}/loopforge?sslmode=disable')
 return (f'loopforge:{password}@tcp(mysql:3306)/loopforge',f'loopforge:{password}@tcp(127.0.0.1:{mysql_port})/loopforge')

def is_postgres(dsn): return dsn.lower().startswith(('postgres://','postgresql://'))

def check(db):
 if db not in ('postgres','mysql'): sys.exit(f'LOOPFORGE_DATABASE must be postgres or mysql, not {db!r}')
 return db

if not p.exists():
 if project_key_only: sys.exit('Not installed yet. Run ./start.sh first.')
 db=check(os.environ.get('LOOPFORGE_DATABASE','postgres'))
 password=secrets.token_hex(24)
 http_port=os.environ.get('AGENTFLOW_HTTP_PORT','8090');mysql_port=os.environ.get('LOOPFORGE_MYSQL_PORT','33315');postgres_port=os.environ.get('LOOPFORGE_POSTGRES_PORT','35432')
 compose_dsn,host_dsn=dsns(db,password,mysql_port,postgres_port)
 data={'LOOPFORGE_DATABASE':db,'LOOPFORGE_DB_PASSWORD':password,'LOOPFORGE_DB_ROOT_PASSWORD':secrets.token_hex(24),'LOOPFORGE_POSTGRES_PORT':postgres_port,'LOOPFORGE_MYSQL_PORT':mysql_port,'LOOPFORGE_COMPOSE_DSN':compose_dsn,'COMPOSE_PROFILES':db,'COMPOSE_PROJECT_NAME':os.environ.get('COMPOSE_PROJECT_NAME','loopforge'),'AGENTFLOW_HTTP_PORT':http_port,'AGENTFLOW_DATABASE_DSN':host_dsn,'AGENTFLOW_SESSION_SECRET':secrets.token_hex(32),'AGENTFLOW_CREDENTIAL_KEYS':credential_keys(),'AGENTFLOW_AUTH_REQUIRED':'true','LOOPFORGE_DATA_DIR':data_dir}
 data[project_key_name]=project_credential_key()
 # Upstream: optional overrides are written only when set to a non-default
 # value, so compose.yaml keeps supplying the defaults (and the pinned image).
 for name,default in (('LOOPFORGE_BIND','0.0.0.0'),('LOOPFORGE_PUBLIC_URL',''),('LOOPFORGE_IMAGE',''),('LOOPFORGE_POSTGRES_IMAGE',''),('LOOPFORGE_MYSQL_IMAGE',''),('AGENTFLOW_GITHUB_CLIENT_ID',''),('AGENTFLOW_BROWSER',''),('AGENTFLOW_BROWSER_IMAGE','')):
  value=os.environ.get(name)
  if value and value!=default: data[name]=value
 if offline in ('0','1'):
  data['LOOPFORGE_OFFLINE']=offline
 fd=os.open(str(p),os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
 with os.fdopen(fd,'w') as f: f.write(''.join(f'{k}={shlex.quote(v)}\n' for k,v in data.items()))
 print(f'Created .env with unique local secrets ({db})')
 raise SystemExit(0)

with p.open(newline='') as env:
 text=env.read()
if project_key_only:
 configured=configure_project_credential(text)
 if configured!=text:
  save_existing_env(configured)
  print(f'Configured {project_key_name} in existing .env')
 else:
  print('Keeping existing .env')
 raise SystemExit(0)

def stored(name):
 matches=re.findall(r'(?m)^%s=(.*)$'%re.escape(name),text)
 if not matches: return None
 try: return ' '.join(shlex.split(matches[-1]))
 except ValueError: return matches[-1].strip()
updates={}
if stored('LOOPFORGE_DATA_DIR') is None:
 updates['LOOPFORGE_DATA_DIR']=data_dir
db=stored('LOOPFORGE_DATABASE')
if not db:
 db='mysql'
 updates['LOOPFORGE_DATABASE']=db
 print('Existing MySQL installation: keeping MySQL (LOOPFORGE_DATABASE=mysql added to .env).')
 print('  New installations default to PostgreSQL. There is no MySQL to PostgreSQL migration; see docs/deployment.md.')
check(db)
password=stored('LOOPFORGE_DB_PASSWORD')
if not password: sys.exit('.env has no LOOPFORGE_DB_PASSWORD; restore it or move .env away to create a new one')
compose_dsn,host_dsn=dsns(db,password,stored('LOOPFORGE_MYSQL_PORT') or '33315',stored('LOOPFORGE_POSTGRES_PORT') or '35432')
current=stored('LOOPFORGE_COMPOSE_DSN')
if current is None or is_postgres(current)!=(db=='postgres'):
 updates['LOOPFORGE_COMPOSE_DSN']=compose_dsn
# Plain `docker compose up/ps/down` include the database through this, as
# they did before it had a profile. A --profile flag replaces the list.
current=stored('COMPOSE_PROFILES')
if current is None or (current in ('postgres','mysql') and current!=db):
 updates['COMPOSE_PROFILES']=db
current=stored('AGENTFLOW_DATABASE_DSN')
# A MySQL .env from before this key keeps its AGENTFLOW_MYSQL_DSN, which the platform still reads.
if (current is None and not (db=='mysql' and stored('AGENTFLOW_MYSQL_DSN'))) or (current is not None and is_postgres(current)!=(db=='postgres')):
 updates['AGENTFLOW_DATABASE_DSN']=host_dsn
for k,v in updates.items():
 line=f'{k}={shlex.quote(v)}'
 text,count=re.subn(r'(?m)^%s=.*$'%re.escape(k),lambda m:line,text)
 if not count: text=text.rstrip('\n')+'\n'+line+'\n'
# Added once and never rotated: Bot secrets sealed with it need it to decrypt.
# A commented-out or empty line counts as missing (nothing is sealed without a
# key); export and indented lines count as set, like compose reads them.
configured=fill_credential_key(text,'AGENTFLOW_CREDENTIAL_KEYS',credential_keys)
if configured!=text:
 updates['AGENTFLOW_CREDENTIAL_KEYS']='(generated)'
text=configured
configured=configure_project_credential(text)
if configured!=text:
 updates[project_key_name]='(generated)'
if offline in ('0','1'):
 value='LOOPFORGE_OFFLINE='+offline
 updated,n=re.subn(r'(?m)^[ \t]*(?:export[ \t]+)?LOOPFORGE_OFFLINE[ \t]*=[^\r\n]*', value, configured)
 if not n:
  updated=configured.rstrip('\n')+'\n'+value+'\n'
 if updated!=configured:
  configured=updated
  updates['LOOPFORGE_OFFLINE']=offline
if not updates:
 print('Keeping existing .env')
 raise SystemExit(0)
save_existing_env(configured)
print('Updated .env: '+', '.join(updates))
PY
