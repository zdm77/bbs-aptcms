# Дерево проекта

Показаны только файлы исходного кода (.go, .ts, .tsx, .js, .sql).

```text
bbs-aptcms/
├── backend/
│   ├── cmd/
│   │   └── server/
│   │       └── main.go
│   ├── internal/
│   │   ├── api/
│   │   │   └── router.go
│   │   ├── audit/
│   │   │   └── audit.go
│   │   ├── auth/
│   │   │   ├── handler.go
│   │   │   ├── model.go
│   │   │   ├── repository.go
│   │   │   ├── routes.go
│   │   │   ├── service.go
│   │   │   └── token.go
│   │   ├── config/
│   │   │   └── config.go
│   │   ├── database/
│   │   │   └── database.go
│   │   ├── enterprise/
│   │   │   ├── autoinvoice.go
│   │   │   ├── handler.go
│   │   │   ├── model.go
│   │   │   ├── repository.go
│   │   │   ├── routes.go
│   │   │   └── service.go
│   │   ├── hr/
│   │   │   ├── handler.go
│   │   │   ├── model.go
│   │   │   ├── repository.go
│   │   │   ├── routes.go
│   │   │   └── service.go
│   │   ├── middleware/
│   │   │   └── middleware.go
│   │   ├── migration/
│   │   │   └── migration.go
│   │   ├── pdfgen/
│   │   │   └── pdfgen.go
│   │   ├── platform/
│   │   │   ├── handler.go
│   │   │   ├── model.go
│   │   │   ├── repository.go
│   │   │   ├── routes.go
│   │   │   ├── service.go
│   │   │   ├── settings_handler.go
│   │   │   ├── settings_validate.go
│   │   │   └── token.go
│   │   ├── registry/
│   │   │   ├── client.go
│   │   │   ├── routes.go
│   │   │   └── service.go
│   │   ├── settings/
│   │   │   └── settings.go
│   │   └── storage/
│   │       ├── localfs.go
│   │       ├── service.go
│   │       └── storage.go
│   ├── migrations/
│   │   ├── 000001_create_schema_migrations.sql
│   │   ├── 000002_create_schemas.sql
│   │   ├── 000003_auth_users_roles.sql
│   │   ├── 000004_auth_otp_audit.sql
│   │   ├── 000005_enterprise_profile_tariffs.sql
│   │   ├── 000006_enterprise_billing.sql
│   │   ├── 000007_hr_departments.sql
│   │   ├── 000008_hr_employees_positions.sql
│   │   ├── 000009_hr_notes.sql
│   │   ├── 000010_content_knowledge_base.sql
│   │   ├── 000011_content_instructions.sql
│   │   ├── 000012_content_tests_questions.sql
│   │   ├── 000013_campaigns_core.sql
│   │   ├── 000014_campaigns_attempts_ack.sql
│   │   ├── 000015_analytics_appeals.sql
│   │   ├── 000016_analytics_escalations.sql
│   │   ├── 000017_analytics_notifications_exports.sql
│   │   ├── 000018_default_tariffs.sql
│   │   ├── 000019_add_log_reg_org.sql
│   │   ├── 000020_fix_audit_actions_and_user_links.sql
│   │   ├── 000021_drop_duplicate_department_head_fk.sql
│   │   ├── 000022_platform_operators.sql
│   │   ├── 000023_platform_settings_registry.sql
│   │   ├── 000024_platform_settings_storage.sql
│   │   ├── 000025_billing_documents_files.sql
│   │   ├── 000026_billing_supplier_settings.sql
│   │   └── 000027_audit_billing_actions.sql
│   └── test_decimal_json.go
└── frontend/
    ├── check_lines.js
    ├── src/
    │   ├── App.tsx
    │   ├── admin/
    │   │   ├── AdminRouter.tsx
    │   │   ├── components/
    │   │   │   └── AdminLayout.tsx
    │   │   ├── context/
    │   │   │   └── AdminAuthContext.tsx
    │   │   ├── pages/
    │   │   │   ├── AdminLoginPage.tsx
    │   │   │   ├── EnterpriseCardPage.tsx
    │   │   │   ├── EnterprisesPage.tsx
    │   │   │   └── SettingsPage.tsx
    │   │   └── services/
    │   │       └── platform.ts
    │   ├── components/
    │   │   └── layout/
    │   │       ├── Footer.tsx
    │   │       ├── Header.tsx
    │   │       └── Layout.tsx
    │   ├── main.tsx
    │   ├── pages/
    │   │   ├── AboutPage.tsx
    │   │   ├── AdminkaPage.tsx
    │   │   ├── BackendPage.tsx
    │   │   ├── HomePage.tsx
    │   │   └── NotFoundPage.tsx
    │   ├── services/
    │   │   ├── api.ts
    │   │   ├── backend.ts
    │   │   ├── config.ts
    │   │   └── health.ts
    │   ├── sketch/
    │   │   ├── SketchRouter.tsx
    │   │   ├── components/
    │   │   │   └── layout/
    │   │   │       └── SketchLayout.tsx
    │   │   ├── context/
    │   │   │   └── AuthContext.tsx
    │   │   ├── hooks/
    │   │   │   └── useRegistry.ts
    │   │   ├── mock/
    │   │   │   ├── billing.ts
    │   │   │   ├── dashboard.ts
    │   │   │   └── nav.ts
    │   │   ├── pages/
    │   │   │   ├── DashboardPage.tsx
    │   │   │   ├── LoginPage.tsx
    │   │   │   ├── PlaceholderPage.tsx
    │   │   │   ├── billing/
    │   │   │   │   ├── BillingPage.tsx
    │   │   │   │   ├── tabs/
    │   │   │   │   │   ├── DocumentsRegistryTab.tsx
    │   │   │   │   │   └── TariffPlanTab.tsx
    │   │   │   │   └── types.ts
    │   │   │   ├── employees/
    │   │   │   │   ├── EmployeeCreatePage.tsx
    │   │   │   │   ├── EmployeesPage.tsx
    │   │   │   │   └── types.ts
    │   │   │   ├── enterprise/
    │   │   │   │   ├── EnterpriseProfilePage.tsx
    │   │   │   │   ├── components/
    │   │   │   │   │   └── ChangeHistoryTimeline.tsx
    │   │   │   │   ├── tabs/
    │   │   │   │   │   ├── BankDetailsTab.tsx
    │   │   │   │   │   ├── GeneralDataTab.tsx
    │   │   │   │   │   ├── ProfileSettingsTab.tsx
    │   │   │   │   │   └── UsersRolesTab.tsx
    │   │   │   │   └── types.ts
    │   │   │   ├── modulePlaceholders.tsx
    │   │   │   ├── registration/
    │   │   │   │   ├── EnterpriseRegistrationWizard.tsx
    │   │   │   │   ├── constants.ts
    │   │   │   │   ├── steps/
    │   │   │   │   │   ├── StepBankDetails.tsx
    │   │   │   │   │   ├── StepOrganization.tsx
    │   │   │   │   │   └── StepTariffPlan.tsx
    │   │   │   │   ├── types.ts
    │   │   │   │   └── utils.ts
    │   │   │   └── structure/
    │   │   │       ├── CreateDepartmentDialog.tsx
    │   │   │       ├── DepartmentCardDialog.tsx
    │   │   │       ├── DepartmentTreeNode.tsx
    │   │   │       ├── OrgStructurePage.tsx
    │   │   │       └── types.ts
    │   │   └── services/
    │   │       ├── billing.ts
    │   │       ├── enterprise.ts
    │   │       ├── hr.ts
    │   │       ├── registry.ts
    │   │       └── structure.ts
    │   ├── types/
    │   │   └── api.ts
    │   └── vite-env.d.ts
    └── vite.config.ts
```
