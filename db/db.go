package db

import (
	"database/sql"
	"log"

	_ "github.com/mattn/go-sqlite3" // SQLite driver
	"golang.org/x/crypto/bcrypt"
)

// DB is the global database connection. Opened once at startup, used everywhere.
var DB *sql.DB

// Connect opens the SQLite file and creates it if it doesn't exist.
func Connect(path string) {
	var err error
	DB, err = sql.Open("sqlite3", path+"?_foreign_keys=on")
	if err != nil {
		log.Fatal("Failed to open database:", err)
	}
	// Quick check that it actually works
	if err = DB.Ping(); err != nil {
		log.Fatal("Database not reachable:", err)
	}
	log.Println("Database connected:", path)
}

// RunMigrations creates all tables if they don't exist yet.
// This runs every time the server starts — safe because of IF NOT EXISTS.
func RunMigrations() {
	tables := []string{
		// 1. Users & login
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL CHECK(role IN ('admin','teacher','student','parent')),
			ref_id INTEGER
		)`,

		// 2. Students
		`CREATE TABLE IF NOT EXISTS students (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			roll_no TEXT UNIQUE NOT NULL,
			name TEXT NOT NULL,
			class TEXT NOT NULL,
			section TEXT DEFAULT 'A',
			parent_phone TEXT,
			face_token TEXT,
			webauthn_cred_id TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// 3. Teachers
		`CREATE TABLE IF NOT EXISTS teachers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			email TEXT UNIQUE NOT NULL,
			phone TEXT,
			subject TEXT NOT NULL
		)`,

		// 4. Attendance
		`CREATE TABLE IF NOT EXISTS attendance (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			student_id INTEGER REFERENCES students(id) ON DELETE CASCADE,
			date DATE NOT NULL,
			status TEXT CHECK(status IN ('present','absent','late','excused')),
			method TEXT DEFAULT 'manual' CHECK(method IN ('manual','camera','biometric')),
			marked_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(student_id, date)
		)`,

		// 5. Marks
		`CREATE TABLE IF NOT EXISTS marks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			student_id INTEGER REFERENCES students(id) ON DELETE CASCADE,
			subject TEXT NOT NULL,
			exam_type TEXT CHECK(exam_type IN ('quiz','midterm','final')),
			score REAL NOT NULL,
			max_score REAL DEFAULT 100
		)`,

		// 6. Timetable
		`CREATE TABLE IF NOT EXISTS timetable (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			class TEXT NOT NULL,
			day TEXT CHECK(day IN ('Mon','Tue','Wed','Thu','Fri')),
			period_no INTEGER NOT NULL,
			start_time TEXT NOT NULL,
			end_time TEXT NOT NULL,
			subject TEXT NOT NULL,
			teacher_id INTEGER REFERENCES teachers(id)
		)`,

		// 7. Fees
		`CREATE TABLE IF NOT EXISTS fees (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			student_id INTEGER REFERENCES students(id) ON DELETE CASCADE,
			title TEXT NOT NULL,
			amount REAL NOT NULL,
			paid_amount REAL DEFAULT 0,
			due_date DATE NOT NULL,
			status TEXT CHECK(status IN ('paid','pending','partial'))
		)`,

		// 8. Notices
		`CREATE TABLE IF NOT EXISTS notices (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			content TEXT NOT NULL,
			class TEXT,
			share_token TEXT UNIQUE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// 9. Homework & Assignments
		`CREATE TABLE IF NOT EXISTS assignments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			class TEXT NOT NULL,
			subject TEXT NOT NULL,
			due_date DATE NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// 10. Assignment Submissions & Grading
		`CREATE TABLE IF NOT EXISTS assignment_submissions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			assignment_id INTEGER REFERENCES assignments(id) ON DELETE CASCADE,
			student_id INTEGER REFERENCES students(id) ON DELETE CASCADE,
			submission_text TEXT,
			status TEXT DEFAULT 'pending' CHECK(status IN ('pending','submitted','graded')),
			grade TEXT,
			feedback TEXT,
			submitted_at DATETIME,
			UNIQUE(assignment_id, student_id)
		)`,

		// 11. Leave Requests (Students & Teachers)
		`CREATE TABLE IF NOT EXISTS leaves (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			applicant_type TEXT NOT NULL CHECK(applicant_type IN ('student','teacher')),
			applicant_id INTEGER NOT NULL,
			start_date DATE NOT NULL,
			end_date DATE NOT NULL,
			reason TEXT NOT NULL,
			status TEXT DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected')),
			reviewed_by TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
	}

	for _, q := range tables {
		if _, err := DB.Exec(q); err != nil {
			log.Fatal("Migration failed:", err)
		}
	}
	log.Println("All tables ready.")
}

// SeedAdmin inserts a default admin account if no users exist yet.
func SeedAdmin() {
	var count int
	DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if count > 0 {
		return // already have users, skip
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		log.Println("Seed admin password hash failed:", err)
		return
	}

	_, err = DB.Exec(
		"INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?)",
		"admin", string(hash), "admin",
	)
	if err != nil {
		log.Println("Seed admin failed:", err)
		return
	}
	log.Println("Default admin account created (admin / admin123)")
}
