-- «أسعاره ممكن تتغيّر» مشغَّل لكل المتاجر، القديم والجديد (قرار المالك 2026-12-09).
-- إعلام للزبون فقط. الأدمن بيقدر يطفيه لأي متجر من صفحته.
ALTER TABLE merchants ALTER COLUMN price_may_change SET DEFAULT true;
UPDATE merchants SET price_may_change = true WHERE price_may_change = false;
