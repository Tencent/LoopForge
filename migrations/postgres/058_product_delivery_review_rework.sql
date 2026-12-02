-- PostgreSQL counterpart of ../058_product_delivery_review_rework.sql
-- (upstream 044): a failed independent review of the generic product LOOP
-- sends design.md back to 方案设计 (rework budget 2) instead of failing the
-- run. Only an untouched review node without a rework target changes.
UPDATE generic_templates
SET payload = jsonb_set(jsonb_set(payload, '{Workflow,nodes,2,rejectTo}', '"design"'), '{Workflow,nodes,2,maxReworks}', '2'),
    updated_at = now()
WHERE id = 'generic-product-delivery'
  AND payload #>> '{Workflow,nodes,2,id}' = 'review'
  AND payload #>> '{Workflow,nodes,2,agentId}' = 'generic-product-delivery-review'
  AND payload #> '{Workflow,nodes,2,rejectTo}' IS NULL;
