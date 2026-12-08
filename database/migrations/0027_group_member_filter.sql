-- Dynamic ("smart") groups: a group may carry a member filter that is evaluated
-- live, so people who register later and match the filter join automatically.
ALTER TABLE iam.iam_group
    ADD COLUMN IF NOT EXISTS member_filter jsonb;

-- Does an active user match a stored member filter? All present criteria are
-- AND-ed. Mirrors store.memberFilterWhere for the filter fields we support.
-- Filters must not reference each other cyclically through source_group_id.
CREATE OR REPLACE FUNCTION iam.user_matches_group_filter(uid uuid, f jsonb)
RETURNS boolean
LANGUAGE sql STABLE AS $$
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
               OR EXISTS (SELECT 1 FROM iam.group_effective_members((f->>'source_group_id')::uuid) e WHERE e.user_id=u.id))
          AND (COALESCE(f->>'platform_id','') = ''
               OR EXISTS (
                    WITH RECURSIVE pg(id) AS (
                        SELECT id FROM iam.iam_group WHERE platform_id=(f->>'platform_id')::uuid AND status='active'
                        UNION
                        SELECT i.source_group_id FROM pg JOIN iam.iam_group_inclusion i ON i.target_group_id=pg.id AND i.mode='LIVE'
                    )
                    SELECT 1 FROM iam.iam_group_member m WHERE m.group_id IN (SELECT id FROM pg) AND m.user_id=u.id AND m.status='active'
                    UNION
                    SELECT 1 FROM iam.iam_group_inclusion i
                    JOIN iam.iam_group_inclusion_member im ON im.inclusion_id=i.id
                    WHERE i.target_group_id IN (SELECT id FROM pg) AND i.mode='FROZEN' AND im.user_id=u.id
               ))
    )
$$;

-- Effective members of a group: direct rows + LIVE source groups (recursive) +
-- FROZEN snapshot rows + members matching the group's own (or a live source's)
-- dynamic member filter.
CREATE OR REPLACE FUNCTION iam.group_effective_members(root uuid)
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
    UNION ALL
    SELECT u.id, false, NULL::uuid, NULL::uuid, NULL::timestamptz
    FROM iam.iam_group g
    JOIN iam.iam_user u ON iam.user_matches_group_filter(u.id, g.member_filter)
    WHERE g.id = root AND g.member_filter IS NOT NULL
    UNION ALL
    SELECT u.id, false, l.inclusion_id, l.source_group_id, NULL::timestamptz
    FROM live l
    JOIN iam.iam_group g ON g.id = l.source_group_id AND g.member_filter IS NOT NULL
    JOIN iam.iam_user u ON iam.user_matches_group_filter(u.id, g.member_filter)
$$;
