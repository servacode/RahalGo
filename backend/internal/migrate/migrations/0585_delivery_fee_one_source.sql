-- ======================================================================
-- All delivery fees from one place (owner decision 2026-12-11)
-- ======================================================================
--
-- The owner decided on 2026-12-11:
--   1. The fee of every delivery of every kind (standard store order,
--      merchant delivery, WhatsApp form and bot, purchase and amanah) is the
--      zone fee (delivery_zones.zone_fee) of the coverage zone that holds the
--      drop point; the cheapest when zones overlap. A zone with no fee uses
--      ONE default fee: delivery.fee, set here to 150.
--   2. The platform share is one percentage for every kind: delivery.share_all,
--      set here to 35 (percent). The 90% cap stays.
--   3. Only admin/staff may set a fee by hand; the captain may not.
--
-- So the per-kind pricing keys, the zone-fee switch, the share switch, the
-- five per-kind shares and the custom-order fee policy keys are deleted.
-- Existing orders keep the fee and the share snapshotted on them: nothing is
-- re-priced. Tips and orders.extra_source_fee are untouched.
INSERT INTO app_settings (key, value) VALUES
    ('delivery.fee',       '150'::jsonb),
    ('delivery.share_all', '35'::jsonb)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now();

DELETE FROM app_settings WHERE key IN (
    'delivery.zone_fees_enabled',
    'delivery.share_unified',
    'delivery.share_all_mode',
    'delivery.share_standard', 'delivery.share_standard_mode',
    'delivery.share_merchant', 'delivery.share_merchant_mode',
    'delivery.share_purchase', 'delivery.share_purchase_mode',
    'delivery.share_amanah',   'delivery.share_amanah_mode',
    'delivery.share_whatsapp', 'delivery.share_whatsapp_mode',
    'delivery.by_distance', 'delivery.per_km', 'delivery.max_fee',
    'delivery.merchant_fee', 'delivery.merchant_base_fee', 'delivery.merchant_by_distance',
    'delivery.merchant_per_km', 'delivery.merchant_max_fee',
    'delivery.whatsapp_base_fee', 'delivery.whatsapp_by_distance',
    'delivery.whatsapp_per_km', 'delivery.whatsapp_max_fee',
    'delivery.custom_fee_source', 'delivery.custom_fee', 'delivery.custom_fee_amanah',
    'delivery.custom_driver_may_change_fee', 'delivery.custom_fee_min', 'delivery.custom_fee_max'
);
