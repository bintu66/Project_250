-- 001_init.sql: the full schema.
-- Rules that must never be broken are enforced HERE (constraints), not only in Go,
-- so even a buggy handler cannot store impossible data.

CREATE TABLE students (
    id               SERIAL PRIMARY KEY,
    roll_no          TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    class            TEXT NOT NULL,
    section          TEXT NOT NULL DEFAULT 'A',
    parent_phone     TEXT NOT NULL DEFAULT '',
    face_signature   TEXT,            -- camera demo: 16x16 grayscale vector (JSON)
    webauthn_cred_id TEXT,            -- biometric demo: credential ID from the browser
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE teachers (
    id      SERIAL PRIMARY KEY,
    name    TEXT NOT NULL,
    email   TEXT NOT NULL UNIQUE,
    phone   TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL
);

-- A login account. Students and teachers are linked to their record, so the app
-- always knows WHICH student is asking (this is what access control relies on).
CREATE TABLE users (
    id            SERIAL PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'teacher', 'student')),
    student_id    INT REFERENCES students(id) ON DELETE CASCADE,
    teacher_id    INT REFERENCES teachers(id) ON DELETE CASCADE,
    -- Bumped on password change: every token issued before that stops working.
    token_version INT NOT NULL DEFAULT 1,
    CHECK ((role = 'student') = (student_id IS NOT NULL)),
    CHECK ((role = 'teacher') = (teacher_id IS NOT NULL))
);

CREATE TABLE attendance (
    id         SERIAL PRIMARY KEY,
    student_id INT NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    date       DATE NOT NULL,
    status     TEXT NOT NULL CHECK (status IN ('present', 'absent', 'late', 'excused')),
    method     TEXT NOT NULL DEFAULT 'manual' CHECK (method IN ('manual', 'camera', 'biometric', 'leave')),
    marked_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (student_id, date)          -- one record per student per day
);
CREATE INDEX attendance_date_idx ON attendance (date);

CREATE TABLE marks (
    id         SERIAL PRIMARY KEY,
    student_id INT NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    subject    TEXT NOT NULL,
    exam_type  TEXT NOT NULL CHECK (exam_type IN ('quiz', 'midterm', 'final')),
    score      NUMERIC(6,2) NOT NULL CHECK (score >= 0),
    max_score  NUMERIC(6,2) NOT NULL DEFAULT 100 CHECK (max_score > 0),
    CHECK (score <= max_score),
    UNIQUE (student_id, subject, exam_type)
);

-- Weekly routine. Period times live in Go (services/timetable.go).
CREATE TABLE timetable (
    id         SERIAL PRIMARY KEY,
    class      TEXT NOT NULL,
    day        TEXT NOT NULL CHECK (day IN ('Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat')),
    period_no  INT NOT NULL CHECK (period_no > 0),
    subject    TEXT NOT NULL,
    teacher_id INT REFERENCES teachers(id) ON DELETE SET NULL,  -- NULL = free / self-study period
    UNIQUE (class, day, period_no),        -- a class has one lesson per period
    UNIQUE (teacher_id, day, period_no)    -- a teacher is never in two rooms at once
);

CREATE TABLE fees (
    id          SERIAL PRIMARY KEY,
    student_id  INT NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    amount      NUMERIC(10,2) NOT NULL CHECK (amount > 0),
    paid_amount NUMERIC(10,2) NOT NULL DEFAULT 0,
    due_date    DATE NOT NULL,
    -- Status (paid/partial/pending) is NOT stored: it is calculated from the amounts,
    -- so it can never disagree with them.
    CHECK (paid_amount >= 0 AND paid_amount <= amount)
);

CREATE TABLE notices (
    id          SERIAL PRIMARY KEY,
    title       TEXT NOT NULL,
    content     TEXT NOT NULL,
    class       TEXT NOT NULL DEFAULT 'All',
    share_token TEXT NOT NULL UNIQUE,   -- random, unguessable link for parents
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE assignments (
    id          SERIAL PRIMARY KEY,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    class       TEXT NOT NULL,
    subject     TEXT NOT NULL,
    due_date    DATE NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- No row = not submitted yet. That avoids pre-creating "pending" rows that go stale
-- when a student joins the class later.
CREATE TABLE assignment_submissions (
    id              SERIAL PRIMARY KEY,
    assignment_id   INT NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,
    student_id      INT NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    submission_text TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL CHECK (status IN ('submitted', 'graded')),
    grade           TEXT NOT NULL DEFAULT '',
    feedback        TEXT NOT NULL DEFAULT '',
    submitted_at    TIMESTAMPTZ,
    UNIQUE (assignment_id, student_id)
);

-- A leave belongs to exactly one student OR one teacher (real foreign keys,
-- so deleting a student also removes their leave requests).
CREATE TABLE leaves (
    id          SERIAL PRIMARY KEY,
    student_id  INT REFERENCES students(id) ON DELETE CASCADE,
    teacher_id  INT REFERENCES teachers(id) ON DELETE CASCADE,
    start_date  DATE NOT NULL,
    end_date    DATE NOT NULL,
    reason      TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_by TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((student_id IS NULL) <> (teacher_id IS NULL)),
    CHECK (end_date >= start_date)
);

-- Substitute (cover) teachers for an absent teacher's lessons on a given date.
CREATE TABLE substitutions (
    id                    SERIAL PRIMARY KEY,
    leave_id              INT NOT NULL REFERENCES leaves(id) ON DELETE CASCADE,
    date                  DATE NOT NULL,
    timetable_id          INT NOT NULL REFERENCES timetable(id) ON DELETE CASCADE,
    period_no             INT NOT NULL,
    substitute_teacher_id INT NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
    UNIQUE (date, timetable_id),                        -- one cover per lesson
    UNIQUE (date, period_no, substitute_teacher_id)     -- a substitute covers one room at a time
);
