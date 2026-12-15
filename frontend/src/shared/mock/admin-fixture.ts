/**
 * Stateful admin fixture backing the /api/v1 admin surface. The v4-only
 * review/site domains were retired together with their pages.
 */
export {
  ADMIN_FIXTURE_DATASOURCE_MYSQL_ID,
  ADMIN_FIXTURE_DATASOURCE_PG_ID,
  ADMIN_FIXTURE_LDAP_ID,
  PURPOSES as ADMIN_FIXTURE_PURPOSES,
  ADMIN_FIXTURE_REVISION_PUBLISHED_ID,
  SETTING_NAMESPACES as ADMIN_FIXTURE_SETTING_NAMESPACES,
  ADMIN_FIXTURE_TASK_TIMING,
  ADMIN_FIXTURE_USER_ADMIN_ID,
  ADMIN_FIXTURE_USER_BLOCKED_ID,
  ADMIN_FIXTURE_USER_MEMBER_ID,
} from "./admin/ids";
export { adminFixtureTask } from "./admin/state";
export { resetAdminFixture, seedAdminFixture } from "./admin/seed-core";
