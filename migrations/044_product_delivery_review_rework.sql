-- 044 通用产品方案交付：独立评审不通过时打回「方案设计」返工。
-- Manual data migration. Before this the review node had no rejectTo, so a
-- REJECT (submit_gate_result rework/fail) failed the whole run instead of
-- sending design.md back for another pass. Rework budget: 2.
-- Only touches the template when node[2] is still the untouched review node
-- (no rework target, and a rework budget that is absent or 0, the value the
-- application writes when it re-saves the template) and 方案设计 still feeds
-- it directly, so the rework target is a valid upstream node; operator-edited
-- templates, including a non-zero budget, are left alone.
SET NAMES utf8mb4;

UPDATE generic_templates
SET payload = JSON_SET(payload,
      '$.Workflow.nodes[2].rejectTo', 'design',
      '$.Workflow.nodes[2].maxReworks', 2),
    updated_at = NOW(3)
WHERE id = 'generic-product-delivery'
  AND JSON_UNQUOTE(JSON_EXTRACT(payload, '$.Workflow.nodes[2].id')) = 'review'
  AND JSON_UNQUOTE(JSON_EXTRACT(payload, '$.Workflow.nodes[2].agentId')) = 'generic-product-delivery-review'
  AND JSON_EXTRACT(payload, '$.Workflow.nodes[2].rejectTo') IS NULL
  AND (JSON_EXTRACT(payload, '$.Workflow.nodes[2].maxReworks') IS NULL
       OR JSON_EXTRACT(payload, '$.Workflow.nodes[2].maxReworks') = 0)
  AND JSON_CONTAINS(payload, '{"id": "design"}', '$.Workflow.nodes')
  AND JSON_CONTAINS(payload, '{"source": "design", "target": "review"}', '$.Workflow.edges');
