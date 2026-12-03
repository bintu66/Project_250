package main

import (
	"log"
	"net/http"
	"school-monitor/db"
	"school-monitor/handlers"
	"school-monitor/middleware"

	"github.com/gorilla/mux"
)

func main() {
	db.Connect("school.db")
	db.RunMigrations()
	db.SeedAdmin()
	db.SeedDemoData()

	r := mux.NewRouter()

	staticDir := http.FileServer(http.Dir("./static/"))
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", staticDir))

	// Public routes
	r.HandleFunc("/login", handlers.LoginPage).Methods("GET")
	r.HandleFunc("/login", handlers.LoginPost).Methods("POST")
	r.HandleFunc("/logout", handlers.Logout).Methods("GET")
	r.HandleFunc("/parent/{token}", handlers.ParentPortal).Methods("GET")

	// Authenticated routes (all logged-in roles)
	auth := r.PathPrefix("/").Subrouter()
	auth.Use(middleware.RequireLogin)

	auth.HandleFunc("/", handlers.Dashboard).Methods("GET")
	auth.HandleFunc("/students", handlers.StudentsPage).Methods("GET")
	auth.HandleFunc("/teachers", handlers.TeachersPage).Methods("GET")
	auth.HandleFunc("/attendance", handlers.AttendancePage).Methods("GET")
	auth.HandleFunc("/attendance/camera", handlers.CameraAttendancePage).Methods("GET")
	auth.HandleFunc("/attendance/biometric", handlers.BiometricAttendancePage).Methods("GET")
	auth.HandleFunc("/marks", handlers.MarksPage).Methods("GET")
	auth.HandleFunc("/report-card", handlers.ReportCardPage).Methods("GET")
	auth.HandleFunc("/homework", handlers.HomeworkPage).Methods("GET")
	auth.HandleFunc("/homework/detail", handlers.HomeworkDetail).Methods("GET")
	auth.HandleFunc("/homework/submit", handlers.HomeworkSubmit).Methods("POST")
	auth.HandleFunc("/timetable", handlers.TimetablePage).Methods("GET")
	auth.HandleFunc("/notices", handlers.NoticesPage).Methods("GET")
	auth.HandleFunc("/leaves", handlers.LeavesPage).Methods("GET")
	auth.HandleFunc("/leaves/apply", handlers.LeaveApply).Methods("POST")
	auth.HandleFunc("/settings", handlers.SettingsPage).Methods("GET")
	auth.HandleFunc("/settings/password", handlers.ChangePassword).Methods("POST")

	// Staff-only routes (admin or teacher)
	staff := auth.PathPrefix("/").Subrouter()
	staff.Use(middleware.RoleRequired("admin", "teacher"))
	staff.HandleFunc("/students/export", handlers.StudentsExport).Methods("GET")
	staff.HandleFunc("/fees", handlers.FeesPage).Methods("GET")
	staff.HandleFunc("/attendance/save", handlers.AttendanceSave).Methods("POST")
	staff.HandleFunc("/attendance/camera/register", handlers.CameraRegisterFace).Methods("POST")
	staff.HandleFunc("/attendance/camera/mark", handlers.CameraMarkAttendance).Methods("POST")
	staff.HandleFunc("/attendance/biometric/register", handlers.BiometricRegisterCred).Methods("POST")
	staff.HandleFunc("/attendance/biometric/mark", handlers.BiometricMarkAttendance).Methods("POST")
	staff.HandleFunc("/marks/save", handlers.MarksSave).Methods("POST")
	staff.HandleFunc("/homework/create", handlers.HomeworkCreate).Methods("POST")
	staff.HandleFunc("/homework/grade", handlers.HomeworkGrade).Methods("POST")
	staff.HandleFunc("/homework/delete", handlers.HomeworkDelete).Methods("POST")
	staff.HandleFunc("/leaves/review", handlers.LeaveReview).Methods("POST")

	// Admin-only routes
	admin := auth.PathPrefix("/").Subrouter()
	admin.Use(middleware.RoleRequired("admin"))
	admin.HandleFunc("/students/create", handlers.StudentCreate).Methods("POST")
	admin.HandleFunc("/students/update", handlers.StudentUpdate).Methods("POST")
	admin.HandleFunc("/students/delete", handlers.StudentDelete).Methods("POST")
	admin.HandleFunc("/teachers/create", handlers.TeacherCreate).Methods("POST")
	admin.HandleFunc("/teachers/delete", handlers.TeacherDelete).Methods("POST")
	admin.HandleFunc("/timetable/generate", handlers.TimetableGenerate).Methods("POST")
	admin.HandleFunc("/timetable/clear", handlers.TimetableClear).Methods("POST")
	admin.HandleFunc("/fees/create", handlers.FeeCreate).Methods("POST")
	admin.HandleFunc("/fees/pay", handlers.FeeRecordPayment).Methods("POST")
	admin.HandleFunc("/fees/delete", handlers.FeeDelete).Methods("POST")
	admin.HandleFunc("/notices/create", handlers.NoticeCreate).Methods("POST")
	admin.HandleFunc("/notices/delete", handlers.NoticeDelete).Methods("POST")
	admin.HandleFunc("/settings/users/create", handlers.UserCreate).Methods("POST")
	admin.HandleFunc("/settings/users/delete", handlers.UserDelete).Methods("POST")
	admin.HandleFunc("/settings/seed", handlers.SeedDemoHandler).Methods("POST")

	port := ":8080"
	log.Printf("SchoolOS server running at http://localhost%s\n", port)
	log.Println("Default login: admin / admin123")
	if err := http.ListenAndServe(port, r); err != nil {
		log.Fatal("Server failed to start:", err)
	}
}
