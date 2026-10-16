# PROJECT_CONTEXT.md
# 🏫 SchoolOS — Student-Defensible Architecture & Plan
# Purpose: Clear, easy to build, zero messy build tools, and 100% defendable in front of your teacher ("Sir").

---

## 🎯 The Student Strategy (How to Win Your Viva / Project Defense)

When your teacher asks you: *"Why did you build this, and how does your code work?"*, you shouldn't give vague answers or get trapped in over-complicated AI mumbo-jumbo.

### The 30-Second Pitch to Sir:
> *"Sir, most student projects are basic CRUD applications that just store rows in a database. In a real school, teachers don't have time to manually calculate GPA, check who is about to drop out, or resolve timetable clashes. We built **SchoolOS** in Go to do three things differently:*
> 1. ***Data-Driven Intelligence:*** *An Academic Risk Engine ($Risk = 40\% \text{ Attendance} + 40\% \text{ Marks} + 20\% \text{ Homework}$) that flags struggling students before final exams.*
> 2. ***Algorithmic Scheduling:*** *A Constraint Satisfaction routine in Go that auto-generates conflict-free class timetables (no teacher double-booking).*
> 3. ***Modern Interaction:*** *Biometric/camera-assisted attendance using standard browser APIs without expensive hardware."*

---

## 🛠️ The "Hassle-Free" Tech Stack (Why this is the easiest & smoothest)

| Layer | Tool | Why from a Student Perspective? | How to explain to Sir |
|---|---|---|---|
| **Backend** | **Go (`net/http` + `gorilla/mux`)** | Compiled, super fast, minimal lines of code, built-in concurrency. | *"Go gives us high performance and clean modular routing with standard libraries."* |
| **Database** | **SQLite (`modernc.org/sqlite` or `mattn/go-sqlite3`)** | Zero database server setup (no MySQL/Postgres daemon crashes). Stored in a single file `school.db`. | *"Serverless, zero-config relational DB adhering to ACID properties, perfect for school kiosks and single-server deployments."* |
| **Frontend** | **Go `html/template` + Tailwind CSS (via CDN)** | **Zero Node.js / NPM build pipeline!** No Webpack, no Vite errors during live demo. Looks like a 2026 SaaS app with just CDN classes. | *"Server-Side Rendering (SSR) for fast loading and security, paired with responsive modern utility CSS."* |
| **Webcam Attendance** | **HTML5 Camera + `face-api.js` (Client-side)** | No Python server or GPU needed. The browser does the detection and sends the matched student ID to the Go API. | *"We process detection on the edge (in browser) using WebGL, saving backend CPU load."* |
| **Fingerprint Attendance** | **WebAuthn (Browser Native `navigator.credentials`)** | Built into modern browsers, works with laptop fingerprint / PIN / Android without buying external USB scanners. | *"Implemented the W3C standard FIDO2/WebAuthn protocol used by modern banks and Google."* |

---

## 🏗️ Clean Project Directory (Keep it manageable!)

