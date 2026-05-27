DROP INDEX IF EXISTS idx_admin_audit_action_created;
DROP INDEX IF EXISTS idx_admin_audit_target_created;
DROP INDEX IF EXISTS idx_admin_audit_actor_created;
DROP TABLE IF EXISTS admin_audit_logs;

DROP INDEX IF EXISTS idx_admin_sessions_staff_active;
DROP TABLE IF EXISTS admin_sessions;

DROP INDEX IF EXISTS idx_admin_login_challenges_staff;
DROP TABLE IF EXISTS admin_login_challenges;

DROP TABLE IF EXISTS admin_totp_credentials;

DROP INDEX IF EXISTS idx_admin_staff_active_email;
DROP INDEX IF EXISTS idx_admin_staff_linked_user;
DROP INDEX IF EXISTS idx_admin_staff_role;
DROP INDEX IF EXISTS idx_admin_staff_status;
DROP TABLE IF EXISTS admin_staff_members;
