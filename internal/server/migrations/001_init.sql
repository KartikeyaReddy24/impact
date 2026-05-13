CREATE TABLE IF NOT EXISTS building (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    address TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS apartment (
    id SERIAL PRIMARY KEY,
    building_id INTEGER NOT NULL REFERENCES building(id) ON DELETE CASCADE,
    number TEXT NOT NULL,
    floor INTEGER NOT NULL,
    sq_meters INTEGER NOT NULL,
    UNIQUE (building_id, number)
);
