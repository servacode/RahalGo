-- ======================================================================
-- One platform share for all delivery kinds (owner decision 2026-12-10)
-- ======================================================================
--
-- delivery.share_unified (bool, ships OFF): when on, orders.platformShare
-- reads delivery.share_all / delivery.share_all_mode for every kind
-- (standard, merchant delivery, purchase, amanah, whatsapp) instead of each
-- kind's own delivery.share_<kind>. Off = byte-for-byte as before.
-- The share is still snapshotted on the order at creation, so existing
-- orders never change. Tips and orders.extra_source_fee are untouched.
--
-- Defaults are written explicitly; ON CONFLICT DO NOTHING keeps any value
-- already set.
INSERT INTO app_settings (key, value) VALUES
    ('delivery.share_unified',  'false'::jsonb),
    ('delivery.share_all',      '0'::jsonb),
    ('delivery.share_all_mode', '"percent"'::jsonb)
ON CONFLICT (key) DO NOTHING;
