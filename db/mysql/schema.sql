-- Portcullis MySQL metadata schema (first domain).
--
-- Applied automatically by the MySQL container on FIRST boot:
--   docker compose ... mounts this file into /docker-entrypoint-initdb.d/
-- Init scripts run only when the data volume is empty. For an existing volume,
-- apply manually:
--   docker exec -i <mysql-container> mysql -u<user> -p<password> <db> < db/mysql/schema.sql
--
-- This is the recorded schema; there is no migration ledger. New tables are
-- appended here per migrated domain, and environments are brought to date by
-- re-running the file (all statements are IF NOT EXISTS).
--
-- Identity convention: entity primary keys are MySQL-native BIGINT
-- AUTO_INCREMENT. A column stays CHAR(36) only when it holds an id owned by the
-- PostgreSQL store (flow/grant/ephemeral-run snapshots) or a non-entity
-- correlation value (HTTP request_id, event correlation/causation ids).
--
-- First domain: the prototype's database-detail metadata, keyed by the
-- catalog row id (t_databases.id); no cross-database foreign key. Nullable
-- columns stay null until collection/CMDB integration lands — the API returns
-- null and the UI renders "未采集".

create table if not exists t_database (
    database_id bigint not null,
    business_level char(1) null,
    environment varchar(32) null,
    engine_version varchar(32) null,
    charset_name varchar(64) null,
    collation_name varchar(64) null,
    instance_id varchar(128) null,
    region varchar(64) null,
    idc varchar(64) null,
    deployment varchar(64) null,
    zone varchar(64) null,
    binlog_status varchar(32) null,
    sync_mode varchar(32) null,
    expires_at datetime(6) null,
    attributes json null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (database_id),
    key idx_t_database_environment (environment),
    key idx_t_database_level (business_level),
    constraint chk_t_database_level
        check (business_level is null or business_level in ('A', 'B', 'C'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Latest collected per-table statistics for the database detail page. The
-- collector is a separate job; rows may be absent until the first run.
create table if not exists t_database_table_stats (
    database_id bigint not null,
    table_name varchar(128) not null,
    row_count bigint null,
    size_bytes bigint null,
    last_changed_at datetime(6) null,
    collected_at datetime(6) not null,
    primary key (database_id, table_name)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- Announcements: append-only revisions plus a singleton publication pointer.
-- A revision is never mutated; publishing moves the pointer under an
-- optimistic lock (version). `category`/`pinned` back the admin form in the
-- prototype (维护 / 发布 / 安全 + 置顶显示).
-- ---------------------------------------------------------------------------
create table if not exists t_announcement_revisions (
    id bigint not null auto_increment,
    revision_number bigint not null,
    title varchar(200) not null,
    -- maintenance | release | security
    category varchar(16) not null,
    pinned tinyint(1) not null default 0,
    markdown_source text not null,
    sanitized_html mediumtext not null,
    content_sha256 char(64) not null,
    sanitizer_policy_version varchar(32) not null,
    created_by_user_id_snapshot bigint not null,
    created_by_username_snapshot varchar(128) null,
    created_at datetime(6) not null,
    primary key (id),
    -- Concurrent creates allocate the next number with INSERT ... SELECT MAX+1;
    -- this unique key arbitrates the loser so the service can retry.
    unique key uk_t_announcement_revisions_number (revision_number),
    constraint chk_t_announcement_revisions_category
        check (category in ('maintenance', 'release', 'security'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_announcement_publication (
    -- Single-row table: the pointer to the currently published revision.
    singleton tinyint not null default 1,
    announcement_revision_id bigint not null,
    published_by_user_id_snapshot bigint not null,
    published_by_username_snapshot varchar(128) null,
    published_at datetime(6) not null,
    version bigint not null default 1,
    updated_at datetime(6) not null,
    primary key (singleton),
    constraint chk_t_announcement_publication_singleton check (singleton = 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- Unified work orders (metadata layer only; execution tables stay per-type and
-- are re-keyed later on (work_order_id, stage_position)).
--
-- PostgreSQL design -> MySQL translation:
--   uuid                     -> bigint auto_increment (entity ids)
--   jsonb                    -> json (JSON path extraction below)
--   timestamptz              -> datetime(6) (UTC)
--   bytea                    -> longblob
--   generated `(attributes->'datasources'->0->>'id')::uuid`
--                            -> cast(json_unquote(json_extract(...)) as unsigned) stored
--   partial unique index     -> generated active_key + unique key (NULLs do not collide)
-- ---------------------------------------------------------------------------

create table if not exists t_work_orders (
    id bigint not null auto_increment,
    -- Pure numeric: YYYYMMDD + random suffix (e.g. 20261201004217).
    -- No type prefix; order_type is the discriminator. Historical rows keep
    -- their original value. NULL while the order is still a draft.
    display_number varchar(20) null,
    -- sql_change | data_export | database_access
    order_type varchar(32) not null,
    -- Unified state vocabulary (state_detail nuance stays in attributes).
    state varchar(32) not null,
    reason varchar(4096) null,
    submitter_user_id_snapshot bigint not null,
    submitter_username_snapshot varchar(128) null,
    submitter_display_name_snapshot varchar(128) null,
    flow_id_snapshot char(36) null,
    source_work_order_id bigint null,
    attributes json not null,
    primary_database_id bigint generated always as (cast(json_unquote(json_extract(attributes, '$.databases[0].id')) as unsigned)) stored,
    sql_kind varchar(16) generated always as (json_unquote(json_extract(attributes, '$.sql_kind'))) stored,
    version bigint not null default 1,
    create_time datetime(6) not null,
    -- Last write time: equals create_time for submitted orders, moves on every
    -- draft save.
    update_time datetime(6) not null,
    end_time datetime(6) null,
    primary key (id),
    unique key uk_t_work_orders_display_number (display_number),
    key idx_t_work_orders_type_state (order_type, state, create_time),
    key idx_t_work_orders_database (primary_database_id, create_time),
    key idx_t_work_orders_sql_kind (order_type, sql_kind),
    key idx_t_work_orders_submitter (submitter_user_id_snapshot, create_time),
    constraint chk_t_work_orders_order_type
        check (order_type in ('sql_change', 'data_export', 'database_access')),
    constraint chk_t_work_orders_state check (state in (
        'draft',
        'pending_approval', 'pending_execution', 'executing', 'completed',
        'partially_completed', 'failed', 'partially_failed', 'cancelled',
        'rejected', 'withdrawn', 'expired', 'blocked', 'unknown', 'invalid'
    )),
    -- sql_kind is required for submitted sql_change orders and forbidden for
    -- the other types. Drafts may leave it NULL until the SQL is filled in.
    -- `is not null` is explicit: a CHECK passes on UNKNOWN (NULL), so
    -- `sql_kind in (...)` alone would silently accept a missing kind.
    constraint chk_t_work_orders_sql_kind check (
        (state = 'draft' and (sql_kind is null or sql_kind in ('ddl', 'dml', 'rollback')))
        or (state <> 'draft' and order_type = 'sql_change' and sql_kind is not null and sql_kind in ('ddl', 'dml', 'rollback'))
        or (state <> 'draft' and order_type <> 'sql_change' and sql_kind is null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Shared approval kernel. scope=stage carries the SQL-change stage position;
-- scope=order covers export and database-access approvals.
create table if not exists t_work_order_approval_steps (
    id bigint not null auto_increment,
    work_order_id bigint not null,
    scope varchar(16) not null,
    stage_position int null,
    position int not null,
    state varchar(16) not null,
    -- The decision act lives on the step: one step = one level of approval.
    -- Candidate approvers are listed in t_work_order_approval_actors.
    decided_at datetime(6) null,
    decided_by_user_id_snapshot bigint null,
    decided_by_username_snapshot varchar(128) null,
    decided_by_display_name_snapshot varchar(128) null,
    decision varchar(16) null,
    comment varchar(4096) null,
    -- One live step per order (scope=order) or per stage (scope=stage):
    -- MySQL has no partial unique index, so encode it and let NULLs skip.
    active_key varchar(96)
        generated always as (
            case
                when state = 'pending'
                then concat(work_order_id, ':', scope, ':', coalesce(stage_position, 0))
            end
        ) stored,
    primary key (id),
    unique key uk_t_work_order_steps_active (active_key),
    key idx_t_work_order_steps_order (work_order_id, scope, stage_position, position),
    constraint chk_t_work_order_steps_state check (state in ('pending', 'approved', 'rejected')),
    constraint chk_t_work_order_steps_decision
        check (decision is null or decision in ('approved', 'rejected')),
    constraint chk_t_work_order_steps_scope check (scope in ('order', 'stage')),
    constraint chk_t_work_order_steps_stage check (
        (scope = 'order' and stage_position is null)
        or (scope = 'stage' and stage_position is not null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Frozen approvers per step (user snapshots survive user deletion).
create table if not exists t_work_order_approval_actors (
    id bigint not null auto_increment,
    step_id bigint not null,
    reviewer_user_id_snapshot bigint not null,
    username_snapshot varchar(128) null,
    display_name_snapshot varchar(128) null,
    -- database_owner | admin | fixed_user
    actor_role varchar(32) null,
    is_builtin_admin_snapshot tinyint(1) not null default 0,
    user_version_snapshot bigint null,
    user_created_at_snapshot datetime(6) null,
    user_updated_at_snapshot datetime(6) null,
    primary key (id),
    key idx_t_work_order_actors_step (step_id),
    key idx_t_work_order_actors_reviewer (reviewer_user_id_snapshot),
    constraint chk_t_work_order_actors_role
        check (actor_role is null or actor_role in ('database_owner', 'admin', 'fixed_user'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Review result of one SQL-change precheck run. The owning order stores the
-- ordered ids in attributes.precheck_ids: the newest id is the current result
-- shown on the detail page, and submission appends the frozen one. Results stay
-- out of the order row so a 100k-statement script never bloats a detail read.
create table if not exists t_sql_ticket_precheck (
    id bigint not null auto_increment,
    work_order_id bigint not null,
    -- sha256 of the SQL this run reviewed; editing the draft SQL after a run
    -- leaves the stored result in place (the UI marks it stale).
    sql_hash char(64) not null,
    statement_count int not null,
    finding_count int not null,
    blocking_count int not null,
    warning_count int not null,
    -- Distinct warning titles rendered as chips on the detail page.
    hints json null,
    -- Array of {statement_ordinal, statement_kind, blocked, findings: [...]}.
    results json not null,
    -- Set on the run created by submission; later prechecks are rejected.
    frozen tinyint(1) not null default 0,
    created_at datetime(6) not null,
    primary key (id),
    key idx_t_sql_ticket_precheck_order (work_order_id, created_at),
    constraint chk_t_sql_ticket_precheck_counts check (
        statement_count >= 0 and finding_count >= 0
        and blocking_count >= 0 and warning_count >= 0
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Query members per database. The creator row is inserted when the database
-- is created (source=creator); owner/admin grants add rows. Replaces the
-- flow-scoped query_grants for the database-first surfaces.
create table if not exists t_database_members (
    id bigint not null auto_increment,
    database_id bigint not null,
    user_id bigint not null,
    username_snapshot varchar(128) null,
    display_name_snapshot varchar(128) null,
    -- creator | owner | admin
    source varchar(16) not null,
    granted_by_user_id bigint null,
    can_query tinyint(1) not null default 1,
    created_at datetime(6) not null,
    primary key (id),
    unique key uk_t_database_members (database_id, user_id),
    key idx_t_database_members_user (user_id),
    constraint chk_t_database_members_source
        check (source in ('creator', 'owner', 'admin'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Work-order type -> approval/task flow template. The old flow configuration
-- tables (flows/flow_stages/flow_approval_*) stay as templates; this mapping
-- binds them to order types instead of datasources. sql_kind is reserved for
-- future per-kind chains and is null for the single default SQL-change chain.
create table if not exists t_flow_order_types (
    flow_id char(36) not null,
    order_type varchar(32) not null,
    -- 'none' is the sentinel for "no per-kind chain" (MySQL PK parts cannot be NULL).
    sql_kind varchar(16) not null default 'none',
    is_default tinyint(1) not null default 1,
    created_at datetime(6) not null,
    primary key (flow_id, order_type, sql_kind),
    key idx_t_flow_order_types_type (order_type, sql_kind, is_default),
    constraint chk_t_flow_order_types_kind check (
        (order_type = 'sql_change' and sql_kind in ('none', 'ddl', 'dml', 'rollback'))
        or (order_type <> 'sql_change' and sql_kind = 'none')
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Identity domain (users / sessions / identity providers). The identity GORM
-- models are also used by the non-MySQL test stores, so the repository
-- resolves the physical name through settingsmodel.Table: MySQL uses the t_
-- prefix like every other metadata table. auth_sessions is not backfilled:
-- existing sessions are invalidated and users sign in again.
create table if not exists t_users (
    id bigint not null auto_increment,
    username varchar(64) not null,
    password_hash text null,
    display_name varchar(255) not null,
    email varchar(320) null,
    is_builtin_admin tinyint(1) not null default 0,
    role varchar(16) not null default 'user',
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    -- Generated flag: MySQL has no partial unique index, so the single builtin
    -- administrator is enforced by a unique key that ignores ordinary rows.
    builtin_admin_flag tinyint(1) generated always as (
        case when is_builtin_admin then 1 else null end
    ) stored,
    primary key (id),
    unique key uk_t_users_username (username),
    unique key uk_t_users_single_builtin_admin (builtin_admin_flag),
    constraint chk_t_users_admin_identity check (is_builtin_admin = 0 or username = 'admin'),
    constraint chk_t_users_admin_role check (is_builtin_admin = 0 or role = 'admin'),
    constraint chk_t_users_role check (role in ('user', 'admin')),
    constraint chk_t_users_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_auth_sessions (
    id bigint not null auto_increment,
    user_id bigint not null,
    token_hash char(64) not null,
    csrf_hash char(64) not null,
    created_at datetime(6) not null,
    last_seen_at datetime(6) not null,
    expires_at datetime(6) not null,
    revoked_at datetime(6) null,
    revoke_reason varchar(64) null,
    primary key (id),
    unique key uk_t_auth_sessions_token_hash (token_hash),
    key idx_t_auth_sessions_active_user (user_id, expires_at),
    constraint chk_t_auth_sessions_revoke_pair check ((revoked_at is null) = (revoke_reason is null))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_identity_providers (
    id bigint not null auto_increment,
    provider_key varchar(64) not null,
    provider_kind varchar(16) not null,
    display_name varchar(64) not null,
    enabled tinyint(1) not null default 0,
    configuration json not null,
    configuration_hash char(64) not null,
    secret_ciphertext longblob null,
    secret_nonce longblob null,
    secret_key_id varchar(64) null,
    secret_algorithm varchar(32) null,
    version bigint not null default 1,
    created_by_user_id bigint not null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    -- Generated flag: at most one LDAP provider.
    ldap_flag tinyint(1) generated always as (
        case when provider_kind = 'ldap' then 1 else null end
    ) stored,
    primary key (id),
    unique key uk_t_identity_providers_key (provider_key),
    unique key uk_t_identity_providers_single_ldap (ldap_flag),
    constraint chk_t_identity_providers_kind check (provider_kind in ('ldap', 'oidc')),
    constraint chk_t_identity_providers_secret_algorithm check (
        secret_algorithm is null or secret_algorithm = 'aes-256-gcm'
    ),
    constraint chk_t_identity_providers_secret_envelope check (
        (secret_ciphertext is null and secret_nonce is null and secret_key_id is null and secret_algorithm is null)
        or (secret_ciphertext is not null and secret_nonce is not null and secret_key_id is not null and secret_algorithm is not null)
    ),
    constraint chk_t_identity_providers_oidc_secret check (
        provider_kind <> 'oidc' or secret_ciphertext is not null
    ),
    constraint chk_t_identity_providers_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_external_identities (
    id bigint not null auto_increment,
    user_id bigint not null,
    provider_kind varchar(16) not null,
    provider_key varchar(64) not null,
    external_subject varchar(255) not null,
    created_at datetime(6) not null,
    primary key (id),
    unique key uk_t_external_identities_subject (provider_kind, provider_key, external_subject),
    constraint chk_t_external_identities_kind check (provider_kind in ('oidc', 'ldap')),
    constraint chk_t_external_identities_not_admin check (external_subject <> 'admin')
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_admin_login_security (
    user_id bigint not null,
    failed_attempts smallint not null default 0,
    locked_at datetime(6) null,
    updated_at datetime(6) not null,
    primary key (user_id),
    constraint chk_t_admin_login_security_attempts check (failed_attempts between 0 and 5),
    constraint chk_t_admin_lock_consistency check ((failed_attempts = 5) = (locked_at is not null))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- Database identity (Phase B: moved off the PostgreSQL metadata store).
-- t_database stays the CMDB profile overlay keyed by t_databases.id;
-- t_databases carries the connection identity, and the credential/TLS tables
-- hold the per-purpose secret envelopes. Domain vocabulary is "database"
-- (the v1 product rename of 数据源).
-- ---------------------------------------------------------------------------
create table if not exists t_databases (
    id bigint not null auto_increment,
    name varchar(128) not null,
    engine varchar(16) not null,
    compatibility_mode varchar(16) not null,
    deployment_kind varchar(16) not null default 'native',
    host varchar(255) not null,
    port int not null,
    database_name varchar(255) null,
    version_constraint varchar(128) null,
    enabled tinyint(1) not null default 1,
    test_purpose varchar(16) not null default 'review',
    identity_fingerprint char(64) null,
    metadata json null,
    version bigint not null default 1,
    created_by_user_id bigint not null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    unique key uk_t_databases_name (name),
    key idx_t_databases_created_by (created_by_user_id),
    constraint chk_t_databases_engine
        check (engine in ('mysql', 'postgresql', 'tidb', 'oceanbase', 'polardb')),
    constraint chk_t_databases_mode check (compatibility_mode in ('mysql', 'postgresql')),
    constraint chk_t_databases_kind check (deployment_kind in ('native', 'cloud')),
    constraint chk_t_databases_port check (port between 1 and 65535),
    constraint chk_t_databases_purpose
        check (test_purpose in ('review', 'query', 'execution'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- One enabled credential per purpose. The stored generated column turns the
-- partial unique index (PostgreSQL: where enabled) into a portable MySQL key:
-- disabled rows carry NULL and are therefore not constrained.
create table if not exists t_database_credentials (
    id bigint not null auto_increment,
    database_id bigint not null,
    purpose varchar(16) not null,
    credential_ciphertext longblob not null,
    credential_nonce varbinary(64) not null,
    credential_key_id varchar(128) not null,
    credential_algorithm varchar(32) not null default 'aes-256-gcm',
    enabled tinyint(1) not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    active_purpose varchar(16)
        generated always as (case when enabled then purpose else null end) stored,
    primary key (id),
    unique key uk_t_database_credentials_active (database_id, active_purpose),
    key idx_t_database_credentials_db (database_id),
    constraint chk_t_database_credentials_purpose
        check (purpose in ('review', 'query', 'execution')),
    constraint chk_t_database_credentials_alg
        check (credential_algorithm = 'aes-256-gcm')
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_database_tls_materials (
    id bigint not null auto_increment,
    database_id bigint not null,
    purpose varchar(16) not null,
    verify_server tinyint(1) not null default 1,
    server_name varchar(255) null,
    material_ciphertext longblob null,
    material_nonce varbinary(64) null,
    material_key_id varchar(128) null,
    material_algorithm varchar(32) null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    unique key uk_t_database_tls (database_id, purpose),
    constraint chk_t_database_tls_purpose
        check (purpose in ('review', 'query', 'execution')),
    constraint chk_t_database_tls_alg
        check (material_algorithm is null or material_algorithm = 'aes-256-gcm'),
    constraint chk_t_database_tls_envelope check (
        (material_ciphertext is null and material_nonce is null
            and material_key_id is null and material_algorithm is null)
        or (material_ciphertext is not null and material_nonce is not null
            and material_key_id is not null and material_algorithm is not null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- SQL performance diagnostics (Phase C: moved off the PostgreSQL metadata
-- store). Columns mirror the frozen PostgreSQL schema; timestamps are
-- datetime(6), entity uuid columns are bigint, bytea is longblob, jsonb is json.
-- The per-database column keeps the historical name datasource_id until the
-- MySQL diagnostics models land; tables are already database-vocabulary.
-- ---------------------------------------------------------------------------
create table if not exists t_database_diagnostics_configs (
    id bigint not null auto_increment,
    datasource_id bigint not null,
    enabled tinyint(1) not null default 0,
    interval_seconds int not null default 60,
    effective_interval_seconds int not null default 60,
    top_n int not null default 200,
    state varchar(32) not null default 'disabled',
    last_probe_state varchar(32) not null default 'collection_failed',
    last_probe_at datetime(6) null,
    last_collected_at datetime(6) null,
    last_manual_snapshot_at datetime(6) null,
    consecutive_failures int not null default 0,
    paused_reason varchar(255) null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    unique key uk_t_database_diagnostics_config (datasource_id),
    key idx_t_database_diagnostics_config_enabled (enabled, state),
    constraint chk_t_database_diagnostics_config_interval
        check (interval_seconds in (0, 60, 90, 120, 300)),
    constraint chk_t_database_diagnostics_config_effective
        check (effective_interval_seconds between 0 and 600),
    constraint chk_t_database_diagnostics_config_topn check (top_n between 50 and 500),
    constraint chk_t_database_diagnostics_config_state
        check (state in ('disabled', 'active', 'degraded', 'paused_on_failure')),
    constraint chk_t_database_diagnostics_config_probe
        check (last_probe_state in ('ready', 'stats_disabled', 'insufficient_privilege',
            'unsupported_engine', 'no_samples', 'collection_failed')),
    constraint chk_t_database_diagnostics_config_failures check (consecutive_failures >= 0),
    constraint chk_t_database_diagnostics_config_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_diagnostics_instance_leases (
    id bigint not null auto_increment,
    server_identity_fingerprint varchar(128) not null,
    datasource_id bigint not null,
    holder_id varchar(128) not null,
    lease_expires_at datetime(6) not null,
    last_collected_at datetime(6) null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    unique key uk_t_diagnostics_lease_fp (server_identity_fingerprint),
    key idx_t_diagnostics_lease_expires (lease_expires_at),
    constraint chk_t_diagnostics_lease_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_sql_diagnostics_snapshots (
    id bigint not null auto_increment,
    datasource_id bigint not null,
    engine varchar(16) not null,
    trigger_kind varchar(16) not null,
    probe_state varchar(32) not null,
    top_n int not null,
    statement_count int not null default 0,
    duration_ms int not null default 0,
    reset_detected tinyint(1) not null default 0,
    gap_detected tinyint(1) not null default 0,
    failure_reason varchar(255) null,
    sampled_at datetime(6) not null,
    created_at datetime(6) not null,
    primary key (id),
    key idx_t_sql_diagnostics_snapshots_ds (datasource_id, sampled_at),
    constraint chk_t_sql_diagnostics_snapshots_engine
        check (engine in ('mysql', 'postgresql', 'tidb', 'oceanbase', 'polardb')),
    constraint chk_t_sql_diagnostics_snapshots_trigger
        check (trigger_kind in ('scheduled', 'manual')),
    constraint chk_t_sql_diagnostics_snapshots_probe
        check (probe_state in ('ready', 'stats_disabled', 'insufficient_privilege',
            'unsupported_engine', 'no_samples', 'collection_failed')),
    constraint chk_t_sql_diagnostics_snapshots_topn check (top_n between 50 and 500),
    constraint chk_t_sql_diagnostics_snapshots_count check (statement_count >= 0),
    constraint chk_t_sql_diagnostics_snapshots_duration check (duration_ms >= 0)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_sql_diagnostics_statements (
    id bigint not null auto_increment,
    datasource_id bigint not null,
    engine varchar(16) not null,
    engine_fingerprint varchar(255) not null,
    portcullis_fingerprint varchar(255) null,
    database_or_schema varchar(255) not null default '',
    template_status varchar(16) not null default 'not_fetched',
    template_ciphertext longblob null,
    template_nonce varbinary(64) null,
    template_key_id varchar(128) null,
    template_algorithm varchar(32) null,
    template_fetched_at datetime(6) null,
    latest_snapshot_id bigint null,
    latest_calls_total bigint not null default 0,
    latest_total_exec_time_ms double not null default 0,
    latest_rows_examined_or_shared_blks_read_total bigint not null default 0,
    latest_rows_sent_or_rows_returned_total bigint not null default 0,
    latest_lock_time_ms_or_temp_blks_written_total double not null default 0,
    latest_plans_total bigint null,
    latest_total_plan_time_ms double null,
    latest_temp_blks_read_total bigint null,
    latest_shared_blks_hit_total bigint null,
    first_seen_at datetime(6) not null,
    last_seen_at datetime(6) not null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    unique key uk_t_sql_diagnostics_statements_fp (datasource_id, engine_fingerprint),
    key idx_t_sql_diagnostics_statements_seen (datasource_id, last_seen_at),
    constraint chk_t_sql_diagnostics_statements_engine
        check (engine in ('mysql', 'postgresql', 'tidb', 'oceanbase', 'polardb')),
    constraint chk_t_sql_diagnostics_statements_template
        check (template_status in ('not_fetched', 'available', 'unavailable')),
    constraint chk_t_sql_diagnostics_statements_alg
        check (template_algorithm is null or template_algorithm = 'aes-256-gcm'),
    constraint chk_t_sql_diagnostics_statements_envelope check (
        (template_ciphertext is null and template_nonce is null
            and template_key_id is null and template_algorithm is null)
        or (template_ciphertext is not null and template_nonce is not null
            and template_key_id is not null and template_algorithm is not null)
    ),
    constraint chk_t_sql_diagnostics_statements_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_sql_diagnostics_bucket_metrics (
    id bigint not null auto_increment,
    datasource_id bigint not null,
    statement_id bigint not null,
    snapshot_id bigint not null,
    bucket_start datetime(6) not null,
    bucket_end datetime(6) not null,
    coverage_mode varchar(32) not null,
    calls_total bigint not null default 0,
    total_exec_time_ms double not null default 0,
    rows_examined_or_shared_blks_read_total bigint not null default 0,
    rows_sent_or_rows_returned_total bigint not null default 0,
    lock_time_ms_or_temp_blks_written_total double not null default 0,
    delta_calls bigint not null default 0,
    delta_exec_time_ms double not null default 0,
    avg_exec_time_ms double not null default 0,
    delta_rows_examined_or_shared_blks_read bigint not null default 0,
    delta_rows_sent_or_rows_returned bigint not null default 0,
    delta_lock_time_ms_or_temp_blks_written double not null default 0,
    delta_plans bigint null,
    delta_plan_time_ms double null,
    delta_temp_blks_read bigint null,
    delta_shared_blks_hit bigint null,
    reset_detected tinyint(1) not null default 0,
    first_observed tinyint(1) not null default 0,
    created_at datetime(6) not null,
    primary key (id),
    unique key uk_t_sql_diagnostics_bucket (snapshot_id, statement_id),
    key idx_t_sql_diagnostics_bucket_ds (datasource_id, bucket_end),
    key idx_t_sql_diagnostics_bucket_stmt (statement_id, bucket_end),
    constraint chk_t_sql_diagnostics_bucket_coverage
        check (coverage_mode in ('cumulative_only', 'window_delta',
            'reset_or_gap', 'unobserved_below_top_n')),
    constraint chk_t_sql_diagnostics_bucket_calls check (calls_total >= 0),
    constraint chk_t_sql_diagnostics_bucket_exec check (total_exec_time_ms >= 0),
    constraint chk_t_sql_diagnostics_bucket_dcalls check (delta_calls >= 0),
    constraint chk_t_sql_diagnostics_bucket_dexec check (delta_exec_time_ms >= 0),
    constraint chk_t_sql_diagnostics_bucket_avg check (avg_exec_time_ms >= 0)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_sql_diagnostics_ai_reports (
    id bigint not null auto_increment,
    datasource_id bigint not null,
    statement_id bigint not null,
    user_id bigint not null,
    window_start datetime(6) not null,
    window_end datetime(6) not null,
    coverage_mode varchar(32) not null,
    report_ciphertext longblob not null,
    report_nonce varbinary(64) not null,
    report_key_id varchar(128) not null,
    report_algorithm varchar(32) not null default 'aes-256-gcm',
    candidate_sql_ciphertext longblob null,
    candidate_sql_nonce varbinary(64) null,
    candidate_sql_key_id varchar(128) null,
    candidate_sql_algorithm varchar(32) null,
    candidate_sql_hmac varbinary(128) null,
    candidate_sql_hmac_key_id varchar(128) null,
    candidate_statement_kind varchar(16) null,
    submission_state varchar(32) not null default 'draft_ready',
    flow_id char(36) null,
    ephemeral_run_id char(36) null,
    submitted_order_id bigint null,
    submitted_order_display_no varchar(64) null,
    expires_at datetime(6) not null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    key idx_t_sql_diagnostics_ai_stmt (statement_id, created_at),
    key idx_t_sql_diagnostics_ai_expires (expires_at),
    constraint chk_t_sql_diagnostics_ai_coverage
        check (coverage_mode in ('cumulative_only', 'window_delta',
            'reset_or_gap', 'unobserved_below_top_n')),
    constraint chk_t_sql_diagnostics_ai_report_alg
        check (report_algorithm = 'aes-256-gcm'),
    constraint chk_t_sql_diagnostics_ai_candidate_alg
        check (candidate_sql_algorithm is null or candidate_sql_algorithm = 'aes-256-gcm'),
    constraint chk_t_sql_diagnostics_ai_kind
        check (candidate_statement_kind is null or candidate_statement_kind in ('ddl', 'dml')),
    constraint chk_t_sql_diagnostics_ai_state
        check (submission_state in ('draft_ready', 'prechecked', 'submitted')),
    constraint chk_t_sql_diagnostics_ai_candidate_envelope check (
        (candidate_sql_ciphertext is null and candidate_sql_nonce is null
            and candidate_sql_key_id is null and candidate_sql_algorithm is null)
        or (candidate_sql_ciphertext is not null and candidate_sql_nonce is not null
            and candidate_sql_key_id is not null and candidate_sql_algorithm is not null)
    ),
    constraint chk_t_sql_diagnostics_ai_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_sql_diagnostics_order_links (
    id bigint not null auto_increment,
    datasource_id bigint not null,
    statement_id bigint not null,
    target_statement_id bigint null,
    change_order_id bigint not null,
    order_display_no varchar(64) not null,
    relation_kind varchar(64) not null,
    order_executed_at datetime(6) null,
    confirmed_by_user_id bigint not null,
    created_at datetime(6) not null,
    primary key (id),
    unique key uk_t_sql_diagnostics_order_link (statement_id, change_order_id),
    key idx_t_sql_diagnostics_order_link_ds (datasource_id, statement_id),
    constraint chk_t_sql_diagnostics_order_relation
        check (relation_kind in ('same_fingerprint',
            'rewritten_fingerprint_confirmed', 'index_or_schema_change'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- AI assistant (v1): session and message history. DML/DDL drafts are ordinary
-- t_work_orders drafts (state=draft); this domain keeps no second draft table.
-- Message bodies and titles are sealed with the platform payload key.
create table if not exists t_ai_assistant_sessions (
    id bigint not null auto_increment,
    user_id bigint not null,
    title_ciphertext longblob not null,
    title_nonce varbinary(64) not null,
    title_key_id varchar(128) not null,
    title_algorithm varchar(32) not null default 'aes-256-gcm',
    state varchar(16) not null default 'active',
    active_database_id bigint null,
    active_schema_name varchar(128) null,
    selected_draft_id bigint null,
    expires_at datetime(6) not null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    key idx_t_ai_assistant_sessions_owner (user_id, updated_at),
    constraint chk_t_ai_assistant_sessions_state
        check (state in ('active', 'deleted', 'expired'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

create table if not exists t_ai_assistant_messages (
    id bigint not null auto_increment,
    session_id bigint not null,
    user_id bigint not null,
    sequence bigint not null,
    role varchar(16) not null,
    capability varchar(32) not null,
    state varchar(16) not null,
    content_ciphertext longblob not null,
    content_nonce varbinary(64) not null,
    content_key_id varchar(128) not null,
    content_algorithm varchar(32) not null default 'aes-256-gcm',
    draft_ciphertext longblob null,
    draft_nonce varbinary(64) null,
    draft_key_id varchar(128) null,
    draft_algorithm varchar(32) null,
    failure_code int null,
    created_at datetime(6) not null,
    primary key (id),
    unique key uk_t_ai_assistant_messages_seq (session_id, sequence),
    key idx_t_ai_assistant_messages_user (user_id)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- AI provider configuration for the assistant. Rows are managed by the
-- product operator; the API key is sealed with the provider-secret key.
create table if not exists t_ai_providers (
    id bigint not null auto_increment,
    name varchar(128) not null,
    base_url varchar(512) not null,
    model_name varchar(128) not null,
    api_key_ciphertext longblob null,
    api_key_nonce varbinary(64) null,
    api_key_key_id varchar(128) null,
    api_key_algorithm varchar(32) null,
    enabled tinyint(1) not null default 1,
    priority int not null default 0,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    key idx_t_ai_providers_enabled (enabled, priority)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- Platform tables for the database-first v1 surface. These are the MySQL
-- counterparts of the PostgreSQL tables still used by /api/v1: settings,
-- audit/domain/outbox events, async tasks and database-scoped query state.
-- Type mapping follows the existing convention: entity uuid -> bigint,
-- timestamptz -> datetime(6), jsonb -> json, bytea -> longblob, inet ->
-- varchar(64). PostgreSQL partial indexes become plain composite indexes
-- (MySQL has no partial indexes); where the partial index enforced uniqueness
-- an active-key generated column is used instead.
--
-- Domains that still run on PostgreSQL (v4 review/execution/changeorder,
-- notification, workflow) are intentionally not mirrored yet.
-- ---------------------------------------------------------------------------

-- Product settings namespaces. `settings` is the JSON document; the row holds
-- the optimistic-lock version and the author of the last write.
create table if not exists t_system_settings (
    namespace varchar(32) not null,
    schema_version int not null,
    settings json not null,
    version bigint not null default 1,
    updated_by_user_id bigint not null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (namespace),
    constraint chk_t_system_settings_namespace
        check (namespace in ('general', 'query', 'execution', 'ai_budget', 'branding')),
    constraint chk_t_system_settings_schema_version check (schema_version >= 1),
    constraint chk_t_system_settings_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Append-only audit trail. Retention is exactly 90 days; the check keeps the
-- invariant that expiry is written as occurred_at + 90 days.
create table if not exists t_audit_events (
    id bigint not null auto_increment,
    event_type varchar(128) not null,
    actor_kind varchar(16) not null,
    actor_id bigint null,
    actor_username_snapshot varchar(255) null,
    resource_type varchar(128) not null,
    resource_id bigint null,
    action varchar(128) not null,
    outcome varchar(16) not null,
    request_id char(36) null,
    source_ip varchar(64) null,
    user_agent varchar(512) null,
    metadata json not null,
    occurred_at datetime(6) not null,
    expires_at datetime(6) not null,
    primary key (id),
    key idx_t_audit_events_time (occurred_at desc, id desc),
    key idx_t_audit_events_expiry (expires_at),
    key idx_t_audit_events_resource (resource_type, resource_id, occurred_at desc),
    constraint chk_t_audit_events_actor_kind
        check (actor_kind in ('user', 'system', 'worker', 'cli')),
    constraint chk_t_audit_events_outcome
        check (outcome in ('succeeded', 'denied', 'failed')),
    constraint chk_t_audit_events_retention
        check (expires_at = date_add(occurred_at, interval 90 day))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Domain events are the realtime/notification fan-out source: (subject,
-- sequence) is the per-aggregate ordering key. The auto-increment primary key
-- is the global delivery cursor for the MySQL realtime poller; the routing
-- columns carry the audience resolved at write time so every replica delivers
-- identically.
create table if not exists t_domain_events (
    id bigint not null auto_increment,
    event_type varchar(128) not null,
    envelope_type varchar(128) not null default 'unknown',
    subject varchar(255) not null,
    sequence bigint not null,
    correlation_id char(36) not null,
    causation_id char(36) null,
    actor json not null,
    event_data json not null,
    state varchar(32) null,
    target_user_ids json null,
    notify_admins tinyint(1) not null default 0,
    occurred_at datetime(6) not null,
    primary key (id),
    unique key uk_t_domain_events_subject_sequence (subject, sequence),
    key idx_t_domain_events_subject (subject, sequence),
    constraint chk_t_domain_events_sequence check (sequence >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Transactional outbox for notification delivery.
create table if not exists t_outbox_events (
    id bigint not null auto_increment,
    -- Source domain event; nullable because some writes (settings) publish an
    -- outbox row without a domain event.
    domain_event_id bigint null,
    event_type varchar(128) not null,
    subject varchar(255) not null,
    payload json not null,
    occurred_at datetime(6) not null,
    available_at datetime(6) not null,
    published_at datetime(6) null,
    delivery_attempts int not null default 0,
    last_failure_name varchar(255) null,
    lease_owner varchar(128) null,
    lease_expires_at datetime(6) null,
    primary key (id),
    key idx_t_outbox_events_domain_event (domain_event_id),
    key idx_t_outbox_events_ready (available_at, id),
    constraint chk_t_outbox_events_attempts check (delivery_attempts >= 0),
    constraint chk_t_outbox_events_lease
        check ((lease_owner is null) = (lease_expires_at is null))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Async task queue (connection tests, execution workers). `dedupe_key` is
-- unique only while a task is queued/running; the generated column reproduces
-- the PostgreSQL partial unique index.
create table if not exists t_async_tasks (
    id bigint not null auto_increment,
    kind varchar(64) not null,
    state varchar(16) not null,
    aggregate_type varchar(64) null,
    aggregate_id bigint null,
    input json not null,
    progress_completed bigint not null default 0,
    progress_total bigint not null default 0,
    progress_unit varchar(32) not null,
    result_ref varchar(512) null,
    business_err_code int null,
    failure_name varchar(255) null,
    lease_owner varchar(128) null,
    lease_expires_at datetime(6) null,
    fence_token bigint not null default 1,
    queue varchar(64) not null default 'general',
    attempts int not null default 0,
    max_attempts int not null default 5,
    next_attempt_at datetime(6) not null default current_timestamp(6),
    dispatched_at datetime(6) null,
    deadline_at datetime(6) null,
    dedupe_key varchar(255) null,
    input_version smallint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    finished_at datetime(6) null,
    dedupe_active_key varchar(255) generated always as (
        case
            when dedupe_key is not null and state in ('queued', 'running') then dedupe_key
            else null
        end
    ) stored,
    primary key (id),
    key idx_t_async_tasks_claim (state, created_at, id),
    key idx_t_async_tasks_dispatch (created_at, id),
    unique key uk_t_async_tasks_dedupe_active (dedupe_active_key),
    constraint chk_t_async_tasks_kind check (kind in (
        'sql_grouping', 'ai_review', 'migration_dry_run', 'admin_connection_test',
        'ai_provider_connection_test', 'identity_provider_connection_test',
        'identity_provider_conn_test', 'notification_test_delivery', 'stage_execution'
    )),
    constraint chk_t_async_tasks_state check (state in (
        'queued', 'running', 'succeeded', 'failed', 'cancelled', 'dead_letter'
    )),
    constraint chk_t_async_tasks_progress check (progress_completed <= progress_total),
    constraint chk_t_async_tasks_retry check (attempts >= 0 and max_attempts > 0),
    constraint chk_t_async_tasks_fence check (fence_token >= 1),
    constraint chk_t_async_tasks_business_code
        check (business_err_code is null or business_err_code between 1000 and 9999),
    constraint chk_t_async_tasks_lease
        check ((lease_owner is null) = (lease_expires_at is null)),
    constraint chk_t_async_tasks_terminal check (
        (state in ('queued', 'running') and finished_at is null
            and business_err_code is null and failure_name is null)
        or (state = 'succeeded' and finished_at is not null
            and business_err_code is null and failure_name is null)
        or (state in ('failed', 'cancelled', 'dead_letter') and finished_at is not null
            and business_err_code is not null and failure_name is not null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Database-scoped query sessions. Exactly one of flow_id_snapshot and
-- database_id is set: the v1 console binds a session to a database, the v4
-- flow mode binds it to a query-access flow.
create table if not exists t_query_sessions (
    id bigint not null auto_increment,
    user_id_snapshot bigint not null,
    username_snapshot varchar(255) not null,
    flow_id_snapshot char(36) null,
    database_id bigint null,
    flow_name_snapshot varchar(255) not null,
    grant_id char(36) null,
    approval_required_snapshot tinyint(1) not null,
    state varchar(16) not null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    last_seen_at datetime(6) not null,
    closed_at datetime(6) null,
    close_reason varchar(255) null,
    primary key (id),
    key idx_t_query_sessions_active_user (user_id_snapshot, last_seen_at desc),
    key idx_t_query_sessions_active_database (user_id_snapshot, database_id, last_seen_at desc),
    constraint chk_t_query_sessions_state check (state in (
        'active', 'closed', 'revoked', 'expired', 'user_deleted'
    )),
    constraint chk_t_query_sessions_version check (version >= 1),
    constraint chk_t_query_sessions_grant_mode check (
        (approval_required_snapshot = 1 and grant_id is not null)
        or (approval_required_snapshot = 0 and grant_id is null)
    ),
    constraint chk_t_query_sessions_close_pair check (
        (state = 'active' and closed_at is null and close_reason is null)
        or (state <> 'active' and closed_at is not null and close_reason is not null)
    ),
    constraint chk_t_query_sessions_scope check (
        (database_id is null and flow_id_snapshot is not null)
        or (database_id is not null and flow_id_snapshot is null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- One capability row per session/database pair. The model keeps the historical
-- `datasource_id` column name; the value is the database id.
create table if not exists t_query_session_capabilities (
    session_id bigint not null,
    datasource_id bigint not null,
    datasource_name_snapshot varchar(255) not null,
    datasource_identity_fingerprint char(64) not null,
    state varchar(24) not null,
    can_query tinyint(1) not null,
    can_export tinyint(1) not null,
    primary key (session_id, datasource_id),
    constraint chk_t_query_session_capabilities_state check (state in (
        'active', 'datasource_unavailable', 'identity_changed'
    )),
    constraint chk_t_query_session_capabilities_fingerprint
        check (datasource_identity_fingerprint regexp '^[0-9a-f]{64}$'),
    constraint chk_t_query_session_capabilities_query check (can_query = 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- One execution per submitted SELECT batch. The SQL payload and result cursor
-- state are sealed envelopes (AES-256-GCM) and never queried in clear.
create table if not exists t_query_executions (
    id bigint not null auto_increment,
    session_id bigint not null,
    user_id_snapshot bigint not null,
    datasource_id bigint not null,
    query_payload_ciphertext longblob not null,
    query_payload_nonce varbinary(64) not null,
    query_payload_key_id varchar(128) not null,
    query_payload_algorithm varchar(32) not null,
    sql_hmac char(64) not null,
    fingerprint_hmac char(64) not null,
    state varchar(16) not null,
    timeout_ms int not null,
    elapsed_ms int null,
    streamed_row_count bigint not null default 0,
    business_err_code int null,
    failure_name varchar(255) null,
    created_at datetime(6) not null,
    finished_at datetime(6) null,
    primary key (id),
    key idx_t_query_executions_session (session_id, created_at desc, id desc),
    key idx_t_query_executions_running (state, id),
    constraint chk_t_query_executions_state check (state in (
        'running', 'succeeded', 'failed', 'cancelled', 'timed_out', 'result_unknown'
    )),
    constraint chk_t_query_executions_algorithm
        check (query_payload_algorithm = 'aes-256-gcm'),
    constraint chk_t_query_executions_hmac
        check (sql_hmac regexp '^[0-9a-f]{64}$' and fingerprint_hmac regexp '^[0-9a-f]{64}$'),
    constraint chk_t_query_executions_timeout check (timeout_ms between 1 and 300000),
    constraint chk_t_query_executions_elapsed check (elapsed_ms is null or elapsed_ms >= 0),
    constraint chk_t_query_executions_rows check (streamed_row_count >= 0),
    constraint chk_t_query_executions_code
        check (business_err_code is null or business_err_code between 1000 and 9999),
    constraint chk_t_query_executions_time_consistency check (
        (state = 'running' and finished_at is null and elapsed_ms is null)
        or (state <> 'running' and finished_at is not null and elapsed_ms is not null)
    ),
    constraint chk_t_query_executions_failure_fields check (
        (state = 'succeeded' and business_err_code is null and failure_name is null)
        or (state in ('failed', 'cancelled', 'timed_out', 'result_unknown')
            and business_err_code is not null and failure_name is not null)
        or (state = 'running' and business_err_code is null and failure_name is null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;

-- Result paging cursor sealed after the first page. Absolute lifetime is 6h.
create table if not exists t_query_cursors (
    id bigint not null auto_increment,
    execution_id bigint not null,
    cursor_token_hash char(64) not null,
    owner_instance_id varchar(128) not null,
    fence_token bigint not null default 1,
    purpose varchar(16) not null,
    cursor_state_ciphertext longblob not null,
    cursor_state_nonce varbinary(64) not null,
    cursor_state_key_id varchar(128) not null,
    cursor_state_algorithm varchar(32) not null,
    next_page_number bigint not null,
    created_at datetime(6) not null,
    expires_at datetime(6) not null,
    absolute_expires_at datetime(6) not null,
    consumed_at datetime(6) null,
    primary key (id),
    unique key uk_t_query_cursors_token (cursor_token_hash),
    key idx_t_query_cursors_expiry (expires_at),
    key idx_t_query_cursors_owner (owner_instance_id, consumed_at, expires_at),
    constraint chk_t_query_cursors_purpose check (purpose in ('display', 'export')),
    constraint chk_t_query_cursors_algorithm
        check (cursor_state_algorithm = 'aes-256-gcm'),
    constraint chk_t_query_cursors_fence check (fence_token >= 1),
    constraint chk_t_query_cursors_page check (next_page_number >= 1),
    constraint chk_t_query_cursors_owner_length
        check (length(owner_instance_id) between 1 and 128),
    constraint chk_t_query_cursors_token_hash
        check (cursor_token_hash regexp '^[0-9a-f]{64}$'),
    constraint chk_t_query_cursors_expiry_window check (
        expires_at > created_at
        and expires_at <= absolute_expires_at
        and absolute_expires_at = date_add(created_at, interval 6 hour)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci;
