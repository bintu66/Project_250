-- round 3: students check in themselves (face / fingerprint) or ask the
-- class teacher to mark them present

-- 'request' = marked by the teacher after the student asked
ALTER TABLE attendance DROP CONSTRAINT IF EXISTS attendance_method_check;
ALTER TABLE attendance ADD CONSTRAINT attendance_method_check
    CHECK (method IN ('manual', 'camera', 'biometric', 'leave', 'request'));

-- one ask per student per day. the class teacher (or admin) decides
CREATE TABLE attendance_requests (
    id          SERIAL PRIMARY KEY,
    student_id  INT  NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    date        DATE NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'present', 'late', 'refused')),
    decided_by  TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (student_id, date)
);
CREATE INDEX attendance_requests_pending ON attendance_requests (date) WHERE status = 'pending';
