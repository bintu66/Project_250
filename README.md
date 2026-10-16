# Web-project-250

> School Monitor & Management System  
> Web Technology Project — Built with Go, SQLite, and Tailwind CSS.

---

### Why we're building this
Almost everyone builds a basic CRUD student list that just inserts rows into a table. We wanted to build something that solves real everyday friction in schools:
1. **At-Risk Student Detection**: Alerts teachers when a student’s attendance and test scores drop below a threshold *before* finals.
2. **Conflict-Free Timetable Generator**: Simple constraint algorithm in Go to schedule periods without teacher double-booking.
3. **Smart Attendance**: Standard manual checkbox attendance + browser webcam detection & fingerprint verification.
4. **1-Click Printable Report Cards**: Browser-rendered clean layout ready to print or save as PDF.
5. **No-Login Parent Portal**: Shareable class/student link so parents can see attendance & notices without needing an account.

---

### Tech Stack (Simple, Robust & Fast)
- **Backend:** Go (`net/http` + `gorilla/mux`) — clean, modular, zero runtime overhead.
- **Database:** SQLite (`modernc.org/sqlite` or `mattn/go-sqlite3`) — zero database installation or config, runs out of a single file.
- **Frontend:** Server-Side Go HTML Templates + Tailwind CSS (via CDN) + Vanilla JS. (No npm build step, no webpack issues during demo).
- **Attendance:** Browser MediaDevices API (camera) & WebAuthn (fingerprint).

---

### How to Run

1. Clone or open the project directory:
   ```bash
   cd /home/bintu/Vs_code/Project_250
   ```

2. Initialize and download dependencies:
   ```bash
   go mod tidy
   ```

3. Run the application:
   ```bash
   go run main.go
   ```

4. Open your browser:
   ```
   http://localhost:8080
   ```

---

### Demo Logins (Auto-seeded)
- **Admin**: `admin` / `admin123`
- **Teacher**: `teacher` / `teach123`
- **Student**: `student` / `stud123`

---

### Quick Folder Map
- `main.go` — Server entry point & routing
- `db/` — Database migrations & connection
- `handlers/` — HTTP controller functions
- `services/` — Core business logic (Risk Scorer, Timetable Algorithm)
- `templates/` — HTML views (Tailwind CSS styled)
- `static/` — CSS, JavaScript, and assets

*(For detailed architectural explanations and defense Q&A for viva, see `PROJECT_CONTEXT.md`)*.
