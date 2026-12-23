// GENERATED FILE — do not edit by hand.
// Source: idl/contracts/operation-error-profiles.json (hash-bound in src/api/generated/contract-manifest.json)
// Regenerate with: pnpm api:generate
export interface OperationErrorProfile {
  err_codes: number[];
  operations: string[];
}

export const OPERATION_ERROR_PROFILES: {
  profiles: Record<string, OperationErrorProfile>;
  semantics: {
    unlistedBusinessErrorIsContractViolation: boolean;
  };
} = {
  profiles: {
    "admin_create": {
      "err_codes": [
        1001,
        1005
      ],
      "operations": [
        "createUser",
        "createIdentityProvider",
        "createAdminDatabase",
        "createPermissionGroup",
        "createRuleSet",
        "createPromptTool",
        "createAnnouncementRevision",
        "createKnowledgeEntry"
      ]
    },
    "admin_delete": {
      "err_codes": [
        1001,
        1002,
        1006,
        1004
      ],
      "operations": [
        "deleteIdentityProvider",
        "deletePermissionGroup",
        "deleteRuleSet",
        "deletePromptTool",
        "deleteAiProvider",
        "deleteKnowledgeEntry"
      ]
    },
    "admin_password_reset": {
      "err_codes": [
        1001,
        1002,
        1103,
        1109
      ],
      "operations": [
        "resetUserPassword"
      ]
    },
    "admin_replace": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        1005
      ],
      "operations": [
        "updateUser",
        "replaceIdentityProvider",
        "replaceAdminDatabase",
        "replacePermissionGroup",
        "replaceRuleSet",
        "replacePromptTool",
        "replaceKnowledgeEntry",
        "replaceFlowMaskingRule"
      ]
    },
    "ai_provider_connection_test": {
      "err_codes": [
        1002,
        2011
      ],
      "operations": [
        "testAiProviderConnection"
      ]
    },
    "ai_provider_create": {
      "err_codes": [
        1001,
        1005,
        2011
      ],
      "operations": [
        "createAiProvider"
      ]
    },
    "ai_provider_model_catalog": {
      "err_codes": [
        1001,
        1002,
        2011
      ],
      "operations": [
        "listAiProviderModels",
        "optimizePromptToolPrompt",
        "generatePromptToolTestCases",
        "runPromptToolTest"
      ]
    },
    "ai_provider_replace": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        1005,
        2011
      ],
      "operations": [
        "replaceAiProvider"
      ]
    },
    "ai_rate_version_create": {
      "err_codes": [
        1001,
        1002,
        1005
      ],
      "operations": [
        "createAiProviderRateVersion"
      ]
    },
    "announcement_publish": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004
      ],
      "operations": [
        "publishAnnouncementRevision"
      ]
    },
    "assistant_draft_precheck": {
      "err_codes": [
        1001,
        1002,
        6002,
        6005,
        2014,
        2003,
        2004,
        2005,
        2010,
        2011,
        1012
      ],
      "operations": [
        "precheckAssistantSqlDraft"
      ]
    },
    "assistant_draft_submit_order": {
      "err_codes": [
        1001,
        1002,
        6002,
        6005,
        2001,
        2007,
        2008,
        2013,
        2014,
        1004,
        1007,
        1008
      ],
      "operations": [
        "submitAssistantSqlDraftOrder"
      ]
    },
    "assistant_message_send": {
      "err_codes": [
        1001,
        1002,
        6001,
        6002,
        6003,
        6004,
        6006,
        6007,
        2010,
        2011,
        1012
      ],
      "operations": [
        "sendAssistantMessage"
      ]
    },
    "assistant_session_create": {
      "err_codes": [
        1001,
        1002,
        6002,
        1012
      ],
      "operations": [
        "createAssistantSession"
      ]
    },
    "assistant_session_lifecycle": {
      "err_codes": [
        1001,
        1002,
        1010,
        1004
      ],
      "operations": [
        "deleteAssistantSession",
        "cancelAssistantMessageStream"
      ]
    },
    "auth_external_login": {
      "err_codes": [
        1001,
        1101,
        1002
      ],
      "operations": [
        "loginWithLdap"
      ]
    },
    "auth_login": {
      "err_codes": [
        1001,
        1101,
        1102
      ],
      "operations": [
        "login"
      ]
    },
    "auth_register": {
      "err_codes": [
        1001,
        1005
      ],
      "operations": [
        "register"
      ]
    },
    "connection_test": {
      "err_codes": [
        1001,
        1002,
        3010,
        1012
      ],
      "operations": [
        "testIdentityProviderConnection",
        "testAdminDatabaseConnection",
        "evaluateKnowledgeEntry"
      ]
    },
    "datasource_delete": {
      "err_codes": [
        1001,
        1002,
        1107,
        1004
      ],
      "operations": [
        "deleteAdminDatabase"
      ]
    },
    "diagnostics_ai_diagnose": {
      "err_codes": [
        1001,
        1002,
        7001,
        7002,
        7008,
        2003,
        2004,
        2005,
        2010,
        2011,
        1012
      ],
      "operations": [
        "diagnoseStatementWithAi"
      ]
    },
    "diagnostics_config_update": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        7001,
        7003,
        7004,
        7005
      ],
      "operations": [
        "updateDatasourceDiagnosticsConfig"
      ]
    },
    "diagnostics_draft_precheck": {
      "err_codes": [
        1001,
        1002,
        7001,
        2014,
        2003,
        2004,
        2005,
        2010,
        2011,
        1012
      ],
      "operations": [
        "precheckDiagnosticOptimizationDraft"
      ]
    },
    "diagnostics_draft_submit_order": {
      "err_codes": [
        1001,
        1002,
        7001,
        2001,
        2007,
        2008,
        2013,
        2014,
        1004,
        1007,
        1008,
        1012
      ],
      "operations": [
        "submitDiagnosticOptimizationOrder"
      ]
    },
    "diagnostics_order_link_confirm": {
      "err_codes": [
        1001,
        1002,
        7001,
        7002,
        1004
      ],
      "operations": [
        "confirmDiagnosticOrderLink"
      ]
    },
    "diagnostics_read": {
      "err_codes": [
        1001,
        1002,
        7001,
        7002
      ],
      "operations": [
        "getDatasourceDiagnosticsConfig",
        "getDiagnosticsOverview",
        "getDiagnosticStatementDetail"
      ]
    },
    "diagnostics_snapshot_trigger": {
      "err_codes": [
        1001,
        1002,
        7001,
        7002,
        7003,
        7004,
        7005,
        7006,
        7007,
        1007,
        1008,
        1012
      ],
      "operations": [
        "triggerManualDiagnosticsSnapshot"
      ]
    },
    "draft_copy": {
      "err_codes": [
        1001,
        1002,
        2014,
        1005,
        1007,
        1008
      ],
      "operations": [
        "copyChangeOrderToDraft",
        "createRollbackDraft"
      ]
    },
    "draft_create": {
      "err_codes": [
        1001,
        1002,
        2014,
        1005
      ],
      "operations": [
        "createChangeDraft"
      ]
    },
    "draft_delete": {
      "err_codes": [
        1002,
        1010,
        1004
      ],
      "operations": [
        "deleteChangeDraft"
      ]
    },
    "draft_review": {
      "err_codes": [
        1001,
        1002,
        1010,
        1012,
        2001,
        2002,
        2003,
        2004,
        2005,
        2006,
        2007,
        2009,
        2010,
        2011,
        2012,
        1007,
        1008,
        1003,
        1004
      ],
      "operations": [
        "runDraftReview"
      ]
    },
    "draft_sql_replace": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        1010,
        2014,
        2002,
        2003
      ],
      "operations": [
        "replaceDraftSql"
      ]
    },
    "draft_submit": {
      "err_codes": [
        1001,
        1002,
        1010,
        2001,
        2007,
        2008,
        2013,
        2014,
        1004,
        1007,
        1008
      ],
      "operations": [
        "submitChangeDraft"
      ]
    },
    "draft_update": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        1010,
        2014
      ],
      "operations": [
        "updateChangeDraft"
      ]
    },
    "flow_delete": {
      "err_codes": [
        1001,
        1002,
        1106,
        1004
      ],
      "operations": [
        "deleteFlow"
      ]
    },
    "flow_write": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        1108,
        1107
      ],
      "operations": [
        "createFlow",
        "replaceFlow"
      ]
    },
    "migration_approve": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        5002,
        5003,
        5005
      ],
      "operations": [
        "approveLegacyMigrationRun"
      ]
    },
    "migration_confirm": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        5003,
        5005
      ],
      "operations": [
        "confirmLegacyMigrationCandidate"
      ]
    },
    "no_business_error": {
      "err_codes": [],
      "operations": [
        "logout",
        "listAuthenticationProviders",
        "startOidcLogin",
        "finishOidcLogin",
        "getCurrentUser",
        "getCurrentAnnouncement",
        "getLatestRelease",
        "streamDomainEvents"
      ]
    },
    "order_comment": {
      "err_codes": [
        1001,
        1002,
        1010,
        1007,
        1008
      ],
      "operations": [
        "createChangeOrderComment"
      ]
    },
    "order_decision": {
      "err_codes": [
        1001,
        1002,
        1010,
        1004,
        3001,
        3002,
        1007,
        1008
      ],
      "operations": [
        "decideChangeOrder"
      ]
    },
    "order_lifecycle": {
      "err_codes": [
        1001,
        1002,
        1010,
        1004,
        3005,
        1007,
        1008
      ],
      "operations": [
        "withdrawChangeOrder",
        "voidChangeOrder"
      ]
    },
    "password_change": {
      "err_codes": [
        1001,
        1101,
        1109
      ],
      "operations": [
        "changeMyPassword"
      ]
    },
    "query_access_create": {
      "err_codes": [
        1001,
        1002,
        2014,
        1005,
        3010,
        1007,
        1008
      ],
      "operations": [
        "createQueryAccessRequest"
      ]
    },
    "query_access_decide": {
      "err_codes": [
        1001,
        1002,
        1010,
        1004,
        3001,
        3002,
        1007,
        1008
      ],
      "operations": [
        "decideQueryAccess"
      ]
    },
    "query_access_withdraw": {
      "err_codes": [
        1002,
        1010,
        1004,
        1007,
        1008
      ],
      "operations": [
        "withdrawQueryAccessRequest"
      ]
    },
    "query_execute": {
      "err_codes": [
        1001,
        1002,
        1012,
        3010,
        4002,
        4004,
        4005,
        4006,
        4007,
        4008,
        4009,
        4011
      ],
      "operations": [
        "executeSelect"
      ]
    },
    "query_grant_relinquish": {
      "err_codes": [
        1002,
        1010,
        1004,
        4004,
        4005,
        1007,
        1008
      ],
      "operations": [
        "relinquishQueryGrant"
      ]
    },
    "query_grant_renew": {
      "err_codes": [
        1001,
        1002,
        2014,
        4004,
        4005,
        3010,
        1007,
        1008
      ],
      "operations": [
        "createQueryGrantRenewalRequest"
      ]
    },
    "query_grant_revoke": {
      "err_codes": [
        1001,
        1002,
        1010,
        1004,
        3001,
        4004,
        4005,
        1007,
        1008
      ],
      "operations": [
        "revokeQueryGrant"
      ]
    },
    "query_metadata": {
      "err_codes": [
        1001,
        1002,
        1012,
        3010,
        4002,
        4004,
        4005,
        4006
      ],
      "operations": [
        "listQuerySessionSchemas",
        "listQuerySessionTables",
        "listQuerySessionColumns"
      ]
    },
    "query_page": {
      "err_codes": [
        1001,
        1002,
        1012,
        1009,
        4010,
        4003,
        4004,
        4005,
        4006
      ],
      "operations": [
        "fetchQueryResultPage"
      ]
    },
    "query_session_close": {
      "err_codes": [
        1002,
        1010,
        1004,
        4006,
        1007,
        1008
      ],
      "operations": [
        "closeQuerySession"
      ]
    },
    "query_session_create": {
      "err_codes": [
        1001,
        1002,
        4001,
        4002,
        4004,
        4005,
        3010
      ],
      "operations": [
        "createQuerySession"
      ]
    },
    "resource_read": {
      "err_codes": [
        1001,
        1002
      ],
      "operations": [
        "getUserDeletionImpact",
        "getFlow",
        "getLegacyMigrationRun",
        "getIdentityProvider",
        "getAdminDatabase",
        "getAdminDatabaseCapabilities",
        "getPermissionGroup",
        "getRuleSet",
        "getPromptTool",
        "getAiProvider",
        "getSettingsNamespace",
        "getSettingsSchema",
        "listSettingsRevisions",
        "getChangeDraft",
        "getReviewRun",
        "listReviewRunFindings",
        "getChangeOrder",
        "listOrderReviewFindings",
        "listReviewFindingEvidence",
        "listChangeOrderComments",
        "listChangeOrderTimeline",
        "getQueryAccessRequest",
        "getQueryGrant",
        "getQuerySession",
        "getMyDashboard",
        "getOperationsDashboard",
        "getSystemHealthDashboard",
        "getKnowledgeEntry",
        "getAssistantSession"
      ]
    },
    "sensitive_reveal": {
      "err_codes": [
        1001,
        1002,
        1011
      ],
      "operations": [
        "revealDraftSql",
        "revealOrderSql",
        "revealRawReviewEvidence",
        "recordOrderSqlCopy",
        "recordRawReviewEvidenceCopy",
        "revealIdentifierMapping"
      ]
    },
    "settings_replace": {
      "err_codes": [
        1001,
        1002,
        1003,
        1004,
        1011
      ],
      "operations": [
        "replaceSettingsNamespace",
        "assessSettingsImpact"
      ]
    },
    "submitter_metadata": {
      "err_codes": [
        1001,
        1002,
        2014,
        3010
      ],
      "operations": [
        "listMyFlowDatabaseSchemas",
        "listMyFlowDatabaseTables",
        "listMyFlowDatabaseColumns"
      ]
    },
    "task_read": {
      "err_codes": [
        1001,
        1002
      ],
      "operations": [
        "getTask"
      ]
    },
    "user_delete": {
      "err_codes": [
        1001,
        1002,
        1103,
        1104,
        1105,
        1004
      ],
      "operations": [
        "deleteUser"
      ]
    },
    "validated_list": {
      "err_codes": [
        1001
      ],
      "operations": [
        "listAiProviderRateVersions",
        "listAiProviders",
        "listAiUsageCalls",
        "listAiUsageSummary",
        "listAnnouncementRevisions",
        "listAuditEvents",
        "listChangeDrafts",
        "listChangeOrders",
        "listCurrentUserFlows",
        "listAdminDatabases",
        "listFlowMaskingRules",
        "listFlows",
        "listIdentityProviders",
        "listKnowledgeEntries",
        "listLegacyMigrationRuns",
        "listPermissionGroups",
        "listPromptTools",
        "listQueryAccessRequests",
        "listQueryGrants",
        "listQueryOrders",
        "listQuerySessions",
        "listRuleSets",
        "listUsers",
        "listAssistantSessions",
        "listDiagnosticDatasources"
      ]
    }
  },
  semantics: {
    "unlistedBusinessErrorIsContractViolation": true
  },
} as const;
