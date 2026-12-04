# How SchoolOS works

This guide explains how the app is designed and why. Read it with the code
open. Each section names the files it describes.

## 1. Following one request

Example: a teacher saves today's attendance (`POST /attendance/save`).

1. **main.go** starts an `http.Server` with timeouts. On Vercel,
   **api/index.go** serves the same handler instead.
2. **middleware/security.go** runs on every request:
   - `SecurityHeaders` adds the browser protection headers.
   - `CrossOriginProtection` rejects a POST that the browser says came from
     another website (CSRF).
3. **app/routes.go** matches the URL. The route sits in the `staff` group,
   so it is wrapped in `RequireLogin` and `RequireRole("admin", "teacher")`.
4. **middleware/auth.go** `RequireLogin`:
   - reads the `session` cookie and checks the JWT;
   - loads the user from the database and compares the token version;
   - stores the user in the request context.
5. **handlers/attendance.go** `AttendanceSave`:
   - reads the form;
   - checks every status and refuses future dates;
   - only then calls the database.
6. **db/attendance.go** `SaveAttendance` writes all rows in one
   **transaction** with `INSERT ... ON CONFLICT DO UPDATE`. Either the whole
   class is saved, or nothing is.
7. The handler redirects with `?msg=Attendance saved`. The layout template
   shows it as a green alert.

**Why split into layers?** Each layer has one job:

- handlers handle HTTP;
- `db` holds SQL only;
- `services` holds rules with no HTTP and no SQL, which is why they are easy
  to unit test;
- `models` holds plain data.

To change the grading scale you edit one table in `services/grades.go`.

## 2. Database (PostgreSQL)

- **Schema:** `db/migrations/001_init.sql`. It is embedded in the binary and
  run at start-up. The `schema_migrations` table records which files already
  ran, so restarting never runs them twice.
- **Why Postgres and not SQLite?** Vercel functions have no permanent disk,
  so a SQLite file would vanish. Postgres runs the same in Docker and on Neon
  (free), so there is one code path everywhere.
- **The database protects the data itself**, even if a handler has a bug:
  - `UNIQUE(student_id, date)`: one attendance row per student per day;
  - `CHECK (score <= max_score)` on marks;
  - `CHECK (paid >= 0 AND paid <= amount)` on fees, so overpaying fails;
  - `UNIQUE(teacher_id, day, period_no)` in the timetable: a teacher can't be
    in two classes at once;
  - `users.role` must be admin, teacher or student, and a student account
    must be linked to a student row.
- **Not stored, but calculated:** fee status (paid, partial, pending) comes
  from the amounts, and homework "pending" means there is no submission row.
  Stored copies could disagree with the real numbers.
- **SQL injection:** every query uses `$1, $2` parameters, never string
  concatenation. Search escapes `%` and `_` before `ILIKE`.

## 3. Login and JWT

Files: `handlers/auth.go`, `middleware/jwt.go`, `middleware/auth.go`.

**Login** (`LoginPost`):

1. If the username is locked (`LoginLimiter`), answer 429.
2. Load the user's bcrypt hash and compare it with
   `bcrypt.CompareHashAndPassword`. If the user does not exist, compare
   against a dummy hash anyway. Both cases then take the same time and show
   the same message, so an attacker can't find out which usernames exist.
3. On success, create a token and set it as a cookie:
   - `HttpOnly`, so JavaScript can't read it (XSS can't steal it);
   - `SameSite=Lax`;
   - `Secure` on HTTPS.

**The token** has three parts: `header.payload.signature`.

```
payload   = {"sub":7,"role":"teacher","ver":1,"iat":...,"exp":...}
signature = HMAC-SHA256(header + "." + payload, JWT_SECRET)
```

Anyone can *read* the payload, which is only base64. Nobody can *change* it
without the secret, because the signature would no longer match. Checking a
token (`ParseToken`):

1. The header must be exactly `{"alg":"HS256","typ":"JWT"}`. This blocks the
   well-known `"alg":"none"` attack.
2. Recompute the signature and compare it with `hmac.Equal`, which takes
   constant time.
3. If `exp` is in the past, return `ErrTokenExpired`. The user is sent to
   "Your session expired".

**Why also check the database on each request?** A JWT stays valid until it
expires, even if the account is deleted. So `RequireLogin` reloads the user
and compares the token's `ver` with `users.token_version`. Changing a
password increases `token_version`, which signs out every old session at
once. The role is also taken from the database, not from the token.

**Why write the JWT by hand instead of using a library?** It is about 60 lines
of standard library code. Every line can be explained, and it supports only
the one algorithm we use.

## 4. Roles

All of them are in `app/routes.go`, in one place:

| Group      | Who                   | Examples                                       |
|------------|-----------------------|------------------------------------------------|
| public     | anyone                | login, parent notice link, `/healthz`          |
| `signedIn` | any logged-in user    | dashboard, timetable, homework, report card    |
| `student`  | student               | submit homework                                |
| `staff`    | admin, teacher        | attendance, marks, grading, reviewing leaves   |
| `admin`    | admin                 | people, fees, timetable generation, cover plan |

Inside handlers there are also **ownership** checks:

- a student's report card always uses `user.StudentID`, whatever ID the URL
  asks for;
- homework is submitted for the logged-in student only;
- nobody can approve their own leave;
- a teacher can't approve a teacher's leave.

## 5. Risk score

Files: `services/risk.go`, `db/risk.go`.