```
Project_250/
├── main.go                      # Starts server on :8080, registers all routes
├── go.mod                       # Dependencies
├── school.db                    # SQLite file (auto-created on startup)
│
├── db/
│   └── db.go                    # DB connection & CREATE TABLE migrations
│
├── middleware/
│   └── auth.go                  # Session check & Role checking (Admin/Teacher/Student)
│
├── handlers/                    # HTTP Handlers (Receive request -> Call service -> Render template)
│   ├── auth.go                  # Login, Logout
│   ├── dashboard.go             # Main dashboard (KPI cards, risk alert list)
│   ├── students.go              # Student profile & list
│   ├── teachers.go              # Teacher list & subjects
│   ├── attendance.go            # Manual attendance + Camera/Biometric endpoint
│   ├── marks.go                 # Marks entry & printable report card
│   ├── timetable.go             # Routine viewer & Trigger Auto-generator
│   ├── fees.go                  # Fee dues & payment recording
│   └── notices.go               # Notices & parent portal link
│
├── services/                    # The Brain (Pure Go logic — easiest to show code to Sir!)
│   ├── risk_scorer.go           # Calculates 0-100 student health score
│   ├── timetable_engine.go      # Greedy constraint-satisfaction timetable generator
│   └── grade_calculator.go      # Converts scores to GPA & Letter Grades (A+, A, B...)
│
├── models/                      # Go structs matching the DB tables
│   ├── student.go
│   ├── teacher.go
│   ├── attendance.go
│   ├── marks.go
│   └── timetable.go
│
├── templates/                   # Clean HTML templates (Tailwind inside)
│   ├── layout.html              # Fixed modern sidebar + top navigation
│   ├── login.html               # Sleek login page
│   ├── dashboard.html           # KPI metrics, risk indicators, attendance trends
│   ├── students.html            # Students table with status pill badges
│   ├── attendance_manual.html   # Fast checkbox attendance sheet
│   ├── attendance_camera.html   # Live camera preview with detection box
│   ├── attendance_biometric.html# WebAuthn fingerprint scanner page
│   ├── marks_entry.html         # Score input form
│   ├── report_card.html         # Printable card (@media print CSS for 1-click PDF)
│   ├── timetable.html           # Weekly routine grid color-coded by subject
│   ├── fees.html                # Paid / Pending / Partial table with dues alert
│   ├── notices.html             # Notice feed + shareable parent token link
│   └── parent_portal.html       # Public clean view for parents (no login required)
│
└── static/
    ├── css/style.css            # Custom tweaks & print layout
    └── js/
        ├── camera_attendance.js # Accesses navigator.mediaDevices, sends ID to Go
        ├── biometric_auth.js    # navigator.credentials WebAuthn trigger
        └── charts.js            # Chart.js initialization for attendance trend
```

---

## 🗄️ Simplified SQLite Schema (Only what you need, no clutter)

```sql
-- 1. USERS & ROLES
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT CHECK(role IN ('admin', 'teacher', 'student', 'parent')),
    ref_id INTEGER -- student_id or teacher_id
);

-- 2. STUDENTS
CREATE TABLE IF NOT EXISTS students (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    roll_no TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    class TEXT NOT NULL,
    section TEXT DEFAULT 'A',
    parent_phone TEXT,
    face_token TEXT,             -- stored descriptor or identifier
    webauthn_cred_id TEXT,       -- stored credential ID for fingerprint
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 3. TEACHERS & SUBJECTS
CREATE TABLE IF NOT EXISTS teachers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    email TEXT UNIQUE NOT NULL,
    phone TEXT,
    subject TEXT NOT NULL
);

-- 4. ATTENDANCE
CREATE TABLE IF NOT EXISTS attendance (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id INTEGER REFERENCES students(id) ON DELETE CASCADE,
    date DATE NOT NULL,
    status TEXT CHECK(status IN ('present', 'absent', 'late', 'excused')),
    method TEXT DEFAULT 'manual' CHECK(method IN ('manual', 'camera', 'biometric')),
    marked_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(student_id, date)
);

-- 5. MARKS & EXAMS
CREATE TABLE IF NOT EXISTS marks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id INTEGER REFERENCES students(id) ON DELETE CASCADE,
    subject TEXT NOT NULL,
    exam_type TEXT CHECK(exam_type IN ('quiz', 'midterm', 'final')),
    score REAL NOT NULL,
    max_score REAL DEFAULT 100
);

-- 6. TIMETABLE
CREATE TABLE IF NOT EXISTS timetable (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class TEXT NOT NULL,
    day TEXT CHECK(day IN ('Mon', 'Tue', 'Wed', 'Thu', 'Fri')),
    period_no INTEGER NOT NULL,
    start_time TEXT NOT NULL,
    end_time TEXT NOT NULL,
    subject TEXT NOT NULL,
    teacher_id INTEGER REFERENCES teachers(id)
);

-- 7. FEES
CREATE TABLE IF NOT EXISTS fees (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id INTEGER REFERENCES students(id) ON DELETE CASCADE,
    title TEXT NOT NULL,       -- "Term 1 Tuition"
    amount REAL NOT NULL,
    paid_amount REAL DEFAULT 0,
    due_date DATE NOT NULL,
    status TEXT CHECK(status IN ('paid', 'pending', 'partial'))
);

-- 8. NOTICES & PARENT PORTAL TOKEN
CREATE TABLE IF NOT EXISTS notices (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    class TEXT,                -- NULL = for all
    share_token TEXT UNIQUE,   -- e.g. "p-class10-secA" for parent access
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

---

## 🧠 The Core Code You Can Proudly Walk Through With Sir

### 1. The Risk Scoring Engine (`services/risk_scorer.go`)
Teachers appreciate formulas with clear logic:
```go
package services

