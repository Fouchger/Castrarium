-- Admin-configurable Discover sliders (upstream's DiscoverSlider entity):
-- lets an admin reorder, enable/disable and add custom sliders to the
-- Discover page. Rows for the built-in sliders are seeded by
-- BootstrapDiscoverSliders on startup.
CREATE TABLE discover_slider (
    id SERIAL PRIMARY KEY,
    type INTEGER NOT NULL,
    "order" INTEGER NOT NULL,
    is_built_in BOOLEAN NOT NULL DEFAULT false,
    enabled BOOLEAN NOT NULL DEFAULT true,
    title TEXT,
    data TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
