# SchoolOS 🏫

> A school management system built with Go — Web Technology project

---

## What is this?

A full-stack school management web app. Built as a university project
but designed to actually solve real problems schools face.

Not just another student CRUD app.

---

## Stack

- **Backend** — Go (`net/http` + `gorilla/mux`)
- **Database** — SQLite
- **Frontend** — Go HTML templates + Tailwind CSS + Vanilla JS
- **Auth** — Session-based + bcrypt

---

## Features

- Multi-role login (Admin / Teacher / Student / Parent / Accountant)
- Student & Teacher management
- Attendance — manual, face recognition, fingerprint (WebAuthn)
- Marks entry + auto grade computation
- Printable report cards
- Academic risk indicator (flags struggling students early)
- Auto timetable generator with conflict detection
- Fee management + dues tracking
- Homework / Assignment tracker
- Notice board + parent shareable links (no login needed)
- Leave management for students and teachers
- Absence alert engine

---

## Run locally

```bash
# clone the repo
git clone <repo-url>
cd school-monitor

# install dependencies
go mod tidy

# run
go run main.go

# open browser
# http://localhost:8080
```

Default credentials (seeded on first run):
```
admin   / admin123
teacher / teach123
student / stud123
```

---

## Project structure

```
school-monitor/
├── main.go
├── db/           — database connection + migrations
├── handlers/     — HTTP route handlers
├── services/     — business logic
├── models/       — data structs
├── middleware/   — auth, logging
├── templates/    — HTML templates
└── static/       — CSS, JS, images
```

See `PROJECT_CONTEXT.md` for the full detailed breakdown.

---

## Notes to self

- Don't use Bootstrap — use Tailwind
- Keep business logic in services/, not handlers/
- face-api.js model weights go in static/models/
- Report cards use browser print CSS — no PDF library needed
- Run migrations automatically on startup via `db.RunMigrations()`

---

*Web Technology Project — Fall 2024*
