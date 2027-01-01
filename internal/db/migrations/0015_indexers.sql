-- Torznab and Newznab indexers (the Indexers page). The API key is stored sealed (internal/secrets), never in clear.
-- caps is what the indexer said it can do (its t=caps answer), kept so a search sends only parameters it accepts.
-- failures, disabled_until and last_error are the health: a failing indexer is left alone for a growing time.
CREATE TABLE indexers (
  id             BIGSERIAL   PRIMARY KEY,
  name           TEXT        NOT NULL CHECK (name <> ''),
  protocol       TEXT        NOT NULL CHECK (protocol IN ('torznab', 'newznab')),
  base_url       TEXT        NOT NULL,
  api_key_enc    TEXT        NOT NULL DEFAULT '',
  enabled        BOOLEAN     NOT NULL DEFAULT true,
  priority       INTEGER     NOT NULL DEFAULT 25 CHECK (priority BETWEEN 1 AND 50),
  caps           JSONB,
  caps_at        TIMESTAMPTZ,
  failures       INTEGER     NOT NULL DEFAULT 0,
  disabled_until TIMESTAMPTZ,
  last_error     TEXT        NOT NULL DEFAULT '',
  last_ok        TIMESTAMPTZ,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX indexers_name_key ON indexers (lower(name));
