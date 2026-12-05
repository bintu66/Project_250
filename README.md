# SchoolOS

SchoolOS is a school management web app built in Go for our Web Technology
course. It supports one school with classes 1–10 and uses PostgreSQL.

## Run locally

You need Docker with Compose. From the project folder, run:

```bash
docker compose up --build
```

Then open <http://localhost:8080>. The first run creates the database tables
and loads demo data. The login page shows the demo accounts.

If ports 8080 or 5432 are already in use:

```bash
APP_PORT=8081 DB_PORT=55432 docker compose up --build
```

Stop with `Ctrl+C`. To also remove the database volume and its data, run
`docker compose down -v`.

## Demo accounts

| Role | User ID | Password |
|---|---|---|
| Head teacher | `head` | `head123` |
| Office admin | `admin` | `admin123` |
| Teacher | `kamal` | `teacher123` |
| Student | `s1001` | `student123` |

These accounts are for trying the demo, not for a real deployment.

## Main features

- Separate access for administrators, teachers, and students.
- Student records, profiles, attendance summaries, and flags.
- Attendance by register, student check-in, or a request to the class teacher.
- Homework, marks, and printable report cards.
- Timetable generation with teacher-clash checks.
- Leave approvals, fee tracking, and notices for students and parents.

Face matching is a demo, not real face recognition. Fingerprint check-in uses
the browser's WebAuthn API.

## Configuration

Copy `.env.example` to `.env` and set the values you need. At minimum, use a
strong `JWT_SECRET` and `ADMIN_PASSWORD` for a real deployment. Keep `.env`
private; do not commit it.

The demo runs with `DEMO_MODE=true`. Set it to `false` for real use so demo
accounts and data are not created.

## Tests

Run the unit tests and checks with:

```bash
go test ./...
gofmt -l .
go vet ./...
```

The full tests need a separate PostgreSQL test database:

```bash
docker compose up -d db
TEST_DATABASE_URL="postgres://school:school@localhost:5432/school_test?sslmode=disable" go test ./...
```

The full test suite clears `school_test` each time. Do not point
`TEST_DATABASE_URL` at a database containing data you need.

## Deploy

The app can run on Vercel with a PostgreSQL database such as Neon. Set
`DATABASE_URL`, `JWT_SECRET`, `ADMIN_PASSWORD`, `DEMO_MODE`, and
`DB_MAX_CONNS=2` in Vercel's environment settings, then deploy the repository.

## Current limitations

- Face attendance is only a demo.
- The app supports one school and does not keep records across school years.
