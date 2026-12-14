#!/usr/bin/env python3
"""Exercise the real maintenance tool on a disposable, socket-only MySQL."""
import os
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path


class TranscriptTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(dir="/tmp", prefix="lf-transcript-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        socket = str(self.root / "mysql.sock")
        self.env = dict(os.environ, HOME=tmp.name, MYSQL_TEST_LOGIN_FILE=os.devnull,
                        AGENTFLOW_MYSQL_DSN=f"root@unix({socket})/fixture")
        server = ["mysqld", "--no-defaults", "--skip-networking", "--mysqlx=OFF", "--skip-log-bin",
                  "--innodb-buffer-pool-size=32M", "--datadir=" + tmp.name + "/data", "--socket=" + socket,
                  "--pid-file=" + tmp.name + "/test.pid", "--log-error=" + tmp.name + "/test.log"]
        self.client = ["mysql", "--no-defaults", "--protocol=SOCKET", "--socket=" + socket, "-u", "root",
                       "--default-character-set=utf8mb4", "-NB"]
        subprocess.run(server + ["--initialize-insecure"], env=self.env, check=True)
        proc = subprocess.Popen(server, env=self.env)
        self.addCleanup(proc.wait, timeout=30)
        self.addCleanup(proc.terminate)
        for _ in range(200):
            if proc.poll() is not None:
                break
            if not subprocess.run(self.client + ["-e", "CREATE DATABASE fixture COLLATE utf8mb4_unicode_ci;"],
                                  env=self.env, stderr=subprocess.DEVNULL).returncode:
                break
            time.sleep(.1)
        else:
            self.fail("Disposable MySQL failed to start")
        self.assertIsNone(proc.poll())
        self.sql("""
            CREATE TABLE assistant_sessions (id VARCHAR(64) PRIMARY KEY, user_id BIGINT, payload JSON);
            CREATE TABLE assistant_generations (status VARCHAR(16));
            CREATE TABLE assistant_messages (session_id VARCHAR(64), position INT, payload LONGBLOB,
              digest BINARY(32), PRIMARY KEY(session_id,position));
            INSERT INTO assistant_sessions VALUES
              ('a',7,JSON_OBJECT('id','a','userId',7,'shared',TRUE,'messages',JSON_ARRAY(
                JSON_OBJECT('role','user','content','一 🧩'),
                JSON_OBJECT('role','assistant','content','答复','extra',JSON_OBJECT('a',12)),
                JSON_OBJECT('role','user','authorId',12,'authorName','乙','content','二')))),
              ('empty',8,JSON_OBJECT('id','empty'));
            INSERT INTO assistant_generations VALUES ('running');
        """)

    def sql(self, query):
        return subprocess.check_output(self.client + ["fixture"], input=query, text=True, env=self.env).strip()

    def tool(self, action, failure=None):
        argv = [sys.executable, str(Path(__file__).with_name("assistant-transcripts.py")), action]
        if action != "check":
            argv += ["--writers-stopped", "--backup-dir", str(self.root / "backups")]
        result = subprocess.run(argv, capture_output=True, text=True, env=self.env)
        if failure:
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(failure, result.stderr)
        else:
            self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout

    def test_roundtrip(self):
        messages = "SELECT JSON_EXTRACT(payload,'$.messages') FROM assistant_sessions WHERE id='a';"
        before = self.sql(messages)
        self.tool("check", "Invalid message count")
        self.tool("backfill", "Active generations")
        self.sql("DELETE FROM assistant_generations;")
        self.tool("backfill")
        self.sql("UPDATE assistant_messages SET digest=REPEAT('x',32) WHERE position=1;")
        self.tool("promote", "Invalid message count")
        self.assertEqual(self.sql(messages), before)
        self.tool("backfill")
        for _ in range(2):
            self.assertIn('"rows": 2', self.tool("promote"))
        self.assertEqual(self.sql(messages), "NULL")
        self.assertEqual(self.sql("""SELECT user_id,payload->'$.unknownParticipants',payload->'$.participants[0].id'
                                    FROM assistant_sessions WHERE id='a';"""), "7\ttrue\t12")
        self.sql("UPDATE assistant_messages SET digest=REPEAT('x',32) WHERE position=1;")
        self.tool("backfill", "Invalid message count")
        self.tool("rollback", "Invalid message count")
        self.sql("UPDATE assistant_messages SET digest=UNHEX(SHA2(payload,256)) WHERE position=1;")
        self.assertIn('"dual": 2', self.tool("rollback"))
        self.assertEqual(self.sql(messages), before)
        self.assertIn('"messages": 3', self.tool("check"))
        backups = list((self.root / "backups").glob("*/loopforge.sql"))
        self.assertTrue(backups and all(path.stat().st_size for path in backups))
        self.sql("UPDATE assistant_sessions SET payload=JSON_REMOVE(payload,'$.messages') WHERE id='a';")
        self.tool("backfill", "Invalid session metadata")
        self.assertEqual(self.sql("SELECT COUNT(*) FROM assistant_messages;"), "3")

    def test_cutover_restore_and_rollback(self):
        self.tool("cutover", "Active generations")
        self.sql("""
            DELETE FROM assistant_generations;
            INSERT INTO assistant_sessions
              WITH RECURSIVE ns AS (SELECT 1 AS n UNION ALL SELECT n+1 FROM ns WHERE n<105)
              SELECT CONCAT('legacy-',n),8,
                JSON_OBJECT('messages',JSON_ARRAY(JSON_OBJECT('role','user','content',CONCAT('问',n)))) FROM ns;
            INSERT INTO assistant_sessions VALUES ('zz',8,JSON_OBJECT('_messageRowsV2',1));
        """)
        # Corruption on page two must block promotion of page one.
        self.tool("cutover", "Invalid message count")
        self.assertEqual(self.sql("SELECT COUNT(*) FROM assistant_sessions WHERE payload->'$.messages' IS NOT NULL;"), "106")
        self.sql("""
            SET @body='{"role":"assistant","content":"有效"}';
            INSERT INTO assistant_messages VALUES ('zz',0,@body,UNHEX(SHA2(@body,256)));
            INSERT INTO assistant_messages VALUES ('a',0,@body,UNHEX(SHA2(@body,256)));
        """)
        original = self.sql("SELECT payload FROM assistant_sessions WHERE id='a';")
        self.assertIn('"rows": 108', self.tool("cutover"))
        backups = list((self.root / "backups").glob("*/loopforge.sql"))
        self.assertEqual(len(backups), 1)
        self.sql("CREATE DATABASE restored COLLATE utf8mb4_unicode_ci;")
        with backups[0].open("rb") as dump:
            subprocess.run(self.client + ["restored"], stdin=dump, env=self.env, check=True)
        self.assertEqual(self.sql("SELECT payload FROM restored.assistant_sessions WHERE id='a';"), original)
        self.assertEqual(self.sql("SELECT COUNT(*) FROM restored.assistant_sessions;"), "108")
        self.assertIn('"rows": 108', self.tool("cutover"))
        self.sql("""
            SET @body='{"role":"assistant","content":"新增"}';
            INSERT INTO assistant_messages VALUES ('a',3,@body,UNHEX(SHA2(@body,256)));
            UPDATE assistant_sessions SET payload=JSON_SET(payload,'$._messageRowsV2',4) WHERE id='a';
        """)
        self.assertIn('"dual": 108', self.tool("rollback"))
        self.assertIn('"messages": 110', self.tool("check"))
        self.assertEqual(self.sql("""SELECT payload->>'$.messages[0].content',payload->>'$.messages[3].content'
                                    FROM assistant_sessions WHERE id='a';"""), "一 🧩\t新增")


if __name__ == "__main__":
    unittest.main()
