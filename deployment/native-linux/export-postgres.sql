\encoding UTF8
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL TIME ZONE 'UTC';
SELECT json_build_object('table', 'accounts', 'row', source)
FROM classroom.accounts AS source;
SELECT json_build_object('table', 'auth_sessions', 'row', source)
FROM classroom.auth_sessions AS source;
SELECT json_build_object('table', 'classrooms', 'row', source)
FROM classroom.classrooms AS source;
SELECT json_build_object('table', 'classroom_members', 'row', source)
FROM classroom.classroom_members AS source;
SELECT json_build_object('table', 'enrollment_codes', 'row', source)
FROM classroom.enrollment_codes AS source;
SELECT json_build_object('table', 'devices', 'row', source)
FROM classroom.devices AS source;
SELECT json_build_object('table', 'classroom_sessions', 'row', source)
FROM classroom.classroom_sessions AS source;
SELECT json_build_object('table', 'session_attendance', 'row', source)
FROM classroom.session_attendance AS source;
SELECT json_build_object('table', 'audit_events', 'row', source)
FROM classroom.audit_events AS source;
COMMIT;
SELECT '{"complete":true}';
