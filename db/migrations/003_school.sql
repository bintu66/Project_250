-- 003: things a real school needs

-- more info about a student (what the office keeps in the admission form)
ALTER TABLE students
    ADD COLUMN gender        TEXT NOT NULL DEFAULT '' CHECK (gender IN ('', 'Male', 'Female')),
    ADD COLUMN guardian_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN address       TEXT NOT NULL DEFAULT '',
    ADD COLUMN birth_date    DATE,
    ADD COLUMN blood_group   TEXT NOT NULL DEFAULT '';

-- head teacher, assistant teacher ...
ALTER TABLE teachers ADD COLUMN designation TEXT NOT NULL DEFAULT 'Assistant Teacher';

-- an admin login can belong to a teacher too (the head teacher is a teacher)
ALTER TABLE users DROP CONSTRAINT users_check1;
ALTER TABLE users ADD CONSTRAINT users_teacher_link
    CHECK (role <> 'teacher' OR teacher_id IS NOT NULL);
ALTER TABLE users ADD CONSTRAINT users_teacher_link_role
    CHECK (teacher_id IS NULL OR role IN ('teacher', 'admin'));

-- exams of our school: class test, half-yearly, final
ALTER TABLE marks DROP CONSTRAINT marks_exam_type_check;
UPDATE marks SET exam_type = 'class_test' WHERE exam_type = 'quiz';
UPDATE marks SET exam_type = 'half_yearly' WHERE exam_type = 'midterm';
ALTER TABLE marks ADD CONSTRAINT marks_exam_type_check
    CHECK (exam_type IN ('class_test', 'half_yearly', 'final'));

-- who teaches which subject in a class, and how many periods a week.
-- the timetable generator uses this
CREATE TABLE class_subjects (
    class      TEXT NOT NULL,
    subject    TEXT NOT NULL,
    teacher_id INT REFERENCES teachers(id) ON DELETE SET NULL,
    periods    INT NOT NULL CHECK (periods BETWEEN 0 AND 12),
    PRIMARY KEY (class, subject)
);

-- one class teacher for every class
CREATE TABLE class_teachers (
    class      TEXT PRIMARY KEY,
    teacher_id INT NOT NULL UNIQUE REFERENCES teachers(id) ON DELETE CASCADE
);

-- "forgot password": the request waits until the head teacher sets a new one
CREATE TABLE password_requests (
    id         SERIAL PRIMARY KEY,
    user_id    INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    done       BOOLEAN NOT NULL DEFAULT false
);
-- only one open request per user
CREATE UNIQUE INDEX password_requests_open ON password_requests (user_id) WHERE NOT done;
