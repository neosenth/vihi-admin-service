DROP INDEX IF EXISTS idx_admin_staff_active_email;
DROP INDEX IF EXISTS idx_admin_staff_linked_user;
DROP INDEX IF EXISTS idx_admin_audit_actor_created;
CREATE INDEX IF NOT EXISTS idx_admin_audit_actor_created
    ON admin_audit_logs(actor_user_id, created_at DESC);

ALTER TABLE admin_login_challenges
    ADD COLUMN IF NOT EXISTS user_id UUID;

ALTER TABLE admin_sessions
    ADD COLUMN IF NOT EXISTS user_id UUID;

UPDATE admin_login_challenges
SET user_id = admin_staff_members.linked_user_id
FROM admin_staff_members
WHERE admin_login_challenges.staff_member_id = admin_staff_members.id
  AND admin_login_challenges.user_id IS NULL;

UPDATE admin_sessions
SET user_id = admin_staff_members.linked_user_id
FROM admin_staff_members
WHERE admin_sessions.staff_member_id = admin_staff_members.id
  AND admin_sessions.user_id IS NULL;

ALTER TABLE admin_login_challenges
    ALTER COLUMN user_id SET NOT NULL;

ALTER TABLE admin_sessions
    ALTER COLUMN user_id SET NOT NULL;

ALTER TABLE admin_staff_members
    DROP CONSTRAINT IF EXISTS admin_staff_members_failed_login_count_check,
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS password_reset_required,
    DROP COLUMN IF EXISTS password_updated_at,
    DROP COLUMN IF EXISTS failed_login_count,
    DROP COLUMN IF EXISTS locked_until;

ALTER TABLE admin_staff_members
    ALTER COLUMN linked_user_id SET NOT NULL;

ALTER TABLE admin_staff_members
    RENAME COLUMN linked_user_id TO user_id;
