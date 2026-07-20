-- Enable UUID extension
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- =========================================================================
-- Subscription Table – User subscriptions (purchased & managed)
-- =========================================================================
CREATE TABLE IF NOT EXISTS subscription (
    id                 UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id            VARCHAR(100) NOT NULL,
    plan_id            BIGINT       NOT NULL REFERENCES plan(id),
    status             VARCHAR(20)  NOT NULL,
    start_date         TIMESTAMPTZ,
    end_date           TIMESTAMPTZ,
    auto_renew_enabled BOOLEAN      NOT NULL DEFAULT FALSE,
    renewal_count      INT          NOT NULL DEFAULT 0,
    last_renewal_date  TIMESTAMPTZ,
    payment_amount     BIGINT,
    payment_transaction_id VARCHAR(100),
    discount_applied   INT          NOT NULL DEFAULT 0,
    cancelled_at       TIMESTAMPTZ,

    -- Audit columns (as per Database Standards)
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         VARCHAR(100),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_by         VARCHAR(100),
    deleted_at         TIMESTAMPTZ,
    deleted_by         VARCHAR(100),

    -- Constraints
    CONSTRAINT subscription_status_check CHECK (status IN ('pending', 'active', 'expired', 'cancelled')),
    CONSTRAINT subscription_end_after_start CHECK (end_date IS NULL OR start_date IS NULL OR end_date > start_date),
    CONSTRAINT subscription_discount_range CHECK (discount_applied BETWEEN 0 AND 100)
    );

-- Indexes for performance
CREATE INDEX idx_subscription_user_status ON subscription (user_id, status);
CREATE INDEX idx_subscription_user_id ON subscription (user_id);
CREATE INDEX idx_subscription_status ON subscription (status);
CREATE INDEX idx_subscription_end_date ON subscription (end_date);
CREATE INDEX idx_subscription_user_active ON subscription (user_id) WHERE status = 'active';
CREATE INDEX idx_subscription_auto_renew ON subscription (end_date, auto_renew_enabled)
    WHERE status = 'active' AND auto_renew_enabled = true;
CREATE UNIQUE INDEX idx_subscription_one_active_per_user
    ON subscription (user_id)
    WHERE status = 'active';