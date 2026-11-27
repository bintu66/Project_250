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

	r := mux.NewRouter()

	staticDir := http.FileServer(http.Dir("./static/"))
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", staticDir))

	r.HandleFunc("/login", handlers.LoginPage).Methods("GET")
	r.HandleFunc("/login", handlers.LoginPost).Methods("POST")
	r.HandleFunc("/logout", handlers.Logout).Methods("GET")
	r.HandleFunc("/parent/{token}", handlers.ParentPortal).Methods("GET")

	auth := r.PathPrefix("/").Subrouter()
	auth.Use(middleware.RequireLogin)

	auth.HandleFunc("/", handlers.Dashboard).Methods("GET")

	auth.HandleFunc("/students", handlers.StudentsPage).Methods("GET")
	auth.HandleFunc("/students/export", handlers.StudentsExport).Methods("GET")
	auth.HandleFunc("/students/create", handlers.StudentCreate).Methods("POST")
	auth.HandleFunc("/students/delete", handlers.StudentDelete).Methods("POST")

	auth.HandleFunc("/teachers", handlers.TeachersPage).Methods("GET")
	auth.HandleFunc("/teachers/create", handlers.TeacherCreate).Methods("POST")

	auth.HandleFunc("/attendance", handlers.AttendancePage).Methods("GET")
	auth.HandleFunc("/attendance/save", handlers.AttendanceSave).Methods("POST")

	auth.HandleFunc("/marks", handlers.MarksPage).Methods("GET")
	auth.HandleFunc("/marks/save", handlers.MarksSave).Methods("POST")
	auth.HandleFunc("/report-card", handlers.ReportCardPage).Methods("GET")

	auth.HandleFunc("/homework", handlers.HomeworkPage).Methods("GET")
	auth.HandleFunc("/homework/create", handlers.HomeworkCreate).Methods("POST")
	auth.HandleFunc("/homework/detail", handlers.HomeworkDetail).Methods("GET")
	auth.HandleFunc("/homework/submit", handlers.HomeworkSubmit).Methods("POST")
	auth.HandleFunc("/homework/grade", handlers.HomeworkGrade).Methods("POST")
	auth.HandleFunc("/homework/delete", handlers.HomeworkDelete).Methods("POST")

	auth.HandleFunc("/timetable", handlers.TimetablePage).Methods("GET")
	auth.HandleFunc("/timetable/generate", handlers.TimetableGenerate).Methods("POST")
	auth.HandleFunc("/timetable/clear", handlers.TimetableClear).Methods("POST")

	auth.HandleFunc("/fees", handlers.FeesPage).Methods("GET")
	auth.HandleFunc("/fees/create", handlers.FeeCreate).Methods("POST")
	auth.HandleFunc("/fees/pay", handlers.FeeRecordPayment).Methods("POST")
	auth.HandleFunc("/fees/delete", handlers.FeeDelete).Methods("POST")

	auth.HandleFunc("/notices", handlers.NoticesPage).Methods("GET")
	auth.HandleFunc("/notices/create", handlers.NoticeCreate).Methods("POST")
	auth.HandleFunc("/notices/delete", handlers.NoticeDelete).Methods("POST")

	port := ":8080"
	log.Printf("SchoolOS server running at http://localhost%s\n", port)
	log.Println("Default login: admin / admin123")
	if err := http.ListenAndServe(port, r); err != nil {
		log.Fatal("Server failed to start:", err)
	}
}
