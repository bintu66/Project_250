# School Monitor

A small school management application built for a web technology course.
It uses Go for the server, SQLite for storage, and server-rendered HTML
templates for the interface.

## Features

- Student and teacher records
- Manual attendance by class and date
- Marks and printable report cards
- Homework assignments and submissions
- Fee records and payment status
- Weekly timetable generation
- Notices with a public parent view

## Running the project

1. Clone or open the project directory:
   ```bash
   cd /home/bintu/Vs_code/Project_250
   ```

2. Download the dependencies:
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

## Demo login

The application creates an administrator account on the first run:

- **Admin**: `admin` / `admin123`

---

## Folder structure
- `main.go` — Server entry point & routing
- `db/` — Database migrations & connection
- `handlers/` — HTTP controller functions
- `services/` — Risk scoring and timetable logic
- `templates/` — HTML views
- `static/` — CSS and JavaScript files
