-- Maintenance operations for scripts/assistant-transcripts.py, MySQL 8+.
-- The driver executes named sections inside a per-session transaction with
-- @sid, @owner and @op assigned. Do not source this file as a batch.

-- step inspect
SELECT IF(JSON_CONTAINS_PATH(payload,'one','$._messageRowsV2'), 'rows', 'dual'),
       COALESCE(JSON_EXTRACT(payload,'$._messageRowsV2'),JSON_LENGTH(payload,'$.messages'),0),
       IF(JSON_TYPE(payload)='OBJECT'
          AND (NOT JSON_CONTAINS_PATH(payload,'one','$.messages') OR JSON_TYPE(JSON_EXTRACT(payload,'$.messages'))='ARRAY')
          AND (NOT JSON_CONTAINS_PATH(payload,'one','$._messageRowsV2')
               OR (NOT JSON_CONTAINS_PATH(payload,'one','$.messages','$._messageRowsV1')
                   AND JSON_TYPE(JSON_EXTRACT(payload,'$._messageRowsV2')) IN ('INTEGER','UNSIGNED INTEGER')))
          AND (JSON_CONTAINS_PATH(payload,'one','$._messageRowsV2','$.messages')
               OR (COALESCE(JSON_EXTRACT(payload,'$._messageRowsV1'),0)=0
                   AND NOT EXISTS (SELECT 1 FROM assistant_messages WHERE session_id=@sid)))
          AND (NOT JSON_CONTAINS_PATH(payload,'one','$.userId') OR JSON_EXTRACT(payload,'$.userId') IN (0,user_id))
          AND (NOT JSON_CONTAINS_PATH(payload,'one','$.id') OR BINARY JSON_UNQUOTE(JSON_EXTRACT(payload,'$.id'))=BINARY id),
          1,0),
       IF(JSON_EXTRACT(payload,'$.participantsVersion')=1,1,0),
       IF(JSON_EXTRACT(payload,'$.shared')=TRUE,1,0)
FROM assistant_sessions WHERE id=@sid AND user_id=@owner;

-- step verify
-- All content stays inside MySQL. The digest covers the precise BLOB bytes.
-- Compare both JSON values after MySQL normalization, since the JSON column
-- reorders keys and spaces while Go encodes a compact representation.
SELECT COUNT(*), COALESCE(SUM(IF(m.position>=0 AND m.position<@expected
       AND m.digest=UNHEX(SHA2(m.payload,256))
       AND JSON_TYPE(CONVERT(m.payload USING utf8mb4))='OBJECT'
       AND (JSON_CONTAINS_PATH(s.payload,'one','$._messageRowsV2') OR
            CAST(JSON_EXTRACT(CONVERT(m.payload USING utf8mb4),'$') AS BINARY)
             =CAST(JSON_EXTRACT(s.payload,CONCAT('$.messages[',m.position,']')) AS BINARY)),0,1)),0)
FROM assistant_sessions s JOIN assistant_messages m ON m.session_id=s.id
WHERE s.id=@sid AND s.user_id=@owner;

-- step backfill
-- Only the dual format has a redundant, authoritative array to rebuild from.
DELETE m FROM assistant_messages m JOIN assistant_sessions s ON s.id=m.session_id
 WHERE s.id=@sid AND s.user_id=@owner AND @op='backfill'
 AND NOT JSON_CONTAINS_PATH(s.payload,'one','$._messageRowsV2');
INSERT INTO assistant_messages(session_id,position,digest,payload)
 SELECT t.id,t.idx,UNHEX(SHA2(t.body,256)),t.body FROM (
   SELECT s.id, jt.seq-1 AS idx,
          CAST(JSON_EXTRACT(s.payload,CONCAT('$.messages[',jt.seq-1,']')) AS CHAR CHARACTER SET utf8mb4) AS body
   FROM assistant_sessions s JOIN JSON_TABLE(s.payload,'$.messages[*]' COLUMNS(seq FOR ORDINALITY)) AS jt ON TRUE
   WHERE s.id=@sid AND s.user_id=@owner AND @op='backfill'
     AND NOT JSON_CONTAINS_PATH(s.payload,'one','$._messageRowsV2')
 ) AS t;
UPDATE assistant_sessions SET payload=JSON_SET(payload,'$._messageRowsV1',CAST(@expected AS UNSIGNED))
 WHERE id=@sid AND user_id=@owner AND @op='backfill'
 AND NOT JSON_CONTAINS_PATH(payload,'one','$._messageRowsV2');

-- step authors
-- Match deriveAssistantParticipants without returning message bodies.
SELECT COALESCE(JSON_EXTRACT(body,'$.authorId'),0),
       HEX(COALESCE(JSON_UNQUOTE(JSON_EXTRACT(body,'$.authorName')),''))
FROM (SELECT position,CONVERT(payload USING utf8mb4) AS body FROM assistant_messages WHERE session_id=@sid) t
WHERE JSON_UNQUOTE(JSON_EXTRACT(body,'$.role'))='user'
 AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(body,'$.trigger')),'')=''
 AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(body,'$.content')),'') NOT LIKE '已确认并执行 %请核对这条草稿的保存回执，继续完成原始请求%'
ORDER BY position;

-- step participants
UPDATE assistant_sessions SET payload=JSON_SET(payload,
  '$.participantsVersion',1,'$.participants',JSON_EXTRACT(@authors,'$'),
  '$.unknownParticipants',JSON_EXTRACT(@unknown,'$'))
 WHERE id=@sid AND user_id=@owner AND @op='promote'
 AND NOT JSON_CONTAINS_PATH(payload,'one','$._messageRowsV2');

-- step promote
UPDATE assistant_sessions SET payload=JSON_SET(
  JSON_REMOVE(payload,'$.messages','$._messageRowsV1'),'$._messageRowsV2',CAST(@expected AS UNSIGNED))
 WHERE id=@sid AND user_id=@owner AND @op='promote'
 AND NOT JSON_CONTAINS_PATH(payload,'one','$._messageRowsV2');

-- step rollback
-- GROUP_CONCAT is explicitly ordered. A truncated array must fail either
-- JSON parsing or the post-write content/count check before COMMIT.
SET SESSION group_concat_max_len=@@max_allowed_packet;
SELECT CONCAT('[',COALESCE(GROUP_CONCAT(CONVERT(payload USING utf8mb4) ORDER BY position SEPARATOR ','),''),']')
 INTO @body FROM assistant_messages WHERE session_id=@sid;
UPDATE assistant_sessions SET payload=JSON_SET(
  JSON_REMOVE(payload,'$._messageRowsV2'),'$._messageRowsV1',CAST(@expected AS UNSIGNED),
  '$.messages',JSON_EXTRACT(@body,'$'))
 WHERE id=@sid AND user_id=@owner AND @op='rollback'
 AND JSON_CONTAINS_PATH(payload,'one','$._messageRowsV2');
