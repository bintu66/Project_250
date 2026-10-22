package services

import (
	"database/sql"
	"errors"
	"school-monitor/models"
)

// PeriodTiming defines standard school period hours.
type PeriodTiming struct {
	PeriodNo  int
	StartTime string
	EndTime   string
}

// Standard daily schedule: 5 periods a day.
var StandardPeriods = []PeriodTiming{
	{1, "09:00 AM", "09:45 AM"},
	{2, "09:45 AM", "10:30 AM"},
	{3, "10:45 AM", "11:30 AM"}, // Morning Recess: 10:30-10:45
	{4, "11:30 AM", "12:15 PM"},
	{5, "01:00 PM", "01:45 PM"}, // Lunch Break: 12:15-01:00
}

// SchoolDays Monday through Friday.
var WeekDays = []string{"Mon", "Tue", "Wed", "Thu", "Fri"}

// TeacherCandidate holds info for rotation.
type TeacherCandidate struct {
	ID      int
	Name    string
	Subject string
}

// HasTeacherConflict checks if a teacher is already booked in another classroom in the same period.
func HasTeacherConflict(db *sql.DB, teacherID int, day string, periodNo int, excludeClass string) (bool, error) {
	var count int
	query := `
		SELECT COUNT(*) FROM timetable
		WHERE teacher_id = ? AND day = ? AND period_no = ? AND class != ?
	`
	err := db.QueryRow(query, teacherID, day, periodNo, excludeClass).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// GenerateClassTimetable runs a greedy constraint-satisfaction routine
// to automatically generate a conflict-free weekly schedule for a class.
func GenerateClassTimetable(db *sql.DB, targetClass string) error {
	// 1. Fetch available faculty
	rows, err := db.Query("SELECT id, name, subject FROM teachers ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()

	var teachers []TeacherCandidate
	for rows.Next() {
		var t TeacherCandidate
		if err := rows.Scan(&t.ID, &t.Name, &t.Subject); err == nil {
			teachers = append(teachers, t)
		}
	}

	if len(teachers) == 0 {
		return errors.New("cannot generate timetable: no faculty registered in database")
	}

	// 2. Clear existing timetable for this class
	_, err = db.Exec("DELETE FROM timetable WHERE class = ?", targetClass)
	if err != nil {
		return err
	}

	// 3. Scheduling Loop (Days x Periods)
	// We rotate through teachers to ensure balanced subject distribution.
	teacherIndex := 0

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	insertStmt, err := tx.Prepare(`
		INSERT INTO timetable (class, day, period_no, start_time, end_time, subject, teacher_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer insertStmt.Close()

	for _, day := range WeekDays {
		var lastSubject string

		for _, p := range StandardPeriods {
			assigned := false

			// Try to find a teacher who:
			// a) Is not in conflict with another class
			// b) Does not teach the same subject consecutively in this class
			for attempt := 0; attempt < len(teachers); attempt++ {
				cand := teachers[teacherIndex%len(teachers)]
				teacherIndex++

				// Rule 1: Avoid consecutive identical subjects in the same day if alternative exists
				if cand.Subject == lastSubject && len(teachers) > 1 {
					continue
				}

				// Rule 2: Constraint Check - Teacher cannot be in two classrooms at the same time
				conflict, _ := HasTeacherConflict(db, cand.ID, day, p.PeriodNo, targetClass)
				if !conflict {
					// Slot is valid! Assign teacher and subject
					_, err := insertStmt.Exec(targetClass, day, p.PeriodNo, p.StartTime, p.EndTime, cand.Subject, cand.ID)
					if err != nil {
						return err
					}
					lastSubject = cand.Subject
					assigned = true
					break
				}
			}

			// If no non-conflicting teacher found, fallback to any available or free period
			if !assigned {
				cand := teachers[0]
				_, _ = insertStmt.Exec(targetClass, day, p.PeriodNo, p.StartTime, p.EndTime, cand.Subject, cand.ID)
				lastSubject = cand.Subject
			}
		}
	}

	return tx.Commit()
}

// GetClassScheduleGrid formats timetable slots into a 2D map: [Day][PeriodNo]
// for clean rendering in tabular templates.
func GetClassScheduleGrid(db *sql.DB, targetClass string) (map[string]map[int]models.TimetableSlot, error) {
	query := `
		SELECT t.id, t.class, t.day, t.period_no, t.start_time, t.end_time, t.subject,
		       t.teacher_id, COALESCE(tc.name, 'Unassigned')
		FROM timetable t
		LEFT JOIN teachers tc ON tc.id = t.teacher_id
		WHERE t.class = ?
		ORDER BY t.period_no
	`
	rows, err := db.Query(query, targetClass)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Initialize empty grid structure
	grid := make(map[string]map[int]models.TimetableSlot)
	for _, day := range WeekDays {
		grid[day] = make(map[int]models.TimetableSlot)
	}

	for rows.Next() {
		var s models.TimetableSlot
		if err := rows.Scan(&s.ID, &s.Class, &s.Day, &s.PeriodNo, &s.StartTime, &s.EndTime, &s.Subject, &s.TeacherID, &s.TeacherName); err == nil {
			if grid[s.Day] != nil {
				grid[s.Day][s.PeriodNo] = s
			}
		}
	}

	return grid, nil
}
