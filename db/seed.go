package db

import (
	crand "crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"school-monitor/models"
)

// EnsureAdmin makes the first admin if there is none,
// so a fresh install can always log in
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

// NewShareToken makes a random token for the parent notice link (cant be guessed)
func NewShareToken() string {
	b := make([]byte, 16)
	crand.Read(b)
	return hex.EncodeToString(b)
}

// ResetAll empties every table (used by "reset demo data" and the tests)
func ResetAll() error {
	_, err := DB.Exec(`TRUNCATE attendance_requests, password_requests, class_subjects, class_teachers, substitutions, leaves,
		assignment_submissions, assignments, notices, fees, timetable, marks, attendance, users, teachers, students
		RESTART IDENTITY CASCADE`)
	return err
}

// DemoAccount is one row of the demo list on the login page
type DemoAccount struct{ Role, Name, Detail, Username, Password string }

// DemoAccounts: the seed below makes exactly these logins
var DemoAccounts = []DemoAccount{
	{"Head Teacher", "Md. Abdur Rahim", "admin", "head", "head123"},
	{"Class teacher", "Kamal Hossain", "class 10, Maths", "kamal", "teacher123"},
	{"Teacher", "Shirin Akter", "Bangla", "shirin", "teacher123"},
	{"Student", "Ayesha Rahman", "class 10, roll 1", "s1001", "student123"},
	{"Student", "Rafiq Hasan", "class 10, flagged", "s1004", "student123"},
}

