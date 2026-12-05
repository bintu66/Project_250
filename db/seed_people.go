package db

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
)

// demo people. everything here is made up, but looks like a normal
// school in Mirpur, Dhaka

type demoTeacher struct {
	name, username, subject, designation string
}

// teacher id = position in this list (1, 2, 3...). Kamal is 1, tests use it
var demoTeachers = []demoTeacher{
	{"Kamal Hossain", "kamal", "Mathematics", "Senior Teacher"},
	{"Md. Abdur Rahim", "head", "English", "Head Teacher"},
	{"Shirin Akter", "shirin", "Bangla", "Senior Teacher"},
	{"Arif Chowdhury", "arif", "Mathematics", "Assistant Teacher"},
	{"Mahmuda Khatun", "mahmuda", "Bangla", "Assistant Teacher"},
	{"Rezaul Karim", "rezaul", "English", "Assistant Head Teacher"},
	{"Farzana Yasmin", "farzana", "English", "Assistant Teacher"},
	{"Tania Rahman", "tania", "Science", "Assistant Teacher"},
	{"Habibur Rahman", "habibur", "Social Science", "Senior Teacher"},
	{"Abdul Malek", "malek", "Religion", "Senior Teacher"},
	{"Nusrat Jahan", "nusrat", "ICT", "Assistant Teacher"},
	{"Sabbir Ahmed", "sabbir", "Physics", "Assistant Teacher"},
	{"Rumana Parvin", "rumana", "Chemistry", "Assistant Teacher"},
	{"Jahid Hasan", "jahid", "Biology", "Assistant Teacher"},
	{"Mizanur Rahman", "mizanur", "Mathematics", "Assistant Teacher"},
	{"Sharmin Sultana", "sharmin", "English", "Assistant Teacher"},
	{"Anwar Hossain", "anwar", "Bangla", "Assistant Teacher"},
	{"Rokeya Begum", "rokeya", "Science", "Assistant Teacher"},
	{"Dipankar Saha", "dipankar", "Social Science", "Assistant Teacher"},
	{"Fatema Khanam", "fatema", "Religion", "Assistant Teacher"},
}

const kamal, headTeacher = 1, 2

type demoStudent struct {
	name, class, gender, guardian, phone, address, birth, blood string
	roll                                                        int
}

// class 10 starts with these on purpose (ids 1-7 and 15), the rest is made up.
// Ayesha good, Tariq pending leave, Nadia had leave, Rafiq flagged badly,
// Sadia low attendance, Farhan absent last 2 days, Jamal missed homework,
// Lamia (last of class 10) joined this week and has no data
var featured = []struct{ name, gender string }{
	{"Ayesha Rahman", "Female"}, {"Tariq Mahmud", "Male"}, {"Nadia Islam", "Female"},
	{"Rafiq Hasan", "Male"}, {"Sadia Chowdhury", "Female"}, {"Farhan Ahmed", "Male"},
	{"Jamal Uddin", "Male"},
}

const (
	ayesha, tariq, nadia, rafiq, sadia, farhan, jamal = 1, 2, 3, 4, 5, 6, 7
	lamia                                             = 15
	class10Size                                       = 15
)

var (
	boyNames = []string{"Sakib", "Tanvir", "Rakib", "Imran", "Shahriar", "Mahin", "Nayeem", "Fahim", "Rifat",
		"Siam", "Tamim", "Ashik", "Junayed", "Mehedi", "Rayhan", "Sajid", "Tahsin", "Zubair", "Ridwan", "Nabil",
		"Ayan", "Zarif", "Abir", "Hasib", "Mushfiq", "Arham", "Yasin", "Shihab"}
	girlNames = []string{"Nusrat", "Sumaiya", "Mim", "Raisa", "Fariha", "Tasnim", "Anika", "Nafisa", "Samira",
		"Mehjabin", "Sara", "Jannat", "Tanjila", "Ishrat", "Maliha", "Nowshin", "Tahmina", "Rumaisa", "Fatiha",
		"Nabila", "Tasfia", "Sanjida", "Rubaiya", "Mahira", "Labiba", "Afia", "Zarin"}
	surnames = []string{"Rahman", "Hossain", "Islam", "Ahmed", "Chowdhury", "Khan", "Karim", "Uddin", "Hasan",
		"Talukder", "Bhuiyan", "Sikder", "Mollah", "Haque", "Kabir", "Alam", "Mahmud", "Siddique"}
	fatherNames = []string{"Abdul Karim", "Nurul Islam", "Shafiqul Islam", "Jahangir Alam", "Golam Mostafa",
		"Abul Kalam", "Rafiqul Islam", "Delwar Hossain", "Harun Or Rashid", "Anisur Rahman", "Mizanur Rahman",
		"Kamrul Hasan", "Omar Faruk", "Selim Reza", "Alamgir Kabir", "Monirul Haque", "Shahidul Alam"}

	// hindu families: names and surnames go together
	hinduBoys    = []string{"Arnob", "Rohan", "Ishan", "Shuvo", "Dipto", "Anik"}
	hinduGirls   = []string{"Priya", "Orpa", "Ananya", "Puja", "Tanushree"}
	hinduSurname = []string{"Das", "Saha", "Roy", "Paul", "Sarker", "Barua"}
	hinduFathers = []string{"Shyamal", "Prodip", "Gopal", "Ratan", "Bimal", "Subrata"}

	areas = []string{"Mirpur 10", "Mirpur 2", "Mirpur 11", "Pallabi", "Kafrul", "Shewrapara", "Kazipara",
		"Agargaon", "Shyamoli", "Mohammadpur", "Rupnagar", "Ibrahimpur"}
	phonePrefix = []string{"017", "018", "019", "015", "016", "013"}
)

