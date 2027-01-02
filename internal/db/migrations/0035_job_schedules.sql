-- Schedules changed on System > Jobs (issue #361). A job that is not here runs on its built-in interval.
CREATE TABLE job_schedules (
    id               text PRIMARY KEY,
    interval_seconds integer NOT NULL CHECK (interval_seconds BETWEEN 1 AND 2592000)
);
