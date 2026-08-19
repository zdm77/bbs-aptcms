package enterprise

import (
	"os"
	"path/filepath"

	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/middleware"
	"bbs-aptcms/backend/internal/settings"
	"bbs-aptcms/backend/internal/storage"
	"github.com/gin-gonic/gin"
)

const (
	roleEnterpriseAdmin = "enterprise_admin"
	roleHrSpecialist    = "hr_specialist"
	roleDepartmentHead  = "department_head"
)

func RegisterRoutes(rg *gin.RouterGroup, svc *Service, jwtSecret string) {
	h := NewHandler(svc)
	rg.Use(middleware.JWTAuth(jwtSecret), middleware.RequireDB())
	// Draft-аккаунты (песочница) не управляют реальным профилем предприятия.
	rg.Use(middleware.RequireActiveStatus())

	rg.GET("/profile", h.GetProfile)
	rg.GET("/settings", h.GetSettings)

	admin := rg.Group("")
	admin.Use(middleware.RequireRole(roleEnterpriseAdmin))
	{
		admin.PUT("/profile", h.UpdateProfile)
		admin.PUT("/settings", h.UpdateSettings)
		admin.GET("/bank-details", h.GetBankDetails)
		admin.PUT("/bank-details", h.SaveBankDetails)
		admin.GET("/bank-details/history", h.GetBankHistory)
		admin.GET("/users", h.ListUsers)
		admin.PATCH("/users/:id", h.UpdateUser)

		// Tariff routes
		admin.GET("/tariff/current", h.GetTariffCurrent)
		admin.GET("/tariff/usage", h.GetTariffUsage)
		admin.GET("/tariff/plans", h.ListTariffPlans)
		admin.POST("/tariff/change", h.ChangeTariff)
		admin.PATCH("/tariff/auto-renew", h.SetAutoRenew)
	}

	staff := rg.Group("")
	staff.Use(middleware.RequireRole(roleEnterpriseAdmin, roleHrSpecialist, roleDepartmentHead))
	{
		staff.GET("/departments", h.ListDepartments)
	}

	billing := rg.Group("")
	billing.Use(middleware.RequireRole(roleEnterpriseAdmin))
	{
		billing.GET("/billing/documents", h.ListBillingDocuments)
		billing.POST("/billing/documents/generate", h.GenerateRenewalInvoice)
		billing.POST("/billing/documents", h.CreateBillingDocument)
		billing.GET("/billing/documents/:id", h.GetBillingDocument)
		billing.GET("/billing/documents/:id/file", h.DownloadBillingDocumentFile)
		billing.PATCH("/billing/documents/:id", h.UpdateBillingDocument)
		billing.POST("/billing/documents/:id/file", h.UploadBillingDocumentFile)
		billing.DELETE("/billing/documents/:id", h.DeleteBillingDocument)
	}
}

func SetupEnterprise(db *database.DB, jwtSecret string, rg *gin.RouterGroup) *Service {
	repo := NewRepository(db.Pool())
	svc := NewService(repo)
	settingsRepo := settings.NewRepository(db.Pool())
	localFS := storage.NewLocalFS(settingsRepo, filepath.Join(getUserHomeDir(), "BBS-APTCMS", "storage"))
	svc.SetStorage(localFS)
	autoInvoiceSvc := NewAutoInvoiceService(repo, settingsRepo)
	autoInvoiceSvc.SetStorage(localFS)
	svc.SetAutoInvoiceService(autoInvoiceSvc)
	RegisterRoutes(rg, svc, jwtSecret)
	return svc
}

func getUserHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "storage"
	}
	return home
}
