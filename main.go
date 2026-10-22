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
	// 1. Initialize SQLite Database & Table Migrations
	db.Connect("school.db")
	db.RunMigrations()
	db.SeedAdmin()

	// 2. Set Up Router
	r := mux.NewRouter()

	// Static Files (/static/css/..., /static/js/...)
	staticDir := http.FileServer(http.Dir("./static/"))
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", staticDir))

	// Public Routes (Login / Logout / Parent Portal)
	r.HandleFunc("/login", handlers.LoginPage).Methods("GET")
	r.HandleFunc("/login", handlers.LoginPost).Methods("POST")
	r.HandleFunc("/logout", handlers.Logout).Methods("GET")
	r.HandleFunc("/parent/{token}", handlers.ParentPortal).Methods("GET")

	// Protected Application Routes (Require authentication)
	auth := r.PathPrefix("/").Subrouter()
	auth.Use(middleware.RequireLogin)

	// Dashboard
	auth.HandleFunc("/", handlers.Dashboard).Methods("GET")

	// Students Management
	auth.HandleFunc("/students", handlers.StudentsPage).Methods("GET")
	auth.HandleFunc("/students/create", handlers.StudentCreate).Methods("POST")
	auth.HandleFunc("/students/delete", handlers.StudentDelete).Methods("POST")

	// Faculty Management
	auth.HandleFunc("/teachers", handlers.TeachersPage).Methods("GET")
	auth.HandleFunc("/teachers/create", handlers.TeacherCreate).Methods("POST")

	// Attendance Operations
	auth.HandleFunc("/attendance", handlers.AttendancePage).Methods("GET")
	auth.HandleFunc("/attendance/save", handlers.AttendanceSave).Methods("POST")

	// Examination & Marks
	auth.HandleFunc("/marks", handlers.MarksPage).Methods("GET")
	auth.HandleFunc("/marks/save", handlers.MarksSave).Methods("POST")
	auth.HandleFunc("/report-card", handlers.ReportCardPage).Methods("GET")

	// Homework & Assignments
	auth.HandleFunc("/homework", handlers.HomeworkPage).Methods("GET")
	auth.HandleFunc("/homework/create", handlers.HomeworkCreate).Methods("POST")
	auth.HandleFunc("/homework/detail", handlers.HomeworkDetail).Methods("GET")
	auth.HandleFunc("/homework/submit", handlers.HomeworkSubmit).Methods("POST")
	auth.HandleFunc("/homework/grade", handlers.HomeworkGrade).Methods("POST")
	auth.HandleFunc("/homework/delete", handlers.HomeworkDelete).Methods("POST")

	// Timetable & Scheduling
	auth.HandleFunc("/timetable", handlers.TimetablePage).Methods("GET")
	auth.HandleFunc("/timetable/generate", handlers.TimetableGenerate).Methods("POST")
	auth.HandleFunc("/timetable/clear", handlers.TimetableClear).Methods("POST")

	// Fee Ledger & Invoicing
	auth.HandleFunc("/fees", handlers.FeesPage).Methods("GET")
	auth.HandleFunc("/fees/create", handlers.FeeCreate).Methods("POST")
	auth.HandleFunc("/fees/pay", handlers.FeeRecordPayment).Methods("POST")
	auth.HandleFunc("/fees/delete", handlers.FeeDelete).Methods("POST")

	// Notice Board & Announcements
	auth.HandleFunc("/notices", handlers.NoticesPage).Methods("GET")
	auth.HandleFunc("/notices/create", handlers.NoticeCreate).Methods("POST")
	auth.HandleFunc("/notices/delete", handlers.NoticeDelete).Methods("POST")

	// 3. Start Web Server
	port := ":8080"
	log.Printf("🚀 SchoolOS server running at http://localhost%s\n", port)
	log.Println("🔑 Default Login: admin / admin123")
	if err := http.ListenAndServe(port, r); err != nil {
		log.Fatal("Server failed to start:", err)
	}
}
