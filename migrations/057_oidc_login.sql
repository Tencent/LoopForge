-- LOCAL PATCH: enterprise OIDC sign-in.
--
-- Run once per database before the patched platform starts:
--   mysql -u loopforge -p loopforge < migrations/057_oidc_login.sql
-- CREATE TABLE IF NOT EXISTS keeps it safe to re-run.
--
-- oidc_identities maps an (issuer, subject) pair from the identity provider to
-- a LoopForge account. subject is the provider's stable identifier (OIDC "sub"),
-- never a display name or e-mail, so a rename cannot create a second account.
-- linked_at / linked_by record who attached it ('' or 'self-service').
CREATE TABLE IF NOT EXISTS oidc_identities (
    issuer    VARBINARY(512) NOT NULL,
    subject   VARBINARY(255) NOT NULL,
    user_id   BIGINT NOT NULL,
    linked_at DATETIME(3) NULL,
    linked_by VARCHAR(64) NOT NULL DEFAULT '',
    PRIMARY KEY (issuer, subject),
    KEY idx_oidc_identities_user (user_id)
);

-- oidc_logins holds one row per in-flight authorization-code flow: state and
-- browser bind it to one tab, nonce and verifier carry PKCE. link_user_id is 0
-- for a normal sign-in and set when the flow is attaching an identity to an
-- existing account instead.
CREATE TABLE IF NOT EXISTS oidc_logins (
    state        VARCHAR(64) NOT NULL PRIMARY KEY,
    browser      VARCHAR(64) NOT NULL,
    nonce        VARCHAR(64) NOT NULL,
    verifier     VARCHAR(64) NOT NULL,
    return_path  TEXT NOT NULL,
    expires_at   DATETIME(3) NOT NULL,
    link_user_id BIGINT NOT NULL DEFAULT 0,
    KEY idx_oidc_logins_expires (expires_at)
);
