package hr

import (
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/middleware"
	"bbs-aptcms/backend/internal/settings"
	"bbs-aptcms/backend/internal/storage"
)

// Роли (значения ENUM auth.user_role).
const (
	roleEnterpriseAdmin = "enterprise_admin"
	roleHrSpecialist    = "hr_specialist"
	roleDepartmentHead  = "department_head"
)

// RegisterRoutes регистрирует маршруты HR-домена на группе /api/hr.
//
// Матрица прав (п. 3.1):
//   - чтение — админ, кадровик, руководитель подразделения (последний
//     видит только своё поддерево, см. Service.ResolveScope);
//   - изменение оргструктуры и карточек — админ и кадровик.
func RegisterRoutes(rg *gin.RouterGroup, svc *Service, jwtSecret string) {
	h := NewHandler(svc)

	rg.Use(middleware.JWTAuth(jwtSecret), middleware.RequireDB())
	// Песочница («Попробовать») не работает с реальными данными hr — только active.
	rg.Use(middleware.RequireActiveStatus())

	read := rg.Group("")
	read.Use(middleware.RequireRole(roleEnterpriseAdmin, roleHrSpecialist, roleDepartmentHead))
	{
		// Оргструктура (п. 4.2.2)
		read.GET("/structure", h.GetTree)
		read.GET("/structure/:id", h.GetDepartmentDetails)
		read.GET("/structure/:id/documents", h.ListDepartmentDocuments)
		read.GET("/structure/:id/documents/:docId", h.DownloadDepartmentDocument)

		// Сотрудники (п. 4.2.3). Порядок важен: /employees/stats объявлен
		// до /employees/:id, иначе Gin примет "stats" за идентификатор.
		read.GET("/employees/stats", h.GetStats)
		read.GET("/employees", h.ListEmployees)
		// История смены статуса объявляется раньше /employees/:id/documents/:kind
		// и не конфликтует с /employees/:id (разное число сегментов).
		read.GET("/employees/:id/history", h.ListStatusHistory)
		read.GET("/employees/:id", h.GetEmployee)
		read.GET("/employees/:id/documents/:kind", h.DownloadEmployeeDocument)

		read.GET("/positions", h.ListPositions)
		read.GET("/departments", h.ListDepartments)
	}

	write := rg.Group("")
	write.Use(middleware.RequireRole(roleEnterpriseAdmin, roleHrSpecialist))
	{
		write.POST("/structure", h.CreateDepartment)
		write.PATCH("/structure/:id", h.UpdateDepartment)
		write.PATCH("/structure/:id/move", h.MoveDepartment)
		write.DELETE("/structure/:id", h.DeleteDepartment)
		write.POST("/structure/:id/documents", h.UploadDepartmentDocument)
		write.DELETE("/structure/:id/documents/:docId", h.DeleteDepartmentDocument)

		write.POST("/employees", h.CreateEmployee)
		write.PATCH("/employees/:id", h.UpdateEmployee)
		write.PATCH("/employees/:id/status", h.ChangeStatus)
		write.POST("/employees/:id/documents", h.UploadEmployeeDocument)
		write.DELETE("/employees/:id/documents/:kind", h.DeleteEmployeeDocument)
	}

	// Заметки и напоминания кадровика (п. 4.2.3.1).
	// Только администратор и кадровик: руководитель подразделения и сотрудник
	// заметки не видят (общий рабочий инструмент кадровой службы).
	notes := rg.Group("")
	notes.Use(middleware.RequireRole(roleEnterpriseAdmin, roleHrSpecialist))
	{
		notes.GET("/notes", h.ListNotes)
		notes.POST("/notes", h.CreateNote)
		notes.PATCH("/notes/:id", h.UpdateNote)
		notes.PATCH("/notes/:id/complete", h.CompleteNote)
		notes.DELETE("/notes/:id", h.DeleteNote)
	}
}

// SetupHR инициализирует зависимости HR-домена и регистрирует маршруты.
func SetupHR(db *database.DB, jwtSecret string, rg *gin.RouterGroup) *Service {
	repo := NewRepository(db.Pool())
	svc := NewService(repo)
	settingsRepo := settings.NewRepository(db.Pool())
	localFS := storage.NewLocalFS(settingsRepo, filepath.Join(hrHomeDir(), "BBS-APTCMS", "storage"))
	svc.SetStorage(localFS)
	RegisterRoutes(rg, svc, jwtSecret)
	return svc
}

// hrHomeDir возвращает домашний каталог для хранилища файлов.
func hrHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "storage"
	}
	return home
}
