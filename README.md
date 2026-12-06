# Classtrail

A school management web app for one school (class 1 to 10), made for our
Web Technology course project. Written in Go with PostgreSQL. The pages are
plain HTML templates, CSS and a little JavaScript, no frontend framework.

Made by **NAME:Bintu Mondal**
        **REG:2023331095** &
,       **NAME:SHAYON KUMAR BHOWMICK**
        **REG:2022331077**

## Why we made this

In a normal school here, attendance is on paper, marks are in Excel and fees
are in a register book. Nothing is connected, so nobody notices a student is
falling behind until the exam result comes out. When a teacher is absent,
finding someone to take their class is done by asking around in the staff room.

Classtrail keeps all of this in one place. It also points out students who need
help on their own profile, for example "Attendance is 62% (needs 75%)" or
"Failing Mathematics (31%)".

## Who uses it

| Role | What they can do |
|---|---|
| Head teacher (admin) | everything: students, teachers, fees, notices, routine, approves all leave, plans cover classes, resets passwords |
| Teacher | attendance, marks and homework, **only for the classes and subjects they teach** |
| Class teacher | a teacher with one class, also answers "mark me present" requests from that class |
| Student | own dashboard, report card, homework, routine, fees, leave, checks in with face or fingerprint |
| Parent | no login, opens a notice from a link the school shares |

The server checks every rule, so hiding a button is not the only protection.
For example, a teacher who doesn't teach Bangla gets refused even if they send
the form by hand.

## Main parts

- **Attendance** - class register with "Rest are present". Students can also
  check in themselves (face or fingerprint) in the morning, or ask the class
  teacher if they couldn't.
- **Routine generator** - the head teacher sets who teaches each subject and how
  many periods a week. The app fills the whole week without putting a teacher
  in two classes at once, then any period can be changed by hand.
- **Leave and cover** - when a teacher's leave is approved, the app lists the
  classes they miss and suggests who is free (same subject first, then
  whoever has fewer classes that day).
- **Marks and report cards** - class test, half-yearly and final, GPA grading,
  printable report card.
- **Student flags** - low attendance, sudden drop, absent days in a row,
  failing subjects, missed homework. Written in plain words instead of a
  "risk score".
- Homework, fees (part payment allowed), notices, forgot-password requests,
  dark mode, works on phone too.

## Tech used and why

| What | Why |
|---|---|
| Go (standard `net/http` + `gorilla/mux`) | fast, one binary, route groups with middleware are easy in mux |
| PostgreSQL (`pgx` driver) | the database itself checks rules (`CHECK`, `UNIQUE`), and it works the same in Docker and online (Neon) |
| `html/template` | escapes everything, so no XSS |
| bcrypt + JWT in an HttpOnly cookie | passwords are never saved in plain text, JS can't read the login cookie |
| plain CSS (~400 lines) with CSS variables | light and dark mode are just two sets of variables |
| simple colors | light background, one blue for buttons and links, red only for absent / fail |
| IBM Plex Sans + Plex Mono (open font, saved in the project) | digits are clear for rolls, marks and fees, and it works without internet in the classroom |
| Canvas for the attendance chart | no chart library needed for one bar chart |
| WebAuthn | the same thing phones use for "sign in with fingerprint" |
| Docker Compose | `docker compose up` starts the app and the database together |

## Folder structure

```
app/          routes, which URL needs which role
handlers/     one file per page group, reads the form and shows the page
middleware/   login check (JWT), login lock, rate limit, security headers
db/           all SQL queries + migrations/ (tables)
services/     school rules with no SQL: grades, flags, routine maker
models/       plain structs, class and subject lists
config/       reads settings from .env
web/          templates/ (HTML), static/ (CSS, JS, fonts)
api/          entry point for Vercel
```

A request goes `routes -> middleware -> handler -> db / services -> template`.
So if the pass mark changes, only `services/grades.go` changes.

## Run it

You need Docker. In the project folder:

```bash
docker compose up --build
```

Open <http://localhost:8080>. The first run makes the tables and fills demo
data (20 teachers, 144 students).

If 8080 or 5432 is already used:

```bash
APP_PORT=8081 DB_PORT=55432 docker compose up --build
```

`Ctrl+C` stops it. `docker compose down -v` also deletes the database.

Without Docker: start Postgres yourself, copy `.env.example` to `.env`, set
`DATABASE_URL`, then `go run .`

## Demo logins

| Role | User ID | Password |
|---|---|---|
| Head teacher | `head` | `head123` |
| Office admin | `admin` | `admin123` |
| Teacher (class teacher of 10) | `kamal` | `teacher123` |
| Student (no problems) | `s1001` | `student123` |
| Student (has flags) | `s1004` | `student123` |

Every teacher logs in with their first name, every student with their ID.
The login page also has a "Demo sign in" list to log in with one click.
Settings > *Reset demo data* puts everything back after a demo.

These are only for the demo. Set `DEMO_MODE=false` for real use.

## Tests

```bash
go test ./...
go vet ./...
```

The rules (grades, flags, routine maker, cover ranking) have unit tests.
The full tests send real requests to the app and need a separate test
database:

```bash
docker compose up -d db
TEST_DATABASE_URL="postgres://school:school@localhost:5432/school_test?sslmode=disable" go test ./...
```

Careful: these tests clear `school_test` every time.

## Online

It also runs on Vercel (`api/index.go`) with a Neon Postgres database. Set
`DATABASE_URL`, `JWT_SECRET`, `ADMIN_PASSWORD`, `DEMO_MODE` and
`DB_MAX_CONNS=2` in Vercel's settings.

## Things that were hard

- **Routine maker.** Filling periods in order packs one subject into the first
  two days. So each period takes the subject that is most "behind" (periods
  left / days left), and if nothing fits it tries swapping with a period
  already placed.
- **Teacher in two rooms.** We check it in Go, and the database has
  `UNIQUE (teacher_id, day, period_no)` too, so even a bug can't save a clash.
- **Logging out everywhere after a password change.** The JWT carries a version
  number. Changing the password raises it in the database, so old tokens stop
  working at once.
- **Attendance never gets worse.** If a student checks in late after the
  teacher already marked them present, it must not change to late. The
  check-in only writes to an empty or absent day.