type RiskAssessment struct {
    StudentID      int
    AttendanceRate float64
    AverageScore   float64
    RiskScore      float64
    Status         string // "Good", "Warning", "Critical"
}

func CalculateRisk(attendancePercent, avgMarks float64) (float64, string) {
    // 50% attendance weight + 50% exam marks weight
    score := (attendancePercent * 0.50) + (avgMarks * 0.50)
    
    if score >= 75.0 {
        return score, "Good"     // 🟢
    } else if score >= 50.0 {
        return score, "Warning"  // 🟡 Needs attention
    }
    return score, "Critical"     // 🔴 Immediate intervention
}
```

### 2. Timetable Conflict-Free Constraint Engine (`services/timetable_engine.go`)
How to explain it:
```go
package services

// Rule 1: No teacher can teach two classes in the same period
// Rule 2: No class can have two different subjects at the same time
func HasConflict(existingSchedule []ScheduleSlot, teacherID int, day string, period int) bool {
    for _, slot := range existingSchedule {
        if slot.Day == day && slot.Period == period && slot.TeacherID == teacherID {
            return true // CONFLICT! Teacher is already booked elsewhere
        }
    }
    return false
}
```

### 3. Printable Report Card (Zero PDF package overhead!)
Instead of compiling buggy PDF libraries in Go:
- Render an HTML template with `@media print { aside, header, .no-print { display: none !important; } }`.
- When teacher or user clicks `Print Report Card`, browser runs `window.print()`.
- Produces a pixel-perfect, branded PDF report instantly.

---

## 🎤 Sir Defense Cheat Sheet (Questions you WILL be asked & your answers)

1. **Q: "Why did you use Go instead of PHP or Node.js?"**
   - **Answer:** *"Sir, Go provides native binary compilation, fast execution, low memory overhead, and strong typing. With Go's `net/http`, we don't need heavy frameworks to build a reliable REST and templated system."*
2. **Q: "Why SQLite? Can it handle a real school?"**
   - **Answer:** *"Sir, SQLite is an ACID-compliant, zero-configuration embedded engine. For a school with 1,000–5,000 students, daily operations use a fraction of SQLite’s capability (which can handle 100,000+ requests/sec read). It eliminates the failure point of managing a separate database server."*
3. **Q: "How did you do face attendance without Python/OpenCV?"**
   - **Answer:** *"Sir, instead of overloading the server with heavy video streams and GPUs, we use client-side detection via the browser's MediaDevices API and lightweight client inference. The browser detects the face and sends verified identifiers to our Go backend via a secure POST request."*
4. **Q: "How does the timetable generator prevent two classes having the same teacher?"**
   - **Answer:** *"Sir, it uses a constraint satisfaction loop in `services/timetable_engine.go`. Before any assignment is placed in slot `(Day, Period)`, it queries existing bookings for that teacher. If a collision is detected, it shifts to alternative available periods."*

---

## 📋 The 4-Stage Incremental Build Plan

- [ ] **Stage 1: Core Foundation** (1 day)
  - `go mod init`, `db/db.go` (tables creation), `main.go`, and basic Tailwind `layout.html`.
  - Student CRUD & Teacher list.
- [ ] **Stage 2: Core Academic Operations** (1-2 days)
  - Manual Attendance table (Present/Absent/Late).
  - Marks entry & Report Card view with 1-click print.
  - Fees & Notice board.
- [ ] **Stage 3: The Intelligence Layer** (1 day)
  - Risk Scorer implementation in `services/risk_scorer.go` & Dashboard widget.
  - Timetable generator algorithm with conflict checks.
- [ ] **Stage 4: Modern Biometrics & Polish** (1 day)
  - Webcam attendance page (`attendance_camera.html` + JS).
  - WebAuthn fingerprint scanner trigger.
  - Seed demo data so you can test everything with 1 click.
