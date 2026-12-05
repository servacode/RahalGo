-- «أسعاره ممكن تتغيّر» لكل متجر (قرار المالك 2026-12-06).
-- إعلام للزبون فقط: يظهر تنبيه في صفحة المتجر وفي السلّة. لا يغيّر سعراً ولا مالاً.
-- الافتراضي إطفاء فلا يتغيّر شي عند النشر.
ALTER TABLE merchants ADD COLUMN IF NOT EXISTS price_may_change boolean NOT NULL DEFAULT false;
