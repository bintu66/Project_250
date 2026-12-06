package app

import (
	"io/fs"
	"net/http"
	"time"

	"github.com/gorilla/mux"

	"school-monitor/db"
	"school-monitor/handlers"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/web"
)

// Routes = every url, its handler and WHO can open it.
// if you want to know "can a student do X" look here
func Routes(s *handlers.Server) http.Handler {
	auth := &middleware.Auth{
		Secret:    []byte(s.Cfg.JWTSecret),
		LoadUser:  db.UserByID,
		Forbidden: s.Forbidden,
	}

	r := mux.NewRouter()
	r.NotFoundHandler = http.HandlerFunc(s.NotFound)

	// ---- anyone ----
	static, _ := fs.Sub(web.Static, "static")
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", cacheFor1Hour(http.FileServerFS(static))))
	r.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) }).Methods("GET")
	r.HandleFunc("/login", s.LoginPage).Methods("GET")
	r.HandleFunc("/logout", s.Logout).Methods("POST")
	r.HandleFunc("/forgot", s.ForgotPage).Methods("GET")
	r.HandleFunc("/parent/{token}", s.ParentNotice).Methods("GET")

	// limit login / forgot posts per ip, so nobody can try 1000 passwords
	ipLimiter := middleware.NewIPRateLimiter(s.Cfg.LoginIPMaxPerMinute, time.Minute)
	authPost := r.PathPrefix("/").Subrouter()
	authPost.Use(ipLimiter.Limit(s.TooManyRequests))
	authPost.HandleFunc("/login", s.LoginPost).Methods("POST")
	authPost.HandleFunc("/forgot", s.ForgotPost).Methods("POST")

	// ---- logged in (the handler shows data by role) ----
	signedIn := r.PathPrefix("/").Subrouter()
	signedIn.Use(auth.RequireLogin)
	signedIn.HandleFunc("/", s.Dashboard).Methods("GET")
	signedIn.HandleFunc("/teachers", s.TeachersPage).Methods("GET")
	signedIn.HandleFunc("/timetable", s.TimetablePage).Methods("GET")
	signedIn.HandleFunc("/homework", s.HomeworkPage).Methods("GET")
	signedIn.HandleFunc("/homework/detail", s.HomeworkDetail).Methods("GET")
	signedIn.HandleFunc("/report-card", s.ReportCardPage).Methods("GET")
	signedIn.HandleFunc("/notices", s.NoticesPage).Methods("GET")
	signedIn.HandleFunc("/leaves", s.LeavesPage).Methods("GET")
	signedIn.HandleFunc("/leaves/apply", s.LeaveApply).Methods("POST")
	signedIn.HandleFunc("/settings", s.SettingsPage).Methods("GET")
	signedIn.HandleFunc("/settings/password", s.ChangePassword).Methods("POST")

	// ---- students ----
	student := signedIn.PathPrefix("/").Subrouter()
	student.Use(auth.RequireRole(models.RoleStudent))
	student.HandleFunc("/homework/submit", s.HomeworkSubmit).Methods("POST")
	student.HandleFunc("/my-attendance", s.MyAttendancePage).Methods("GET")
	student.HandleFunc("/my-attendance/face", s.MySaveFace).Methods("POST")
	student.HandleFunc("/my-attendance/fingerprint", s.MySaveFinger).Methods("POST")
	student.HandleFunc("/my-attendance/check-in", s.MyCheckIn).Methods("POST")
	student.HandleFunc("/my-attendance/ask", s.MyAsk).Methods("POST")

	// ---- admin + teacher ----
	staff := signedIn.PathPrefix("/").Subrouter()
	staff.Use(auth.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staff.HandleFunc("/students", s.StudentsPage).Methods("GET")
	staff.HandleFunc("/students/export", s.StudentsExport).Methods("GET")
	staff.HandleFunc("/students/view", s.StudentProfile).Methods("GET")
	staff.HandleFunc("/attendance", s.AttendancePage).Methods("GET")
	staff.HandleFunc("/attendance/save", s.AttendanceSave).Methods("POST")
	staff.HandleFunc("/attendance/camera", s.CameraPage).Methods("GET")
	staff.HandleFunc("/attendance/biometric", s.BiometricPage).Methods("GET")
	staff.HandleFunc("/attendance/face/enroll", s.EnrollFace).Methods("POST")
	staff.HandleFunc("/attendance/biometric/enroll", s.EnrollBiometric).Methods("POST")
	staff.HandleFunc("/attendance/check-in", s.CheckIn).Methods("POST")
	staff.HandleFunc("/attendance/face/remove", s.FaceRemove).Methods("POST")
	staff.HandleFunc("/attendance/biometric/remove", s.FingerRemove).Methods("POST")
	staff.HandleFunc("/attendance/requests", s.AttendanceRequestsPage).Methods("GET") // class teacher + admin (checked in handler)
	staff.HandleFunc("/attendance/requests/decide", s.AttendanceRequestDecide).Methods("POST")
	staff.HandleFunc("/marks", s.MarksPage).Methods("GET")
	staff.HandleFunc("/marks/save", s.MarksSave).Methods("POST")
	staff.HandleFunc("/homework/create", s.HomeworkCreate).Methods("POST")
	staff.HandleFunc("/homework/grade", s.HomeworkGrade).Methods("POST")
	staff.HandleFunc("/homework/delete", s.HomeworkDelete).Methods("POST")

	// ---- admin ----
	admin := signedIn.PathPrefix("/").Subrouter()
	admin.Use(auth.RequireRole(models.RoleAdmin))
	admin.HandleFunc("/students/create", s.StudentCreate).Methods("POST")
	admin.HandleFunc("/students/update", s.StudentUpdate).Methods("POST")
	admin.HandleFunc("/students/delete", s.StudentDelete).Methods("POST")
	admin.HandleFunc("/teachers/create", s.TeacherCreate).Methods("POST")
	admin.HandleFunc("/teachers/update", s.TeacherUpdate).Methods("POST")
	admin.HandleFunc("/teachers/delete", s.TeacherDelete).Methods("POST")
	admin.HandleFunc("/timetable/generate", s.TimetableGenerate).Methods("POST")
	admin.HandleFunc("/timetable/generate-all", s.TimetableGenerateAll).Methods("POST")
	admin.HandleFunc("/timetable/plan", s.TimetablePlan).Methods("POST")
	admin.HandleFunc("/timetable/set", s.TimetableSetPeriod).Methods("POST")
	admin.HandleFunc("/timetable/clear", s.TimetableClear).Methods("POST")
	admin.HandleFunc("/fees", s.FeesPage).Methods("GET")
	admin.HandleFunc("/fees/create", s.FeeCreate).Methods("POST")
	admin.HandleFunc("/fees/pay", s.FeePay).Methods("POST")
	admin.HandleFunc("/fees/delete", s.FeeDelete).Methods("POST")
	admin.HandleFunc("/notices/create", s.NoticeCreate).Methods("POST")
	admin.HandleFunc("/notices/delete", s.NoticeDelete).Methods("POST")
	admin.HandleFunc("/leaves/review", s.LeaveReview).Methods("POST") // only head teacher / admin approves
	admin.HandleFunc("/leaves/cover", s.CoverPage).Methods("GET")
	admin.HandleFunc("/leaves/cover/assign", s.CoverAssign).Methods("POST")
	admin.HandleFunc("/leaves/cover/remove", s.CoverRemove).Methods("POST")
	admin.HandleFunc("/settings/users/create", s.UserCreate).Methods("POST")
	admin.HandleFunc("/settings/users/delete", s.UserDelete).Methods("POST")
	admin.HandleFunc("/settings/users/password", s.UserResetPassword).Methods("POST")
	admin.HandleFunc("/settings/users/role", s.UserSetRole).Methods("POST")
	admin.HandleFunc("/settings/demo-reset", s.ResetDemo).Methods("POST")

	// security headers first, then the csrf check
	return middleware.SecurityHeaders(middleware.CrossOriginProtection(r))
}

func cacheFor1Hour(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}
