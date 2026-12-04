package db

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"slices"
	"time"

	"golang.org/x/crypto/bcrypt"

	"school-monitor/services"
)

// EnsureAdmin creates the first admin account when the database has none,
// so a fresh installation can always be logged into.
func EnsureAdmin(username, password string) error {
	n, err := CountAdmins()
	if err != nil || n > 0 {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := CreateUser(username, string(hash), "admin", 0, 0); err != nil {
		return err
	}
	log.Printf("created admin account %q", username)
	return nil
}

// NewShareToken returns a random, unguessable token for a parent notice link
// (128 bits from crypto/rand, so links cannot be enumerated).
func NewShareToken() string {
	b := make([]byte, 16)
	rand.Read(b) // crypto/rand.Read never returns an error on supported platforms
	return hex.EncodeToString(b)
}

// ResetAll deletes every row from every table (demo mode "reset" button and tests).
// RESTART IDENTITY makes IDs start from 1 again.
func ResetAll() error {
	_, err := DB.Exec(`TRUNCATE substitutions, leaves, assignment_submissions, assignments, notices,
		fees, timetable, marks, attendance, users, teachers, students RESTART IDENTITY CASCADE`)
	return err
}

// SeedDemo fills an EMPTY database with a realistic school, dated relative to
// today, so the dashboard always has recent data to show. Returns false if
// students already exist (real data is never touched).
//
// The data is chosen to show every feature: a student whose attendance is
// falling (Rafiq), missed homework (Jamal), an approved leave shown as excused,
// a pending teacher leave that needs cover, and a newly joined student (Lamia)
// with no data yet.
func SeedDemo(today time.Time, schoolDays []string) (bool, error) {
	var count int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM students`).Scan(&count); err != nil || count > 0 {
		return false, err
	}

	tx, err := DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	exec := func(query string, args ...any) {
		if err == nil {
			_, err = tx.Exec(query, args...)
		}
	}
	date := func(daysFromToday int) string { return today.AddDate(0, 0, daysFromToday).Format("2006-01-02") }
	isSchoolDay := func(t time.Time) bool { return slices.Contains(schoolDays, t.Format("Mon")) }
	nextSchoolDay := func(after int) int {
		for d := after; ; d++ {
			if isSchoolDay(today.AddDate(0, 0, d)) {
				return d
			}
		}
	}

	teachers := [][4]string{
		{"Kamal Hossain", "kamal@school.edu", "01711-000101", "Mathematics"},
		{"Shirin Akter", "shirin@school.edu", "01711-000102", "Physics"},
		{"Rezaul Karim", "rezaul@school.edu", "01711-000103", "English"},
		{"Nusrat Jahan", "nusrat@school.edu", "01711-000104", "Computer Science"},
		{"Arif Chowdhury", "arif@school.edu", "01711-000105", "Mathematics"},
		{"Tania Rahman", "tania@school.edu", "01711-000106", "Chemistry"},
	}
	for _, t := range teachers {
		exec(`INSERT INTO teachers (name, email, phone, subject) VALUES ($1, $2, $3, $4)`, t[0], t[1], t[2], t[3])
	}

	students := [][4]string{ // roll, name, class, phone
		{"101", "Ayesha Rahman", "10", "01811-112201"},
		{"102", "Tariq Mahmud", "10", "01811-112202"},
		{"103", "Nadia Islam", "10", "01811-112203"},
		{"104", "Rafiq Hasan", "10", "01811-112204"},
		{"105", "Sadia Chowdhury", "10", "01811-112205"},
		{"106", "Imran Kabir", "10", "01811-112206"},
		{"107", "Jamal Uddin", "10", "01811-112207"},
		{"201", "Farhan Ahmed", "9", "01811-223301"},
		{"202", "Samira Karim", "9", "01811-223302"},
		{"203", "Lamia Haque", "9", "01811-223303"},
	}
	for _, s := range students {
		exec(`INSERT INTO students (roll_no, name, class, parent_phone) VALUES ($1, $2, $3, $4)`, s[0], s[1], s[2], s[3])
	}
	// IDs are 1..N in insertion order because the tables were empty.
	const (
		ayesha, tariq, nadia, rafiq, sadia, imran, jamal, farhan, samira, lamia = 1, 2, 3, 4, 5, 6, 7, 8, 9, 10
		kamal, arif                                                             = 1, 5
	)

	// Demo logins (password = role + "123").
	for _, acc := range []struct {
		user, pass, role   string
		student, teacherID int
	}{
		{"teacher", "teacher123", "teacher", 0, kamal},
		{"arif", "teacher123", "teacher", 0, arif},
		{"student", "student123", "student", ayesha, 0},
		{"rafiq", "student123", "student", rafiq, 0},
	} {
		hash, hErr := bcrypt.GenerateFromPassword([]byte(acc.pass), bcrypt.DefaultCost)
		if hErr != nil {
			return false, hErr
		}
		exec(`INSERT INTO users (username, password_hash, role, student_id, teacher_id)
			VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, 0))`, acc.user, string(hash), acc.role, acc.student, acc.teacherID)
	}

	// Attendance for the last 60 days (school days only; today is left for the live demo).
	for back := 1; back <= 60; back++ {
		day := today.AddDate(0, 0, -back)
		if !isSchoolDay(day) {
			continue
		}
		for id := ayesha; id <= samira; id++ { // Lamia joined recently: no history
			status := "present"
			switch {
			case id == rafiq && back <= 3:
				status = "absent" // three days in a row -> absence alert
			case id == rafiq && back <= 30 && back%3 == 0:
				status = "absent" // recent decline -> "attendance fell" reason
			case id == sadia && back%3 == 1:
				status = "absent"
			case id == farhan && back <= 2:
				status = "absent"
			case (back*7+id*3)%17 == 0:
				status = "late"
			case (back*5+id)%23 == 0:
				status = "absent"
			}
			exec(`INSERT INTO attendance (student_id, date, status) VALUES ($1, $2, $3)`, id, day.Format("2006-01-02"), status)
		}
	}

	// Mid-term marks (Imran and Lamia have none yet).
	marks := map[int][3]float64{ // Mathematics, Physics, English
		ayesha: {92, 88, 85}, tariq: {72, 68, 74}, nadia: {81, 79, 84}, rafiq: {35, 38, 52},
		sadia: {55, 49, 61}, jamal: {66, 58, 70}, farhan: {55, 52, 60}, samira: {90, 86, 94},
	}
	for id, m := range marks {
		for i, subject := range []string{"Mathematics", "Physics", "English"} {
			exec(`INSERT INTO marks (student_id, subject, exam_type, score) VALUES ($1, $2, 'midterm', $3)`, id, subject, m[i])
		}
	}

	// Homework: two past assignments for class 10, upcoming ones for both classes.
	exec(`INSERT INTO assignments (title, description, class, subject, due_date) VALUES
		('Quadratic equations practice', 'Solve exercises 1-15 from chapter 3 and show every factoring step.', '10', 'Mathematics', $1),
		('Optics lab report', 'Write up the refraction experiment: aim, method, readings and conclusion.', '10', 'Physics', $2),
		('Essay: my village', 'Write 300 words about a place you know well.', '10', 'English', $3),
		('Newton''s laws worksheet', 'Answer all questions on the worksheet handed out in class.', '9', 'Physics', $4)`,
		date(-10), date(-3), date(5), date(4))
	for _, sub := range []struct {
		assignment, student int
		status, grade       string
	}{
		{1, ayesha, "graded", "A+"}, {2, ayesha, "graded", "A"},
		{1, tariq, "submitted", ""}, {2, tariq, "submitted", ""},
		{1, nadia, "graded", "A"}, {2, nadia, "submitted", ""},
		{1, sadia, "submitted", ""}, {2, imran, "submitted", ""}, {1, imran, "submitted", ""},
		{4, farhan, "submitted", ""},
	} {
		exec(`INSERT INTO assignment_submissions (assignment_id, student_id, submission_text, status, grade, submitted_at)
			VALUES ($1, $2, 'Submitted in class notebook.', $3, $4, now())`, sub.assignment, sub.student, sub.status, sub.grade)
	}

	// Fees (amounts in taka).
	exec(`INSERT INTO fees (student_id, title, amount, paid_amount, due_date) VALUES
		($1, 'Term 1 tuition', 5000, 5000, $6),
		($2, 'Term 1 tuition', 5000, 2000, $6),
		($3, 'Lab and exam fee', 1500, 0, $7),
		($4, 'Term 1 tuition', 5000, 0, $6),
		($5, 'Term 1 tuition', 4500, 4500, $6)`,
		ayesha, tariq, nadia, rafiq, farhan, date(10), date(-5))

	exec(`INSERT INTO notices (title, content, class, share_token) VALUES
		('Mid-term examination schedule', 'Mid-term exams begin next week at 9:00 AM. Students must bring their ID cards and arrive 15 minutes early.', 'All', $1),
		('Class 10 physics lab reminder', 'Class 10 students must submit their optics lab notebooks by Thursday.', '10', $2)`,
		NewShareToken(), NewShareToken())

	// Leaves: one past approved leave (shown as excused), one pending student
	// leave, and one pending TEACHER leave to demonstrate substitute planning.
	pastStart, pastEnd := date(-13), date(-12)
	exec(`INSERT INTO leaves (student_id, start_date, end_date, reason, status, reviewed_by)
		VALUES ($1, $2, $3, 'Fever, doctor''s note attached', 'approved', 'admin')`, nadia, pastStart, pastEnd)
	exec(`UPDATE attendance SET status = 'excused', method = 'leave'
		WHERE student_id = $1 AND date BETWEEN $2 AND $3`, nadia, pastStart, pastEnd)
	next := nextSchoolDay(1)
	exec(`INSERT INTO leaves (student_id, start_date, end_date, reason) VALUES ($1, $2, $2, 'Family wedding')`, tariq, date(next))
	exec(`INSERT INTO leaves (teacher_id, start_date, end_date, reason) VALUES ($1, $2, $3, 'Medical appointment')`,
		kamal, date(next), date(nextSchoolDay(next+1)))

	if err != nil {
		return false, fmt.Errorf("seed demo data: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}

	// Timetables are generated by the real scheduler, class by class.
	teacherInfos, err := TeacherInfos()
	if err != nil {
		return false, err
	}
	for _, class := range []string{"10", "9"} {
		busy, err := BusyInOtherClasses(class)
		if err != nil {
			return false, err
		}
		if err := ReplaceClassTimetable(class, services.BuildWeek(class, schoolDays, teacherInfos, busy)); err != nil {
			return false, err
		}
	}

	log.Println("demo data loaded")
	return true, nil
}
