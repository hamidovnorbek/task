CREATE TABLE drivers (
    id             UUID PRIMARY KEY,
    full_name      TEXT        NOT NULL,
    phone          TEXT        NOT NULL,
    license_number TEXT        NOT NULL,
    car_model      TEXT        NOT NULL,
    car_plate      TEXT        NOT NULL,
    status         TEXT        NOT NULL DEFAULT 'active'
                     CHECK (status IN ('active', 'inactive', 'blocked')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ
);

-- Partial unique indexes: uniqueness is enforced only over non-deleted rows.
-- Soft-deleting a driver therefore frees up their phone / license / plate,
-- while two *active* drivers still collide (Postgres error 23505). The 409
-- handler switches on these exact index names, so keep them stable.
CREATE UNIQUE INDEX drivers_phone_active_uq
    ON drivers (phone) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX drivers_license_number_active_uq
    ON drivers (license_number) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX drivers_car_plate_active_uq
    ON drivers (car_plate) WHERE deleted_at IS NULL;

-- Backs the default list ordering (deterministic: created_at then id) and
-- keeps deleted rows out of the index.
CREATE INDEX drivers_created_at_idx
    ON drivers (created_at DESC, id DESC) WHERE deleted_at IS NULL;
