-- PostgreSQL counterpart of ../057_loop_terminology.sql (upstream 043): align
-- shipped template names and copy with the LOOP terminology. Only unedited
-- shipped values change; re-runnable.
--   psql "$DSN" -v ON_ERROR_STOP=1 -f migrations/postgres/057_loop_terminology.sql
SET client_encoding = 'UTF8';
BEGIN;

UPDATE generic_templates
SET payload = jsonb_set(payload, '{Workflow,name}', to_jsonb(replace(name, ' SOP', ' LOOP'))),
    name = replace(name, ' SOP', ' LOOP')
WHERE (id, name) IN (
    ('generic-backend-delivery', '通用后端交付 SOP'),
    ('generic-frontend-delivery', '通用前端交付 SOP'),
    ('issue-fix-production', '通用缺陷修复 SOP'),
    ('generic-product-delivery', '通用产品方案 SOP'))
  AND payload #>> '{Workflow,name}' = name;

-- Compare the exact shipped MR prompts from 033 and 038; an edited prompt
-- keeps its text.
UPDATE generic_templates t
SET payload = jsonb_set(t.payload, ARRAY['Agents', (a.agent_order - 1)::text, 'prompt'],
    to_jsonb(replace(a.agent_prompt, '和 SOP 阶段文档', '和 LOOP 阶段文档')))
FROM generic_templates src
CROSS JOIN LATERAL (
  SELECT x.ord AS agent_order, x.agent->>'id' AS agent_id, x.agent->>'prompt' AS agent_prompt
  FROM jsonb_array_elements(CASE WHEN jsonb_typeof(src.payload->'Agents') = 'array' THEN src.payload->'Agents' ELSE '[]'::jsonb END)
    WITH ORDINALITY AS x(agent, ord)
) a
WHERE src.id = t.id
  AND t.id IN ('generic-backend-delivery', 'generic-frontend-delivery', 'issue-fix-production')
  AND a.agent_id = t.id || '-mr'
  AND encode(sha256(convert_to(a.agent_prompt, 'UTF8')), 'hex') IN (
      'dc4bb66f5a301f0affc8ddb29683012947cffbc798e66ef1b47ce42dc104754b',
      '68b834a6f74ced5f28dcec1e3b555211c5ccac5b3cde282c7c3cf3a428dbb27d',
      '8a1d9ff9abc4a995d744b8bf2dbdf90f2b934fd0992d96eb8ca702f90d748153',
      'f03ad1ab67800b281c5ea3506e1b027c713b41de8ae4663c1f03cbfd2c678010',
      '1dbe8250fcab0ed40f528b95985646191fb1ba110b39e95a88dd391dc4b1d3f0',
      '0405772fea2df276928fa7660515d1170c5e6522466b5bdf745e61b3d0da04b7');

-- Fork: the welcome project is the Loopool 体验项目; same description change.
UPDATE projects
SET payload = jsonb_set(payload, '{description}', to_jsonb('从创建需求、选择 LOOP 到查看运行与审批，体验完整交付流程。'::text))
WHERE id = 'welcome'
  AND payload->>'description' = '从创建需求、选择 SOP 到查看运行与审批，体验完整交付流程。';

COMMIT;
