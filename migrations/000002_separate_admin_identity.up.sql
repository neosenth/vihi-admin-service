DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_name = 'admin_staff_members'
          AND column_name = 'user_id'
    ) AND NOT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_name = 'admin_staff_members'
          AND column_name = 'linked_user_id'
    ) THEN
        ALTER TABLE admin_staff_members
            RENAME COLUMN user_id TO linked_user_id;
    END IF;
END $$;

ALTER TABLE admin_staff_members
    ALTER COLUMN linked_user_id DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS password_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS password_reset_required BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS password_updated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS failed_login_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS locked_until TIMESTAMPTZ;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'admin_staff_members_failed_login_count_check'
    ) THEN
        ALTER TABLE admin_staff_members
            ADD CONSTRAINT admin_staff_members_failed_login_count_check
            CHECK (failed_login_count >= 0);
    END IF;
END $$;

ALTER TABLE admin_login_challenges
    DROP COLUMN IF EXISTS user_id;

ALTER TABLE admin_sessions
    DROP COLUMN IF EXISTS user_id;

CREATE INDEX IF NOT EXISTS idx_admin_staff_linked_user
    ON admin_staff_members(linked_user_id);

CREATE UNIQUE INDEX IF NOT EXISTS idx_admin_staff_active_email
    ON admin_staff_members (LOWER(email))
    WHERE status <> 'revoked' AND email <> '';

DROP INDEX IF EXISTS idx_admin_audit_actor_created;
CREATE INDEX IF NOT EXISTS idx_admin_audit_actor_created
    ON admin_audit_logs(actor_staff_id, created_at DESC);
