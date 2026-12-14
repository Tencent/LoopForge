-- Preserve the recipe reference before 041 copies inline content.
-- A JSON null does not describe an inline Dockerfile. An object does.
UPDATE sandboxes SET payload=JSON_REMOVE(payload,'$.dockerfile')
WHERE JSON_TYPE(JSON_EXTRACT(payload,'$.dockerfile'))='NULL'
  AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.driver'))='docker'
  AND JSON_TYPE(JSON_EXTRACT(payload,'$.dockerfileId'))='STRING';
