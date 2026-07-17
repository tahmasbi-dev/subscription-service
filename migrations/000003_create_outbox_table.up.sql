-- =========================================================================
-- Outbox Table – Reliable event publishing (Transactional Outbox Pattern)
-- =========================================================================
CREATE TABLE IF NOT EXISTS outbox (
    id              BIGSERIAL    PRIMARY KEY,
    event_id        UUID         NOT NULL,
    aggregate_id    VARCHAR(100) NOT NULL,
    event_type      VARCHAR(100) NOT NULL,
    topic           VARCHAR(100) NOT NULL,
    payload         JSONB        NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    published_at    TIMESTAMPTZ,
    retry_count     INT          NOT NULL DEFAULT 0,
    locked_at       TIMESTAMPTZ,
    locked_by       VARCHAR(100),

    -- Audit-like columns (consistent with other tables)
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT outbox_event_id_unique UNIQUE (event_id)
    );

-- Indexes for performance
CREATE INDEX idx_outbox_pending ON outbox (published_at, locked_at) WHERE published_at IS NULL;
CREATE INDEX idx_outbox_created_at ON outbox (created_at);
CREATE INDEX idx_outbox_published_cleanup ON outbox (published_at) WHERE published_at IS NOT NULL;