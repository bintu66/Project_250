package db

import (
	"database/sql"
	"errors"
	"time"

	"school-monitor/models"
	"school-monitor/services"
)

// ClassTimetable: all periods of a class for the week
func ClassTimetable(class string) ([]models.TimetableSlot, error) {
	rows, err := DB.Query(`
		SELECT t.id, t.class, t.day, t.period_no, t.subject, COALESCE(t.teacher_id, 0), COALESCE(te.name, '')
		FROM timetable t
		LEFT JOIN teachers te ON te.id = t.teacher_id
		WHERE t.class = $1
		ORDER BY t.period_no`, class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.TimetableSlot
	for rows.Next() {
		var s models.TimetableSlot
		if err := rows.Scan(&s.ID, &s.Class, &s.Day, &s.PeriodNo, &s.Subject, &s.TeacherID, &s.TeacherName); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// TeacherTimetable: the periods of one teacher in all classes (their own routine)
func TeacherTimetable(teacherID int) ([]models.TeacherSlot, error) {
	rows, err := DB.Query(`SELECT day, period_no, class, subject FROM timetable WHERE teacher_id = $1`, teacherID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.TeacherSlot
	for rows.Next() {
		var s models.TeacherSlot
		if err := rows.Scan(&s.Day, &s.PeriodNo, &s.Class, &s.Subject); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// TeacherInfos: teachers in the form the cover planner wants
func TeacherInfos() ([]services.TeacherInfo, error) {
	teachers, err := ListTeachers()
	if err != nil {
		return nil, err
	}
	out := make([]services.TeacherInfo, len(teachers))
	for i, t := range teachers {
		out[i] = services.TeacherInfo{ID: t.ID, Name: t.Name, Subject: t.Subject}
	}
	return out, nil
}

// BusyInOtherClasses: every (teacher, day, period) already used by OTHER classes,
// so the generator does not make clashes
func BusyInOtherClasses(class string) (map[services.BusyKey]bool, error) {
	rows, err := DB.Query(`SELECT teacher_id, day, period_no FROM timetable
		WHERE class <> $1 AND teacher_id IS NOT NULL`, class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	busy := make(map[services.BusyKey]bool)
	for rows.Next() {
		var k services.BusyKey
		if err := rows.Scan(&k.TeacherID, &k.Day, &k.Period); err != nil {
			return nil, err
		}
		busy[k] = true
	}
	return busy, rows.Err()
}

// ReplaceClassTimetable swaps the routine in one transaction.
// if something fails the old routine stays
func ReplaceClassTimetable(class string, slots []models.TimetableSlot) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM timetable WHERE class = $1`, class); err != nil {
		return err
	}
	for _, s := range slots {
		if _, err := tx.Exec(`INSERT INTO timetable (class, day, period_no, subject, teacher_id)
			VALUES ($1, $2, $3, $4, NULLIF($5, 0))`, class, s.Day, s.PeriodNo, s.Subject, s.TeacherID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func ClearClassTimetable(class string) error {
	_, err := DB.Exec(`DELETE FROM timetable WHERE class = $1`, class)
	return err
}

// MakeClassRoutine builds the routine of one class from its subject plan and saves it.
// busy = periods teachers already have in other classes, it gets the new ones added
func MakeClassRoutine(class string, days []string, busy map[services.BusyKey]bool) (missing map[string]int, err error) {
	plan, err := ClassSubjects(class)
	if err != nil {
		return nil, err
	}
	lessons := make([]services.Lesson, len(plan))
	for i, c := range plan {
		lessons[i] = services.Lesson{Subject: c.Subject, TeacherID: c.TeacherID, Periods: c.Periods}
	}
	week, missing := services.MakeRoutine(class, lessons, days, models.PeriodsPerDay(class), busy)
	if err := ReplaceClassTimetable(class, week); err != nil {
		return nil, err
	}
	for _, s := range week {
		if s.TeacherID != 0 {
			busy[services.BusyKey{TeacherID: s.TeacherID, Day: s.Day, Period: s.PeriodNo}] = true
		}
	}
	return missing, nil
}

// MakeAllRoutines makes the routine of every class again, class 1 first:
// small classes only have the morning periods, so they need to pick first.
// gives class -> missing
func MakeAllRoutines(days []string) (map[string]map[string]int, error) {
	if _, err := DB.Exec(`DELETE FROM timetable`); err != nil {
		return nil, err
	}
	busy := map[services.BusyKey]bool{}
	out := map[string]map[string]int{}
	for _, class := range models.Classes {
		missing, err := MakeClassRoutine(class, days, busy)
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			out[class] = missing
		}
	}
	return out, nil
}

// SetPeriod puts a subject (with the teacher from the class plan) in one period,
// subject "" makes the period empty. gives the class that teacher already has
// then, if any (and saves nothing)
func SetPeriod(class, day string, period int, subject string, teacherID int) (clashClass string, err error) {
	if subject == "" {
		_, err := DB.Exec(`DELETE FROM timetable WHERE class = $1 AND day = $2 AND period_no = $3`, class, day, period)
		return "", err
	}
	if teacherID != 0 {
		err := DB.QueryRow(`SELECT class FROM timetable WHERE teacher_id = $1 AND day = $2 AND period_no = $3 AND class <> $4`,
			teacherID, day, period, class).Scan(&clashClass)
		if err == nil {
			return clashClass, nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	_, err = DB.Exec(`INSERT INTO timetable (class, day, period_no, subject, teacher_id)
		VALUES ($1, $2, $3, $4, NULLIF($5, 0))
		ON CONFLICT (class, day, period_no) DO UPDATE SET subject = EXCLUDED.subject, teacher_id = EXCLUDED.teacher_id`,
		class, day, period, subject, teacherID)
	return "", err
}

// ---------- cover (substitute) planning ----------

// LessonsOnDays: how many classes a teacher has on these dates
func LessonsOnDays(teacherID int, days []time.Time) (int, error) {
	perDay := make(map[string]int)
	rows, err := DB.Query(`SELECT day, COUNT(*) FROM timetable WHERE teacher_id = $1 GROUP BY day`, teacherID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var n int
		if err := rows.Scan(&day, &n); err != nil {
			return 0, err
		}
		perDay[day] = n
	}
	total := 0
	for _, d := range days {
		total += perDay[d.Format("Mon")]
	}
	return total, rows.Err()
}

// CoverPlan lists every class the absent teacher would have taken, with the
// substitute (if given already) or the ranked suggestions.
//
// a teacher can cover only if at that date + period they are: not the absent
// teacher, not on leave too, not teaching their own class, not covering another one
func CoverPlan(leave models.Leave, days []time.Time) ([]models.CoverItem, error) {
	teachers, err := TeacherInfos()
	if err != nil {
		return nil, err
	}

	var plan []models.CoverItem
	for _, d := range days {
		date, day := d.Format("2006-01-02"), d.Format("Mon")

		lessons, err := lessonsOf(leave.TeacherID, day)
		if err != nil {
			return nil, err
		}
		if len(lessons) == 0 {
			continue
		}

		// who is busy in each period that day, and how many classes each one has
		busy := make(map[int]map[int]bool) // period -> busy teacher ids
		load := make(map[int]int)          // teacher id -> classes + covers that day
		mark := func(teacherID, period int) {
			if busy[period] == nil {
				busy[period] = make(map[int]bool)
			}
			busy[period][teacherID] = true
			load[teacherID]++
		}

		rows, err := DB.Query(`SELECT teacher_id, period_no FROM timetable WHERE day = $1 AND teacher_id IS NOT NULL`, day)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var tid, p int
			if err := rows.Scan(&tid, &p); err != nil {
				rows.Close()
				return nil, err
			}
			mark(tid, p)
		}
		rows.Close()

		assigned := make(map[int]models.CoverCandidate) // timetable id -> substitute
		rows, err = DB.Query(`SELECT x.timetable_id, x.period_no, x.substitute_teacher_id, t.name
			FROM substitutions x JOIN teachers t ON t.id = x.substitute_teacher_id
			WHERE x.date = $1`, date)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ttID, p int
			var c models.CoverCandidate
			if err := rows.Scan(&ttID, &p, &c.TeacherID, &c.Name); err != nil {
				rows.Close()
				return nil, err
			}
			assigned[ttID] = c
			mark(c.TeacherID, p)
		}
		rows.Close()

		onLeave := make(map[int]bool)
		rows, err = DB.Query(`SELECT teacher_id FROM leaves
			WHERE status = 'approved' AND teacher_id IS NOT NULL AND $1 BETWEEN start_date AND end_date`, date)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var tid int
			if err := rows.Scan(&tid); err != nil {
				rows.Close()
				return nil, err
			}
			onLeave[tid] = true
		}
		rows.Close()

		for _, l := range lessons {
			item := models.CoverItem{
				Date: date, Day: day, PeriodNo: l.PeriodNo, PeriodTime: services.PeriodTime(l.PeriodNo),
				Class: l.Class, Subject: l.Subject, TimetableID: l.ID,
			}
			if sub, ok := assigned[l.ID]; ok {
				item.SubstituteID, item.SubstituteName = sub.TeacherID, sub.Name
			} else {
				var free []services.TeacherInfo
				for _, t := range teachers {
					if t.ID != leave.TeacherID && !onLeave[t.ID] && !busy[l.PeriodNo][t.ID] {
						free = append(free, t)
					}
				}
				item.Candidates = services.RankSubstitutes(l.Subject, free, load)
			}
			plan = append(plan, item)
		}
	}
	return plan, nil
}

func lessonsOf(teacherID int, day string) ([]models.TimetableSlot, error) {
	rows, err := DB.Query(`SELECT id, class, day, period_no, subject FROM timetable
		WHERE teacher_id = $1 AND day = $2 ORDER BY period_no`, teacherID, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.TimetableSlot
	for rows.Next() {
		var s models.TimetableSlot
		if err := rows.Scan(&s.ID, &s.Class, &s.Day, &s.PeriodNo, &s.Subject); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// AssignSubstitute saves a cover. the UNIQUEs stop a class being covered twice
// or one substitute in two rooms at once
func AssignSubstitute(leaveID int, date string, timetableID, periodNo, teacherID int) error {
	_, err := DB.Exec(`INSERT INTO substitutions (leave_id, date, timetable_id, period_no, substitute_teacher_id)
		VALUES ($1, $2, $3, $4, $5)`, leaveID, date, timetableID, periodNo, teacherID)
	return err
}

func RemoveSubstitute(leaveID int, date string, timetableID int) error {
	res, err := DB.Exec(`DELETE FROM substitutions WHERE leave_id = $1 AND date = $2 AND timetable_id = $3`,
		leaveID, date, timetableID)
	return mustAffect(res, err)
}

// CoverDuties: classes a teacher must cover on a date (dashboard)
func CoverDuties(teacherID int, date string) ([]models.CoverDuty, error) {
	rows, err := DB.Query(`
		SELECT x.date::text, x.period_no, t.class, t.subject, absent.name
		FROM substitutions x
		JOIN timetable t ON t.id = x.timetable_id
		JOIN leaves l ON l.id = x.leave_id
		JOIN teachers absent ON absent.id = l.teacher_id
		WHERE x.substitute_teacher_id = $1 AND x.date = $2
		ORDER BY x.period_no`, teacherID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.CoverDuty
	for rows.Next() {
		var c models.CoverDuty
		if err := rows.Scan(&c.Date, &c.PeriodNo, &c.Class, &c.Subject, &c.AbsentName); err != nil {
			return nil, err
		}
		c.PeriodTime = services.PeriodTime(c.PeriodNo)
		list = append(list, c)
	}
	return list, rows.Err()
}
