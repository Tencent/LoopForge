-- seed/002_welcome_project.sql used to pass the @welcome_owner user variable
-- straight into JSON_OBJECT(). MariaDB keeps that BIGINT-sourced variable
-- string-typed, so the payload got {"userId":"1"}. Go cannot decode the string
-- into ProjectMember.UserID (int64), the row fails to unmarshal and Projects()
-- / Project("welcome") silently skip it: the welcome project disappears for
-- everyone. MySQL produced a number and is not affected.
--
-- Change only the seeded owner's ID fields. Keep additional members, their
-- roles and any operator-added payload fields. Replaying the SQL is a no-op.
SET NAMES utf8mb4;
UPDATE projects
SET payload = JSON_SET(payload,
      '$.ownerId', CAST(owner_user_id AS SIGNED),
      '$.members[0].userId', CAST(owner_user_id AS SIGNED))
WHERE id = 'welcome' AND owner_user_id IS NOT NULL AND owner_user_id > 0
  AND JSON_TYPE(JSON_EXTRACT(payload, '$.members[0].userId')) = 'STRING'
  AND JSON_UNQUOTE(JSON_EXTRACT(payload, '$.members[0].userId')) = CAST(owner_user_id AS CHAR);
