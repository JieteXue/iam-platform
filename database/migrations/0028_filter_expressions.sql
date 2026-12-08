-- Rich membership filters: nested AND/OR/NOT rule trees evaluated live.
-- `in_group` / `in_platform` / `has_role` use *materialized* membership
-- (direct + inclusions + snapshots) so filters can never recurse into each
-- other through dynamic rules.

-- Materialised members only: direct rows + LIVE inclusions + FROZEN snapshots.
CREATE OR REPLACE FUNCTION iam.group_materialized_members(root uuid)
RETURNS TABLE(user_id uuid, is_direct boolean, inclusion_id uuid, source_group_id uuid, joined_at timestamptz)
LANGUAGE sql STABLE AS $$
    WITH RECURSIVE live(inclusion_id, source_group_id, depth) AS (
        SELECT i.id, i.source_group_id, 1
        FROM iam.iam_group_inclusion i
        WHERE i.target_group_id = root AND i.mode = 'LIVE'
        UNION ALL
        SELECT i.id, i.source_group_id, l.depth + 1
        FROM live l
        JOIN iam.iam_group_inclusion i
          ON i.target_group_id = l.source_group_id AND i.mode = 'LIVE'
    )
    SELECT m.user_id, true, NULL::uuid, NULL::uuid, m.joined_at
    FROM iam.iam_group_member m
    WHERE m.group_id = root AND m.status = 'active'
    UNION ALL
    SELECT m.user_id, false, l.inclusion_id, l.source_group_id, m.joined_at
    FROM live l
    JOIN iam.iam_group_member m ON m.group_id = l.source_group_id AND m.status = 'active'
    UNION ALL
    SELECT im.user_id, false, i.id, i.source_group_id, NULL::timestamptz
    FROM iam.iam_group_inclusion i
    JOIN iam.iam_group_inclusion_member im ON im.inclusion_id = i.id
    WHERE i.target_group_id = root AND i.mode = 'FROZEN'
$$;

-- Extract a scalar JSON value as text (array/scalar safe).
CREATE OR REPLACE FUNCTION iam.filter_scalar_text(val jsonb)
RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN val IS NULL THEN ''
        WHEN jsonb_typeof(val) = 'array' THEN ''
        ELSE (val #>> '{}')
    END
$$;

-- Text comparison for a leaf operator.
CREATE OR REPLACE FUNCTION iam.cmp_text(v text, op text, val jsonb)
RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE op
        WHEN 'contains'     THEN COALESCE(v,'') ILIKE '%' || iam.filter_scalar_text(val) || '%'
        WHEN 'not_contains' THEN COALESCE(v,'') NOT ILIKE '%' || iam.filter_scalar_text(val) || '%'
        WHEN 'equals'       THEN COALESCE(v,'') = iam.filter_scalar_text(val)
        WHEN 'not_equals'   THEN COALESCE(v,'') <> iam.filter_scalar_text(val)
        WHEN 'starts_with'  THEN COALESCE(v,'') LIKE iam.filter_scalar_text(val) || '%'
        WHEN 'ends_with'    THEN COALESCE(v,'') LIKE '%' || iam.filter_scalar_text(val)
        WHEN 'in'           THEN COALESCE(v,'') = ANY (SELECT jsonb_array_elements_text(val))
        WHEN 'not_in'       THEN COALESCE(v,'') <> ALL (SELECT jsonb_array_elements_text(val))
        WHEN 'between'      THEN COALESCE(v,'') >= COALESCE(val->>0,'') AND COALESCE(v,'') <= COALESCE(val->>1,'')
        WHEN 'before'       THEN COALESCE(v,'') <  iam.filter_scalar_text(val)
        WHEN 'after'        THEN COALESCE(v,'') >  iam.filter_scalar_text(val)
        WHEN 'is_empty'     THEN COALESCE(v,'') = ''
        WHEN 'is_not_empty' THEN COALESCE(v,'') <> ''
        ELSE false
    END
$$;

-- Leaf predicate for the current user.
CREATE OR REPLACE FUNCTION iam.filter_leaf_matches(uid uuid, leaf jsonb)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM iam.iam_user u
        WHERE u.id = uid AND u.status = 'active'
          AND CASE (leaf->>'field')
                WHEN 'username'     THEN iam.cmp_text(u.username, leaf->>'operator', leaf->'value')
                WHEN 'display_name' THEN iam.cmp_text(u.display_name, leaf->>'operator', leaf->'value')
                WHEN 'email'        THEN iam.cmp_text(COALESCE(u.email,''), leaf->>'operator', leaf->'value')
                WHEN 'employee_id'  THEN iam.cmp_text(COALESCE(u.employee_id,''), leaf->>'operator', leaf->'value')
                WHEN 'status'       THEN iam.cmp_text(u.status, leaf->>'operator', leaf->'value')
                WHEN 'created_at'   THEN iam.cmp_text(u.created_at::text, leaf->>'operator', leaf->'value')
                WHEN 'in_group' THEN (
                    CASE WHEN leaf->>'operator' = 'is_not' THEN NOT EXISTS (
                        SELECT 1 FROM iam.group_materialized_members((leaf->>'value')::uuid) e WHERE e.user_id = u.id)
                    ELSE EXISTS (
                        SELECT 1 FROM iam.group_materialized_members((leaf->>'value')::uuid) e WHERE e.user_id = u.id)
                    END)
                WHEN 'in_platform' THEN (
                    CASE WHEN leaf->>'operator' = 'is_not' THEN NOT EXISTS (
                        SELECT 1 FROM iam.iam_group g
                        WHERE g.platform_id = (leaf->>'value')::uuid AND g.status = 'active'
                          AND EXISTS (SELECT 1 FROM iam.group_materialized_members(g.id) e WHERE e.user_id = u.id))
                    ELSE EXISTS (
                        SELECT 1 FROM iam.iam_group g
                        WHERE g.platform_id = (leaf->>'value')::uuid AND g.status = 'active'
                          AND EXISTS (SELECT 1 FROM iam.group_materialized_members(g.id) e WHERE e.user_id = u.id))
                    END)
                WHEN 'has_role' THEN (
                    CASE WHEN leaf->>'operator' = 'is_not' THEN NOT (
                        EXISTS (SELECT 1 FROM iam.iam_user_role_binding b
                                WHERE b.user_id = u.id AND b.role_id = (leaf->>'value')::uuid AND b.status = 'active')
                        OR EXISTS (SELECT 1 FROM iam.iam_group_role_binding b
                                   WHERE b.role_id = (leaf->>'value')::uuid AND b.status = 'active'
                                     AND EXISTS (SELECT 1 FROM iam.group_materialized_members(b.group_id) e WHERE e.user_id = u.id)))
                    ELSE (
                        EXISTS (SELECT 1 FROM iam.iam_user_role_binding b
                                WHERE b.user_id = u.id AND b.role_id = (leaf->>'value')::uuid AND b.status = 'active')
                        OR EXISTS (SELECT 1 FROM iam.iam_group_role_binding b
                                   WHERE b.role_id = (leaf->>'value')::uuid AND b.status = 'active'
                                     AND EXISTS (SELECT 1 FROM iam.group_materialized_members(b.group_id) e WHERE e.user_id = u.id)))
                    END)
                ELSE false
              END
    )
