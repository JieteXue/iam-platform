-- Cross-platform groups: an admin-maintained catalog of platform-less groups,
-- public platform groups, and group-inclusion (dynamic or frozen snapshots).

ALTER TABLE iam.iam_group
    ADD COLUMN IF NOT EXISTS is_public boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS iam.iam_group_inclusion (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    target_group_id uuid NOT NULL REFERENCES iam.iam_group(id) ON DELETE CASCADE,
    source_group_id uuid NOT NULL REFERENCES iam.iam_group(id) ON DELETE CASCADE,
    mode            varchar(10) NOT NULL DEFAULT 'LIVE' CHECK (mode IN ('LIVE', 'FROZEN')),
    created_by      text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (target_group_id, source_group_id),
    CONSTRAINT chk_iam_group_inclusion_self CHECK (target_group_id <> source_group_id)
);

CREATE INDEX IF NOT EXISTS idx_iam_group_inclusion_target ON iam.iam_group_inclusion (target_group_id);
CREATE INDEX IF NOT EXISTS idx_iam_group_inclusion_source ON iam.iam_group_inclusion (source_group_id);

CREATE TABLE IF NOT EXISTS iam.iam_group_inclusion_member (
    inclusion_id uuid NOT NULL REFERENCES iam.iam_group_inclusion(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    PRIMARY KEY (inclusion_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_iam_group_inclusion_member_user ON iam.iam_group_inclusion_member (user_id);

-- Effective members of a group: direct rows + LIVE source groups (recursive) +
-- FROZEN snapshot rows. Each row keeps where it came from so the UI can label
-- inherited members and refuse to remove them individually.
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
$$;
