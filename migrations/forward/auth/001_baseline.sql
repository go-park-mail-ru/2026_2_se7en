-- Fail on an incompatible pre-CI database without replaying legacy DDL.
SELECT send_id, send_until FROM pending_registration LIMIT 0;
SELECT id FROM app_user LIMIT 0;
SELECT icon_id FROM profile LIMIT 0;
SELECT user_id FROM session LIMIT 0;
SELECT contact_user_id FROM user_contact LIMIT 0;
