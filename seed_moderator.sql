-- Назначение модератора среди демонстрационных пользователей после seed.sql.
UPDATE users SET role = 'moderator' WHERE login = 'historian';
