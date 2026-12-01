package db

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// SeedDemoData populates realistic sample records if the students table is empty.
// Safe to call multiple times; returns true if data was inserted, false if skipped.
func SeedDemoData() bool {
	var studentCount int
	if err := DB.QueryRow("SELECT COUNT(*) FROM students").Scan(&studentCount); err != nil || studentCount > 0 {
		return false
	}

	// 1. Sample Teachers
	teachers := []struct {
		name, email, phone, subject string
	}{
		{"Dr. Alan Grant", "grant@schoolos.edu", "01711-000101", "Mathematics"},
		{"Prof. Ellie Sattler", "sattler@schoolos.edu", "01711-000102", "Physics"},
		{"Ms. Clara Oswald", "oswald@schoolos.edu", "01711-000103", "English"},
		{"Mr. Marcus Vance", "vance@schoolos.edu", "01711-000104", "Computer Science"},
	}
	for _, t := range teachers {
		_, _ = DB.Exec(
			"INSERT OR IGNORE INTO teachers (name, email, phone, subject) VALUES (?, ?, ?, ?)",
			t.name, t.email, t.phone, t.subject,
		)
	}

	// 2. Sample Students (Class 10 and Class 9)
	students := []struct {
		roll, name, class, section, phone string
	}{
		{"101", "Ayesha Rahman", "10", "A", "01811-112201"},
		{"102", "Tariq Mahmud", "10", "A", "01811-112202"},
		{"103", "Nadia Islam", "10", "A", "01811-112203"},
		{"104", "Rafiq Hasan", "10", "A", "01811-112204"},
		{"201", "Farhan Ahmed", "9", "A", "01811-223301"},
		{"202", "Samira Karim", "9", "A", "01811-223302"},
	}
	var studentIDs []int64
	for _, s := range students {
		res, err := DB.Exec(
			"INSERT INTO students (roll_no, name, class, section, parent_phone) VALUES (?, ?, ?, ?, ?)",
			s.roll, s.name, s.class, s.section, s.phone,
		)
		if err == nil {
			id, _ := res.LastInsertId()
			studentIDs = append(studentIDs, id)
		}
	}

	// 3. Additional Demo User Accounts (teacher & student roles)
	teacherHash, _ := bcrypt.GenerateFromPassword([]byte("teacher123"), bcrypt.DefaultCost)
	studentHash, _ := bcrypt.GenerateFromPassword([]byte("student123"), bcrypt.DefaultCost)
	_, _ = DB.Exec("INSERT OR IGNORE INTO users (username, password_hash, role) VALUES (?, ?, ?)", "teacher", string(teacherHash), "teacher")
	if len(studentIDs) > 0 {
		_, _ = DB.Exec("INSERT OR IGNORE INTO users (username, password_hash, role, ref_id) VALUES (?, ?, ?, ?)", "student", string(studentHash), "student", studentIDs[0])
	}

	// 4. Attendance for last 4 days (gives Student 104 a 3-day absence streak for Dashboard Alert)
	now := time.Now()
	for d := 3; d >= 0; d-- {
		dateStr := now.AddDate(0, 0, -d).Format("2006-01-02")
		for idx, sid := range studentIDs {
			status := "present"
			if idx == 3 && d <= 2 {
				// Rafiq Hasan (104) absent for 3 consecutive days -> triggers Risk + Absence Warning
				status = "absent"
			} else if idx == 1 && d == 1 {
				status = "late"
			} else if idx == 4 && d <= 1 {
				status = "absent"
			}
			_, _ = DB.Exec(
				"INSERT OR IGNORE INTO attendance (student_id, date, status, method) VALUES (?, ?, ?, 'manual')",
				sid, dateStr, status,
			)
		}
	}

	// 5. Midterm Marks (covers Good, Warning, and Critical tiers)
	marksData := []struct {
		idx     int
		subject string
		score   float64
	}{
		{0, "Mathematics", 92}, {0, "Physics", 88}, {0, "English", 85},
		{1, "Mathematics", 72}, {1, "Physics", 68}, {1, "English", 74},
		{2, "Mathematics", 81}, {2, "Physics", 79}, {2, "English", 84},
		{3, "Mathematics", 38}, {3, "Physics", 42}, {3, "English", 45},
		{4, "Mathematics", 55}, {4, "Physics", 52},
		{5, "Mathematics", 90}, {5, "English", 94},
	}
	for _, m := range marksData {
		if m.idx < len(studentIDs) {
			_, _ = DB.Exec(
				"INSERT INTO marks (student_id, subject, exam_type, score, max_score) VALUES (?, ?, 'midterm', ?, 100)",
				studentIDs[m.idx], m.subject, m.score,
			)
		}
	}

	// 6. Sample Fee Invoices
	dueSoon := now.AddDate(0, 0, 14).Format("2006-01-02")
	overdueDate := now.AddDate(0, 0, -5).Format("2006-01-02")
	if len(studentIDs) >= 3 {
		_, _ = DB.Exec("INSERT INTO fees (student_id, title, amount, paid_amount, due_date, status) VALUES (?, 'Term 1 Tuition Fee', 500, 500, ?, 'paid')", studentIDs[0], dueSoon)
		_, _ = DB.Exec("INSERT INTO fees (student_id, title, amount, paid_amount, due_date, status) VALUES (?, 'Term 1 Tuition Fee', 500, 200, ?, 'partial')", studentIDs[1], dueSoon)
		_, _ = DB.Exec("INSERT INTO fees (student_id, title, amount, paid_amount, due_date, status) VALUES (?, 'Lab & Exam Fee', 150, 0, ?, 'pending')", studentIDs[2], overdueDate)
	}

	// 7. Sample Notices with Share Tokens
	b1 := make([]byte, 6)
	b2 := make([]byte, 6)
	_, _ = rand.Read(b1)
	_, _ = rand.Read(b2)
	_, _ = DB.Exec(
		"INSERT INTO notices (title, content, class, share_token) VALUES (?, ?, 'All', ?)",
		"Fall 2026 Midterm Examination Schedule",
		"Midterm examinations will begin next Monday at 9:00 AM. Students must bring their ID cards and arrive 15 minutes early.",
		"p-"+hex.EncodeToString(b1),
	)
	_, _ = DB.Exec(
		"INSERT INTO notices (title, content, class, share_token) VALUES (?, ?, '10', ?)",
		"Grade 10 Physics Lab Submission Reminder",
		"All Grade 10 students must submit their Optics lab notebooks by Thursday afternoon.",
		"p-"+hex.EncodeToString(b2),
	)

	// 8. Sample Homework Assignment
	res, err := DB.Exec(
		"INSERT INTO assignments (title, description, class, subject, due_date) VALUES (?, ?, '10', 'Mathematics', ?)",
		"Quadratic Equations Practice Set",
		"Solve exercises 1-15 from Chapter 3 and show all factoring steps.",
		dueSoon,
	)
	if err == nil {
		assignID, _ := res.LastInsertId()
		for i := 0; i < 4 && i < len(studentIDs); i++ {
			status := "pending"
			subText := ""
			grade := ""
			if i == 0 {
				status = "graded"
				subText = "Completed all 15 problems in attached PDF."
				grade = "A+"
			} else if i == 1 {
				status = "submitted"
				subText = "Submitted handwritten scan."
			}
			_, _ = DB.Exec(
				"INSERT OR IGNORE INTO assignment_submissions (assignment_id, student_id, submission_text, status, grade) VALUES (?, ?, ?, ?, ?)",
				assignID, studentIDs[i], subText, status, grade,
			)
		}
	}

	// 9. Sample Leave Request
	if len(studentIDs) >= 2 {
		_, _ = DB.Exec(
			"INSERT INTO leaves (applicant_type, applicant_id, start_date, end_date, reason, status) VALUES ('student', ?, ?, ?, 'Family medical appointment', 'pending')",
			studentIDs[1], now.AddDate(0, 0, 1).Format("2006-01-02"), now.AddDate(0, 0, 2).Format("2006-01-02"),
		)
	}

	log.Println("Sample demo data seeded successfully.")
	return true
}