```
score = 0.4 × attendance%  +  0.4 × marks%  +  0.2 × homework-submitted%
Good ≥ 75     Warning ≥ 50     Critical < 50
```

- **Attendance** covers the last `RISK_WINDOW_DAYS` days. Present and late
  count as attended. Excused days (approved leave) are left out entirely.
- **Trend:** the same rate for the window before. A drop of 10 points or
  more is a reason by itself.
- **Missing data:** if a student has no marks yet, the 0.4 weight is not
  guessed. The score is divided by the weights that do exist
  (`weighted / totalWeight`). With no data at all the level is "No data".
  A new student should not look "Good".
- **Reasons** are sentences a teacher can act on, for example "Attendance is
  60%, below the 75% needed" or "Mathematics is at 30%". Only failing
  subjects are listed.
- **Why these weights?** Attendance and marks are the main outcomes. Homework
  is an early warning, because it shows problems before exam results do. The
  weights are constants at the top of the file.

Worked example (it is also a test in `services/services_test.go`):
attendance 60%, marks 50%, homework 50% gives 24 + 20 + 10 = **54, Warning**.

## 6. Timetable generator

File: `services/timetable.go`, `BuildWeek`.

For each day and period of one class:

1. Keep only teachers who are **free** at that time. `busy` holds the slots
   already used by other classes.
2. Give each free teacher a **penalty** and pick the lowest:
   - **+1000** if it is the subject the class just had (no double Maths);
   - **+100** if that subject is being taught in another class this period.
     This leaves a same-subject teacher free to cover if someone is absent;
   - **+1** for each lesson the teacher already gave this class this week.
     This spreads subjects fairly.
3. If nobody is free, the slot is "Self study". A teacher is **never**
   double-booked, and the database constraint guarantees it as well.

This is a *greedy* algorithm. It makes the best choice for each slot in
order, without backtracking. That is fast and easy to explain. It does not
promise the perfect timetable, but it always gives a valid one.

## 7. Teacher leave and cover planner

Files: `handlers/leaves.go`, `db/timetable.go`, `services/timetable.go`.

1. A teacher applies for leave. An admin approves it and is taken to the
   **Cover** page.
2. `CoverPlan` lists every timetable lesson of the absent teacher on each
   school day of the leave.
3. For each lesson, the candidates are teachers who:
   - are not on leave;
   - have no lesson of their own that period;
   - are not already covering another lesson that period.
4. `RankSubstitutes` orders the candidates:
   - same subject first, because the class can continue the topic;
   - then the fewest lessons that day, so extra work is shared fairly;
   - then name, so the order is stable.
5. **Auto-assign** takes the top candidate for one lesson, saves it, then
   **re-plans** before the next lesson. Each choice therefore sees the duties
   just given out, and nobody is booked twice. The `substitutions` table has
   UNIQUE constraints as a final guard.
6. A teacher sees their cover duties on their dashboard.

## 8. Other security decisions

| Threat                      | Defence                                                     |
|-----------------------------|-------------------------------------------------------------|
| Stolen password database    | bcrypt hashes (slow, salted)                                |
| Password guessing           | lock the username after `LOGIN_MAX_ATTEMPTS` failures       |
| XSS                         | `html/template` escapes everything; JSON goes into `<script type="application/json">` |
| CSRF                        | `http.CrossOriginProtection` plus `SameSite=Lax` cookie      |
| Clickjacking                | `X-Frame-Options: DENY`                                     |
| CSV formula injection       | export prefixes `=`, `+`, `-`, `@` with `'`                 |
| Error details leaking       | users see a generic message; details go to the server log  |
| Huge request bodies         | JSON bodies limited with `http.MaxBytesReader`              |
| Secrets in git              | `.env` is ignored; the app refuses a JWT secret under 32 characters |

## 9. Docker

- The **Dockerfile** has two stages:
  1. Build a static binary in the Go image.
  2. Copy only that binary into a small Alpine image (about 33 MB) and run
     it as a non-root user.

  Templates and CSS are embedded with `go:embed`, so the binary is the whole
  app.
- **docker-compose.yml** starts Postgres and the app:
  - the app waits until the database passes its health check;
  - every setting has a default, so it works on a fresh machine;
  - `db/docker-init.sql` also creates `school_test` for the integration
    tests.

## 10. Questions you may be asked

- **Why is the role in the token if you reload it from the database?**
  It is informational. Access decisions use the database copy, so demoting a
  user takes effect immediately.
- **What happens when the token expires?** `ParseToken` returns
  `ErrTokenExpired`. The middleware deletes the cookie and redirects to
  `/login?err=Your session expired`. JSON endpoints answer 401.
- **Can a student see another student's marks?** No. The report card handler
  ignores the `student_id` in the URL for students and uses the one linked to
  their account. There is a test for this in `app/app_test.go`.
- **What if two admins save attendance at the same time?** Each save is one
  transaction, and `ON CONFLICT` turns the second one into an update. There is
  never a duplicate row.
- **Is the camera attendance real face recognition?** No. It is labelled as a
  demo. It shrinks the face to a 16×16 grey image and compares it with
  cosine similarity. It shows how to use the camera API, not how to identify
  people securely.
- **Why gorilla/mux?** It was already in the project and gives readable route
  groups (`PathPrefix().Subrouter()` with middleware). The rest is the
  standard library, plus `pgx` (the Postgres driver) and `x/crypto/bcrypt`.
