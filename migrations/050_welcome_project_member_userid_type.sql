-- seed/002_welcome_project.sql used to pass the @welcome_owner user variable
-- straight into JSON_OBJECT(). MariaDB keeps that BIGINT-sourced variable
-- string-typed, so the payload got {"userId":"1"}. Go cannot decode the string
-- into ProjectMember.UserID (int64), the row fails to unmarshal and Projects()
-- / Project("welcome") silently skip it: the welcome project disappears for
-- everyone. MySQL produced a number and is not affected.
--
-- While the payload was unreadable the platform could not write the project
-- back, so its members array still holds only the seeded owner. Rebuilding it
-- from owner_user_id is therefore lossless. Repeatable; no-op when the payload
-- is already numeric or the project does not exist.
SET NAMES utf8mb4;
UPDATE projects
SET payload = JSON_SET(payload,
      '$.ownerId', COALESCE(CAST(owner_user_id AS SIGNED), 0),
      '$.members', IF(owner_user_id IS NULL, JSON_ARRAY(),
        JSON_ARRAY(JSON_OBJECT('userId', CAST(owner_user_id AS SIGNED), 'role', 'maintainer'))))
WHERE id = 'welcome'
  AND JSON_TYPE(JSON_EXTRACT(payload, '$.members[0].userId')) = 'STRING';
