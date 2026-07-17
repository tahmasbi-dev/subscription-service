-- =========================================================================
-- Plan Table – Membership plans (admin defined)
-- =========================================================================
CREATE TABLE IF NOT EXISTS plan (
    id                 BIGSERIAL PRIMARY KEY,
    title              VARCHAR(100) NOT NULL,
    type               VARCHAR(20)  NOT NULL,
    price_amount       BIGINT       NOT NULL,
    price_currency     VARCHAR(3)   NOT NULL DEFAULT 'IRR',
    allowed_roles      TEXT[]       NOT NULL,
    renewal_discount   INT          NOT NULL DEFAULT 0,
    auto_renew_default BOOLEAN      NOT NULL DEFAULT FALSE,
    description        TEXT,
    is_active          BOOLEAN      NOT NULL DEFAULT TRUE,

    -- Audit columns (as per Database Standards)
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         VARCHAR(100),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_by         VARCHAR(100),
    deleted_at         TIMESTAMPTZ,
    deleted_by         VARCHAR(100),

    -- Constraints (Business Rules)
    CONSTRAINT plan_title_unique UNIQUE (title),
    CONSTRAINT plan_type_check CHECK (type IN ('monthly', 'yearly')),
    CONSTRAINT plan_price_positive CHECK (price_amount > 0),
    CONSTRAINT plan_discount_range CHECK (renewal_discount BETWEEN 0 AND 100),
    CONSTRAINT plan_roles_non_empty CHECK (array_length(allowed_roles, 1) > 0)
    );

-- Indexes for performance
CREATE INDEX idx_plan_title ON plan (title);
CREATE INDEX idx_plan_is_active ON plan (is_active) WHERE is_active = true;
CREATE INDEX idx_plan_allowed_roles ON plan USING GIN (allowed_roles);