// makeStudents gives all demo students, class 10 first (ids follow this order)
func makeStudents(rng *rand.Rand, thisYear int) []demoStudent {
	sizes := map[string]int{"10": class10Size, "9": 14, "8": 16, "7": 15, "6": 16, "5": 14, "4": 15, "3": 13, "2": 14, "1": 12}
	usedNames := map[string]bool{}
	var out []demoStudent
	for c := 10; c >= 1; c-- {
		class := fmt.Sprint(c)
		for roll := 1; roll <= sizes[class]; roll++ {
			var name, gender, father, surname string
			fixed := class == "10" && (roll <= len(featured) || roll == lamia)
			hindu := rng.IntN(9) == 0 && !fixed
			switch {
			case class == "10" && roll <= len(featured):
				name, gender = featured[roll-1].name, featured[roll-1].gender
				surname = name[strings.LastIndex(name, " ")+1:]
			case class == "10" && roll == lamia:
				name, gender, surname = "Lamia Haque", "Female", "Haque"
			}
			for name == "" || (usedNames[name] && roll != lamia) {
				gender = "Male"
				if rng.IntN(2) == 0 {
					gender = "Female"
				}
				first := pickOne(rng, boyNames)
				surname = pickOne(rng, surnames)
				if hindu {
					first, surname = pickOne(rng, hinduBoys), pickOne(rng, hinduSurname)
				}
				if gender == "Female" {
					first = pickOne(rng, girlNames)
					if hindu {
						first = pickOne(rng, hinduGirls)
					}
				}
				name = first + " " + surname
			}
			usedNames[name] = true

			// girls often have Akter / Khatun as surname, then the father has his own
			if !hindu && gender == "Female" && rng.IntN(4) == 0 && !fixed {
				name = name[:strings.Index(name, " ")] + " " + pickOne(rng, []string{"Akter", "Khatun", "Jahan"})
			}
			if hindu {
				father = pickOne(rng, hinduFathers) + " " + surname
			} else {
				father = "Md. " + pickOne(rng, fatherNames)
				if !strings.HasSuffix(father, surname) && rng.IntN(2) == 0 {
					father = "Md. " + strings.Fields(pickOne(rng, fatherNames))[0] + " " + surname
				}
			}

			// age of class N is about N + 5
			born := fmt.Sprintf("%d-%02d-%02d", thisYear-c-6+rng.IntN(2), 1+rng.IntN(12), 1+rng.IntN(28))
			out = append(out, demoStudent{
				name: name, class: class, roll: roll, gender: gender, guardian: father,
				phone:   fmt.Sprintf("%s%02d-%06d", pickOne(rng, phonePrefix), 10+rng.IntN(90), rng.IntN(1000000)),
				address: fmt.Sprintf("House %d, Road %d, %s, Dhaka", 1+rng.IntN(120), 1+rng.IntN(20), pickOne(rng, areas)),
				birth:   born,
				blood:   bloodGroup(rng),
			})
		}
	}
	return out
}

func pickOne(rng *rand.Rand, list []string) string { return list[rng.IntN(len(list))] }

// bloodGroup: about how common they are in bangladesh
func bloodGroup(rng *rand.Rand) string {
	n := rng.IntN(100)
	switch {
	case n < 31:
		return "B+"
	case n < 61:
		return "O+"
	case n < 84:
		return "A+"
	case n < 92:
		return "AB+"
	case n < 95:
		return "B-"
	case n < 98:
		return "O-"
	}
	return "A-"
}

// planTeachers decides who teaches what in every class, like the head teacher would:
// a teacher of that subject with the least periods so far. classes 6-8 science goes to
// the physics / chemistry / biology teachers too. the head teacher only takes class 10 english,
// senior teachers only class 6-10
func planTeachers(classes []string, subjectsFor func(string) []string, periodsOf func(class, subject string) int) map[string]map[string]int {
	load := map[int]int{}
	out := map[string]map[string]int{}
	for i := len(classes) - 1; i >= 0; i-- {
		class := classes[i]
		out[class] = map[string]int{}
		for _, subj := range subjectsFor(class) {
			best := 0
			for id := 1; id <= len(demoTeachers); id++ {
				t := demoTeachers[id-1]
				ok := t.subject == subj
				if subj == "Science" && (class == "6" || class == "7" || class == "8") {
					ok = t.subject == "Physics" || t.subject == "Chemistry" || t.subject == "Biology"
				}
				if id == headTeacher {
					ok = class == "10" && subj == "English"
				}
				if c, _ := strconv.Atoi(class); c <= 5 && t.designation != "Assistant Teacher" {
					ok = false // senior teachers take the big classes
				}
				if ok && (best == 0 || load[id] < load[best]) {
					best = id
				}
			}
			if best != 0 {
				out[class][subj] = best
				load[best] += periodsOf(class, subj)
			}
		}
	}
	return out
}
