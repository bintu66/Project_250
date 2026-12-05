-- 002: school has class 1 to 10 now.
-- roll number is a number and only unique inside one class + section
-- (every class has its own roll 1, 2, 3 ...)

ALTER TABLE students ALTER COLUMN roll_no TYPE INT USING roll_no::int;
ALTER TABLE students ADD CONSTRAINT students_roll_positive CHECK (roll_no > 0);
ALTER TABLE students DROP CONSTRAINT students_roll_no_key;
ALTER TABLE students ADD CONSTRAINT students_class_roll_key UNIQUE (class, section, roll_no);

ALTER TABLE students ADD CONSTRAINT students_class_check
    CHECK (class IN ('1', '2', '3', '4', '5', '6', '7', '8', '9', '10'));