$$;

-- Recursive group/leaf evaluator. The stub lets the body reference itself.
CREATE OR REPLACE FUNCTION iam.filter_node_matches(uid uuid, node jsonb)
RETURNS boolean LANGUAGE sql STABLE AS $$ SELECT false $$;

CREATE OR REPLACE FUNCTION iam.filter_node_matches(uid uuid, node jsonb)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT CASE
        WHEN node IS NULL OR node = 'null'::jsonb THEN true
        WHEN node ? 'rules' THEN
            (CASE WHEN (node->>'combinator') = 'or'
                  THEN EXISTS (SELECT 1 FROM jsonb_array_elements(node->'rules') r WHERE iam.filter_node_matches(uid, r))
                  ELSE NOT EXISTS (SELECT 1 FROM jsonb_array_elements(node->'rules') r WHERE NOT iam.filter_node_matches(uid, r))
             END) <> COALESCE((node->>'not')::boolean, false)
        ELSE iam.filter_leaf_matches(uid, node)
    END
$$;

-- Legacy flat filters (pre-0028) are an implicit AND of their present fields.
CREATE OR REPLACE FUNCTION iam.user_matches_legacy_filter(uid uuid, f jsonb)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM iam.iam_user u
        WHERE u.id = uid AND u.status = 'active'
          AND (COALESCE(f->>'q','') = ''
               OR u.username ILIKE '%'||(f->>'q')||'%'
               OR u.display_name ILIKE '%'||(f->>'q')||'%'
               OR COALESCE(u.email,'') ILIKE '%'||(f->>'q')||'%'
               OR COALESCE(u.employee_id,'') ILIKE '%'||(f->>'q')||'%')
          AND (COALESCE(f->>'employee_id_prefix','') = ''
               OR COALESCE(u.employee_id,'') LIKE (f->>'employee_id_prefix') || '%')
          AND (COALESCE(f->>'employee_id_from','') = ''
               OR COALESCE(u.employee_id,'') >= (f->>'employee_id_from'))
          AND (COALESCE(f->>'employee_id_to','') = ''
               OR COALESCE(u.employee_id,'') <= (f->>'employee_id_to'))
          AND (COALESCE(f->>'source_group_id','') = ''
               OR EXISTS (SELECT 1 FROM iam.group_materialized_members((f->>'source_group_id')::uuid) e WHERE e.user_id=u.id))
          AND (COALESCE(f->>'platform_id','') = ''
               OR EXISTS (SELECT 1 FROM iam.iam_group g
                          WHERE g.platform_id=(f->>'platform_id')::uuid AND g.status='active'
                            AND EXISTS (SELECT 1 FROM iam.group_materialized_members(g.id) e WHERE e.user_id=u.id)))
    )
$$;

CREATE OR REPLACE FUNCTION iam.user_matches_group_filter(uid uuid, f jsonb)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT CASE
        WHEN f IS NULL OR f = 'null'::jsonb THEN false
        WHEN f ? 'rules' THEN iam.filter_node_matches(uid, f)
        ELSE iam.user_matches_legacy_filter(uid, f)
    END
$$;
