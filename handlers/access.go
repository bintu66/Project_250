package handlers

import (
	"slices"

	"school-monitor/db"
	"school-monitor/models"
)

// what a teacher may work on comes from the class plan (Timetable page):
// the subjects they teach in a class, and classes they teach or are class teacher of.
// admin / head teacher can do everything

// classesFor gives the classes the user may take attendance for
func classesFor(u models.User) ([]string, error) {
	if u.IsAdmin() {
		return models.Classes, nil
	}
	return db.ClassesOfTeacher(u.TeacherID)
}

// subjectsFor gives the subjects of a class the user may enter marks / homework for
func subjectsFor(u models.User, class string) ([]string, error) {
	if u.IsAdmin() {
		return models.SubjectsFor(class), nil
	}
	return db.SubjectsOfTeacher(u.TeacherID, class)
}

// classesWithSubjects: classes where the user has at least one subject
func classesWithSubjects(u models.User) ([]string, error) {
	if u.IsAdmin() {
		return models.Classes, nil
	}
	var out []string
	for _, c := range models.Classes {
		subs, err := db.SubjectsOfTeacher(u.TeacherID, c)
		if err != nil {
			return nil, err
		}
		if len(subs) > 0 {
			out = append(out, c)
		}
	}
	return out, nil
}

// canTeach: may the user work on this subject of this class
func canTeach(u models.User, class, subject string) (bool, error) {
	subs, err := subjectsFor(u, class)
	return slices.Contains(subs, subject), err
}

// pick gives want if it is in the list, else the first one ("" for empty list)
func pick(list []string, want string) string {
	if slices.Contains(list, want) || len(list) == 0 {
		if len(list) == 0 {
			return ""
		}
		return want
	}
	return list[0]
}

// startClass is the class a page opens on: want if it is in the list,
// else the user's own class (class teacher), else the first class.
// there is no "all classes" view, lists are always one class
func startClass(u models.User, list []string, want string) (string, error) {
	if want == "" && u.TeacherID != 0 {
		mine, err := db.ClassTeacherOf(u.TeacherID)
		if err != nil {
			return "", err
		}
		want = mine
	}
	return pick(list, want), nil
}
