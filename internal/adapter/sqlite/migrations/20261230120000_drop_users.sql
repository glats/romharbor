-- migrate:up
DROP TABLE IF EXISTS users;

-- migrate:down
CREATE TABLE users (
    id    TEXT NOT NULL PRIMARY KEY,
    name  TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE
);
