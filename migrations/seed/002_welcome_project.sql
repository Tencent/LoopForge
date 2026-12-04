-- Explicit welcome project for local installations. It does not require an
-- existing account: when `admin` exists it owns the project, otherwise the
-- project is ownerless and managed by platform administrators.
SET NAMES utf8mb4;
START TRANSACTION;
SET @welcome_owner := (SELECT id FROM users WHERE login_name='admin' LIMIT 1);
INSERT IGNORE INTO projects (id,project_key,name,owner_user_id,payload,created_at,updated_at)
VALUES ('welcome','LOOP','Dự án trải nghiệm LoopForge',@welcome_owner,JSON_SET('{"id": "welcome", "key": "LOOP", "name": "Dự án trải nghiệm LoopForge", "description": "Trải nghiệm quy trình bàn giao đầy đủ: tạo yêu cầu, chọn LOOP, theo dõi lượt chạy và phê duyệt.", "color": "#3867f4", "workflowId": "welcome-workflow", "clarification": {"enabled": false}, "createdAt": "2026-10-15T00:00:00Z", "updatedAt": "2026-10-15T00:00:00Z"}','$.ownerId',COALESCE(@welcome_owner,0),'$.members',IF(@welcome_owner IS NULL,JSON_ARRAY(),JSON_ARRAY(JSON_OBJECT('userId',@welcome_owner,'role','maintainer')))),UTC_TIMESTAMP(),UTC_TIMESTAMP());
INSERT IGNORE INTO project_members (project_id,user_id,role,created_at)
SELECT projects.id,@welcome_owner,'maintainer',UTC_TIMESTAMP()
FROM projects
WHERE projects.id='welcome'
  AND projects.project_key='LOOP'
  AND projects.owner_user_id=@welcome_owner
  AND @welcome_owner IS NOT NULL;
COMMIT;
