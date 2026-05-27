DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_user WHERE usename = current_user AND usesuper = true) THEN
        CREATE EXTENSION IF NOT EXISTS pgcrypto;
    ELSE
        IF NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pgcrypto') THEN
            RAISE EXCEPTION 'Extension "pgcrypto" is required before running admin schema as user %.', current_user;
        END IF;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS admin_staff_members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    linked_user_id UUID UNIQUE,
    email TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    role_key TEXT NOT NULL CHECK (role_key IN ('owner', 'super_admin', 'admin', 'moderator', 'verification_reviewer', 'support', 'analyst')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'revoked')),
    title TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    mfa_required BOOLEAN NOT NULL DEFAULT TRUE,
    password_hash TEXT NOT NULL DEFAULT '',
    password_reset_required BOOLEAN NOT NULL DEFAULT TRUE,
    password_updated_at TIMESTAMPTZ,
    failed_login_count INTEGER NOT NULL DEFAULT 0 CHECK (failed_login_count >= 0),
    locked_until TIMESTAMPTZ,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    suspended_at TIMESTAMPTZ,
    suspended_by UUID,
    revoked_at TIMESTAMPTZ,
    revoked_by UUID,
    last_admin_login_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_admin_staff_status ON admin_staff_members(status);
CREATE INDEX IF NOT EXISTS idx_admin_staff_role ON admin_staff_members(role_key);
CREATE INDEX IF NOT EXISTS idx_admin_staff_linked_user ON admin_staff_members(linked_user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_admin_staff_active_email
    ON admin_staff_members (LOWER(email))
    WHERE status <> 'revoked' AND email <> '';

CREATE TABLE IF NOT EXISTS admin_totp_credentials (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    staff_member_id UUID NOT NULL UNIQUE REFERENCES admin_staff_members(id) ON DELETE CASCADE,
    secret_ciphertext TEXT NOT NULL,
    issuer TEXT NOT NULL DEFAULT 'ViHi Console',
    label TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'active', 'revoked')),
    verified_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS admin_login_challenges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    challenge_hash TEXT NOT NULL UNIQUE,
    staff_member_id UUID NOT NULL REFERENCES admin_staff_members(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_admin_login_challenges_staff
    ON admin_login_challenges(staff_member_id, expires_at DESC);

CREATE TABLE IF NOT EXISTS admin_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    staff_member_id UUID NOT NULL REFERENCES admin_staff_members(id) ON DELETE CASCADE,
    session_token_hash TEXT NOT NULL UNIQUE,
    mfa_method TEXT NOT NULL DEFAULT 'totp',
    ip_address INET,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    revoked_by UUID
);

CREATE INDEX IF NOT EXISTS idx_admin_sessions_staff_active
    ON admin_sessions(staff_member_id, expires_at DESC)
    WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS admin_audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id TEXT NOT NULL DEFAULT '',
    actor_user_id UUID,
    actor_staff_id UUID,
    actor_role_key TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    reason_code TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    before_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    after_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip_address INET,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_admin_audit_actor_created
    ON admin_audit_logs(actor_staff_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_admin_audit_target_created
    ON admin_audit_logs(target_type, target_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_admin_audit_action_created
    ON admin_audit_logs(action, created_at DESC);
