-- ============================================================
-- Developer Community Feed — Database Schema
-- PostgreSQL 16 + pgvector
-- ============================================================

-- Extensions
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ============================================================
-- Users
-- ============================================================
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      VARCHAR(50)  UNIQUE NOT NULL,
    email         VARCHAR(255) UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- Communities
-- ============================================================
CREATE TABLE IF NOT EXISTS communities (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(100) UNIQUE NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- Community Tags (each tag has a pre-computed embedding)
-- ============================================================
CREATE TABLE IF NOT EXISTS community_tags (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    community_id UUID NOT NULL REFERENCES communities(id) ON DELETE CASCADE,
    name         VARCHAR(50) NOT NULL,
    description  TEXT NOT NULL,          -- short text, embedded once at creation
    embedding    vector(1536) NOT NULL,
    UNIQUE (community_id, name)
);

-- ============================================================
-- Community Memberships
-- ============================================================
CREATE TABLE IF NOT EXISTS community_memberships (
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    community_id UUID NOT NULL REFERENCES communities(id) ON DELETE CASCADE,
    role         VARCHAR(20) NOT NULL DEFAULT 'member',
    joined_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, community_id)
);
CREATE INDEX IF NOT EXISTS community_memberships_community_idx
    ON community_memberships (community_id);

-- ============================================================
-- Posts
-- Application-generated UUIDv7 — NO database default on id.
-- ============================================================
CREATE TABLE IF NOT EXISTS posts (
    id               UUID PRIMARY KEY,      -- app-generated (UUIDv7)
    community_id     UUID NOT NULL REFERENCES communities(id) ON DELETE CASCADE,
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title            VARCHAR(300) NOT NULL,
    body             TEXT NOT NULL,
    status           VARCHAR(20) NOT NULL DEFAULT 'pending', -- pending | published | rejected
    tag              VARCHAR(50),
    rejection_reason TEXT,
    human_readable_rejection_reason TEXT,
    embedding        vector(1536),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Feed query index: recent published posts per community
CREATE INDEX IF NOT EXISTS posts_feed_idx
    ON posts (community_id, created_at DESC)
    WHERE status = 'published';

-- ============================================================
-- Jobs (outbox — inserted in same tx as post)
-- Application-generated UUIDv7 — NO database default on id.
-- ============================================================
CREATE TABLE IF NOT EXISTS jobs (
    id         UUID PRIMARY KEY,            -- app-generated (UUIDv7)
    job_type   VARCHAR(50) NOT NULL,
    post_id    UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    status     VARCHAR(20) NOT NULL DEFAULT 'pending', -- pending | processing | done | failed
    attempts   INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS jobs_pending_idx
    ON jobs (created_at)
    WHERE status = 'pending';

-- ============================================================
-- Notifications
-- ============================================================
CREATE TABLE IF NOT EXISTS notifications (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    post_id    UUID REFERENCES posts(id) ON DELETE CASCADE,
    message    TEXT NOT NULL,
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS notifications_unread_idx
    ON notifications (user_id, created_at DESC)
    WHERE read_at IS NULL;

-- ============================================================
-- Scaling Note:
-- posts.embedding has no ivfflat/hnsw index intentionally.
-- Sequential scan with <=> is acceptable below ~hundreds of
-- thousands of rows. Add HNSW when scaling beyond that.
-- community_tags.embedding is computed once at tag creation.
-- ============================================================