// SeedDemo fills an EMPTY database with a demo school (class 1 to 10).
// dates are around today so the pages always have fresh data.
// if students already exist it does nothing (real data is never touched)
func SeedDemo(today time.Time, schoolDays []string) (bool, error) {
	var count int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM students`).Scan(&count); err != nil || count > 0 {
		return false, err
	}

	// same password for all demo teachers / students, so hash only once (bcrypt is slow)
	hashes := map[string]string{}
	for _, p := range []string{"head123", "teacher123", "student123"} {
		h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
		if err != nil {
			return false, err
		}
		hashes[p] = string(h)
	}

	tx, err := DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	// exec remembers the first error so we dont need "if err" after every line
	exec := func(query string, args ...any) {
		if err == nil {
			_, err = tx.Exec(query, args...)
		}
	}
	// bulk inserts many rows with one statement (much faster on a far away db)
	bulk := func(table, columns string, rows [][]any) {
		perRow := len(strings.Split(columns, ","))
		for start := 0; start < len(rows) && err == nil; start += 500 {
			end := min(start+500, len(rows))
			var values []string
			var args []any
			for _, row := range rows[start:end] {
				marks := make([]string, perRow)
				for i := range marks {
					marks[i] = fmt.Sprintf("$%d", len(args)+i+1)
				}
				values = append(values, "("+strings.Join(marks, ", ")+")")
				args = append(args, row...)
			}
			_, err = tx.Exec(`INSERT INTO `+table+` (`+columns+`) VALUES `+strings.Join(values, ", "), args...)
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
	rng := rand.New(rand.NewPCG(2026, 12)) // fixed seed = same demo every time

	// teachers + logins. the head teacher's login is an admin
	var rows [][]any
	for _, t := range demoTeachers {
		email := strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(t.name, "Md. "), " ", ".")) + "@sunrise.edu.bd"
		phone := fmt.Sprintf("%s%02d-%06d", pickOne(rng, phonePrefix), 10+rng.IntN(90), rng.IntN(1000000))
		rows = append(rows, []any{t.name, email, phone, t.subject, t.designation})
	}
	bulk("teachers", "name, email, phone, subject, designation", rows)
	rows = nil
	for i, t := range demoTeachers {
		role, hash := "teacher", hashes["teacher123"]
		if i+1 == headTeacher {
			role, hash = "admin", hashes["head123"]
		}
		rows = append(rows, []any{t.username, hash, role, i + 1})
	}
	bulk("users", "username, password_hash, role, teacher_id", rows)

	// students + logins (s1001, s1002 ...). ids go 1, 2, 3 because the table was empty
	students := makeStudents(rng, today.Year())
	rows = nil
	for _, st := range students {
		rows = append(rows, []any{st.roll, st.name, st.class, st.phone, st.gender, st.guardian, st.address, st.birth, st.blood})
	}
	bulk("students", "roll_no, name, class, parent_phone, gender, guardian_name, address, birth_date, blood_group", rows)
	rows = nil
	for i := range students {
		rows = append(rows, []any{models.StudentUsername(i + 1), hashes["student123"], "student", i + 1})
	}
	bulk("users", "username, password_hash, role, student_id", rows)

	// how good every student is (marks), and how often they miss school
	level, absentRate := map[int]float64{}, map[int]int{}
	for i := range students {
		level[i+1] = float64(55 + rng.IntN(38)) // 55 to 92
		absentRate[i+1] = 2 + rng.IntN(5)       // 2 to 6 %
	}
	level[ayesha], level[tariq], level[nadia], level[rafiq], level[sadia], level[jamal] = 92, 70, 82, 44, 58, 63

	// attendance of the last 60 days (school days only). today is left empty for the live demo
	// "back" counts school days only, so "last 3 days" means last 3 school days
	rows = nil
	back := 0
	for d := 1; d <= 84; d++ {
		day := today.AddDate(0, 0, -d)
		if !isSchoolDay(day) {
			continue
		}
		back++
		for s := 1; s <= len(students); s++ {
			if s == lamia {
				continue
			}
			status := "present"
			roll := rng.IntN(100)
			switch {
			case s == rafiq && back <= 3:
				status = "absent" // 3 days in a row
			case s == rafiq && back <= 30 && back%3 == 0:
				status = "absent" // got worse this month
			case s == sadia && back%3 == 1:
				status = "absent"
			case s == farhan && back <= 2:
				status = "absent"
			case s == ayesha:
			case roll < absentRate[s]:
				status = "absent"
			case roll < absentRate[s]+3:
				status = "late"
			}
			rows = append(rows, []any{s, day.Format("2006-01-02"), status})
		}
	}
	bulk("attendance", "student_id, date, status", rows)

	// marks: class test (out of 20) and half-yearly (out of 100) for every subject.
	// the final exam is still to come
	rows = nil
	for s := 1; s <= len(students); s++ {
		if s == lamia {
			continue
		}
		for _, subject := range models.SubjectsFor(students[s-1].class) {
			for _, exam := range []string{"class_test", "half_yearly"} {
				pct := min(max(level[s]+float64(rng.IntN(17)-8), 5), 100)
				full := models.ExamMax(exam)
				rows = append(rows, []any{s, subject, exam, math.Round(pct*full/100*2) / 2, full})
			}
		}
	}
	bulk("marks", "student_id, subject, exam_type, score, max_score", rows)

	// homework. first 3 are class 10 (tests use ids 1-3)
	exec(`INSERT INTO assignments (title, description, class, subject, due_date) VALUES
		('Quadratic equations', 'Solve exercise 3.2, question 1 to 15. Show every step.', '10', 'Mathematics', $1),
		('Refraction lab report', 'Write the refraction experiment: aim, method, readings and result.', '10', 'Physics', $2),
		('Paragraph: a rainy day', 'Write a paragraph of about 200 words.', '10', 'English', $3),
		('Newton''s laws worksheet', 'Answer all questions of the worksheet given in class.', '9', 'Physics', $4),
		('Fractions practice', 'Exercise 4.2, question 1 to 10.', '7', 'Mathematics', $5),
		('Parts of a plant', 'Draw a plant and label root, stem, leaf and flower.', '5', 'Science', $6),
		('Bangla handwriting', 'Write page 12 of the text book in clean handwriting.', '3', 'Bangla', $4)`,
		date(-10), date(-3), date(5), date(4), date(-4), date(3))
	// who gave in the past ones: everybody in class 10 except Rafiq, Jamal (missed both)
	// and Sadia (missed the 2nd). class 7: two students missed
	rows = nil
	for s := 1; s <= len(students); s++ {
		st := students[s-1]
		var done []int
		switch {
		case s == lamia || s == rafiq || s == jamal:
		case s == sadia:
			done = []int{1}
		case st.class == "10":
			done = []int{1, 2}
		case st.class == "7" && st.roll > 2:
			done = []int{5}
		}
		for _, a := range done {
			status, grade := "graded", pickOne(rng, []string{"A+", "A", "A", "A-", "B"})
			if a == 2 && s%3 == 0 {
				status, grade = "submitted", ""
			}
			rows = append(rows, []any{a, s, "Given in the class notebook.", status, grade, today.AddDate(0, 0, -5)})
		}
	}
	bulk("assignment_submissions", "assignment_id, student_id, submission_text, status, grade, submitted_at", rows)

	// fees. fee id = student id for the first round (tests use fee 2 = Tariq, half paid)
	tuition := func(class string) int {
		switch class {
		case "1", "2", "3", "4", "5":
			return 1200
		case "6", "7", "8":
			return 1500
		}
		return 1800
	}
	rows = nil
	for s := 1; s <= len(students); s++ {
		amount := tuition(students[s-1].class)
		paid := 0
		switch {
		case s == tariq:
			paid = amount / 2
		case s == rafiq || s == lamia || s%6 == 0:
		case s%5 == 0:
			paid = amount / 2
		default:
			paid = amount
		}
		rows = append(rows, []any{s, "December tuition", amount, paid, date(10)})
	}
	for s := 1; s <= len(students); s++ {
		amount, paid := tuition(students[s-1].class), tuition(students[s-1].class)
		if s == rafiq || s%11 == 0 {
			paid = 0 // overdue now
		}
		if s != lamia {
			rows = append(rows, []any{s, "November tuition", amount, paid, date(-20)})
		}
	}
	for s := 1; s <= len(students); s++ {
		paid := 600
		if s%4 == 0 || s == rafiq {
			paid = 0
		}
		rows = append(rows, []any{s, "Final exam fee", 600, paid, date(3)})
	}
	bulk("fees", "student_id, title, amount, paid_amount, due_date", rows)

	examDay := today.AddDate(0, 0, nextSchoolDay(8))
	exec(`INSERT INTO notices (title, content, class, share_token, created_at) VALUES
		($1, 'Final exams start at 10:00 AM. Bring your admit card. The routine is on the notice board.', 'All', $2, now() - interval '2 days'),
		('Guardian meeting on Saturday', 'Guardians of all classes are requested to come at 10:00 AM to talk about the results.', 'All', $3, now() - interval '4 days'),
		('Class 10 test exam fee', 'Class 10 students must pay the test exam fee by this Thursday.', '10', $4, now() - interval '5 days'),
		('Science fair', 'Students of class 6 to 10 can give their project names to their class teacher.', 'All', $5, now() - interval '9 days')`,
		"Final exam starts on "+examDay.Format("2 January"), NewShareToken(), NewShareToken(), NewShareToken(), NewShareToken())

	// leaves: 1 = old approved (shows as excused), 2 = pending student leave,
	// 3 = pending TEACHER leave (to show the cover planner), 4 = teacher leave done earlier
	pastStart, pastEnd := date(-13), date(-12)
	exec(`INSERT INTO leaves (student_id, start_date, end_date, reason, status, reviewed_by)
		VALUES ($1, $2, $3, 'Fever, doctor''s note given', 'approved', 'head')`, nadia, pastStart, pastEnd)
	exec(`UPDATE attendance SET status = 'excused', method = 'leave'
		WHERE student_id = $1 AND date BETWEEN $2 AND $3`, nadia, pastStart, pastEnd)
	next := nextSchoolDay(1)
	exec(`INSERT INTO leaves (student_id, start_date, end_date, reason) VALUES ($1, $2, $2, 'Cousin''s wedding in Cumilla')`, tariq, date(next))
	exec(`INSERT INTO leaves (teacher_id, start_date, end_date, reason) VALUES ($1, $2, $3, 'Doctor appointment')`,
		kamal, date(next), date(nextSchoolDay(next+1)))
	exec(`INSERT INTO leaves (teacher_id, start_date, end_date, reason, status, reviewed_by)
		VALUES (3, $1, $1, 'Training at the upazila education office', 'approved', 'head')`, date(-8))

	// who teaches what in every class
	plan := planTeachers(models.Classes, models.SubjectsFor, models.DefaultPeriods)
	rows = nil
	for _, class := range models.Classes {
		for _, subj := range models.SubjectsFor(class) {
			rows = append(rows, []any{class, subj, plan[class][subj], models.DefaultPeriods(class, subj)})
		}
	}
	bulk("class_subjects", "class, subject, teacher_id, periods", rows)

	// class teachers: Kamal has class 10 (demo login), then small classes first
	// (they have only 3 teachers to choose from). the one with most periods there
	used := map[int]bool{headTeacher: true, kamal: true}
	rows = [][]any{{"10", kamal}}
	for _, class := range models.Classes[:9] {
		best, bestPeriods := 0, 0
		for _, subj := range models.SubjectsFor(class) {
			if id, n := plan[class][subj], models.DefaultPeriods(class, subj); !used[id] && n > bestPeriods {
				best, bestPeriods = id, n
			}
		}
		if best != 0 {
			used[best] = true
			rows = append(rows, []any{class, best})
		}
	}
	bulk("class_teachers", "class, teacher_id", rows)

	// one "forgot password" request, so the head teacher sees how it works
	exec(`INSERT INTO password_requests (user_id) SELECT id FROM users WHERE username = $1`, models.StudentUsername(9))

	// students who ask to be marked present on the last school day
	// (2 in class 10 for Kamal, 1 in class 7 that only the head teacher sees)
	last := today.AddDate(0, 0, -1)
	for !isSchoolDay(last) {
		last = last.AddDate(0, 0, -1)
	}
	lastDay := last.Format("2006-01-02")
	exec(`UPDATE attendance SET status = 'absent', method = 'manual' WHERE student_id IN (8, 10) AND date = $1`, lastDay)
	exec(`INSERT INTO attendance_requests (student_id, date, note) VALUES
		(8, $1, 'I came at 8:50 but the camera in the class was not working.'),
		(10, $1, ''),
		((SELECT id FROM students WHERE class = '7' AND roll_no = 3), $1, 'I was in the science fair room in period 1.')`, lastDay)

	if err != nil {
		return false, fmt.Errorf("seed demo data: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}

	// timetable is made by the real generator from the class plans
	missing, err := MakeAllRoutines(schoolDays)
	if err != nil {
		return false, err
	}
	if len(missing) > 0 {
		log.Printf("demo routine: some periods did not fit: %v", missing)
	}

	log.Println("demo data loaded")
	return true, nil
}
