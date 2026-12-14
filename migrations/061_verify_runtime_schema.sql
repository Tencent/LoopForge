-- Read-only inventory. Column order within an index and uniqueness matter.
-- Joining base tables excludes views with the same names as application tables.
SELECT LOWER(c.table_name), LOWER(c.column_name)
FROM information_schema.columns c
JOIN information_schema.tables t ON t.table_schema=c.table_schema AND t.table_name=c.table_name
WHERE c.table_schema=DATABASE() AND t.table_type='BASE TABLE';
SELECT LOWER(table_name),
       CONCAT('@',LOWER(index_name),'=',MIN(non_unique),',',
              GROUP_CONCAT(LOWER(COALESCE(column_name,'<expr>')) ORDER BY seq_in_index SEPARATOR ','))
FROM information_schema.statistics
WHERE table_schema=DATABASE()
GROUP BY table_name,index_name;
SELECT 'inventory-complete';
