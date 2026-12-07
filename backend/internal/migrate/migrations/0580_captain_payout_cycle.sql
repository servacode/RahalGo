-- ══════════════════════════════════════════════════════════════════════
-- قبض مستحقات الكابتن: يومي أو أسبوعي أو شهري (قرار المالك 2026-12-07)
-- ══════════════════════════════════════════════════════════════════════
--
-- كل كابتن بيختار من تطبيقه، وبيقدر يغيّر بأي وقت — والتغيير بيمشي من طلبه الجاي.
--
--   يومي    ⇐ حصته من أجرة التوصيل بتضل بجيبه من الزبون، وصندوقه بيطالبه بحصة المنصة بس.
--   أسبوعي  ⇐ متل اليوم بالضبط: بيسلّم كل النقد وحصته بتنزل بمحفظته، والإدارة بتدفعله يوم الخميس.
--   شهري    ⇐ متل الأسبوعي، والدفع أول الشهر.
--
-- الافتراض أسبوعي = سلوك اليوم، فما بيتغيّر شي لحد ما الكابتن يختار أو الإدارة تضغط «خلص».

-- ── ١ · اختيار الكابتن ───────────────────────────────────────────────
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS payout_cycle text NOT NULL DEFAULT 'weekly'
        CHECK (payout_cycle IN ('daily', 'weekly', 'monthly'));
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS payout_cycle_at timestamptz;

-- ── ٢ · لقطة الطلب ───────────────────────────────────────────────────
-- متل money_model: الدورة بتنلقط لحظة ما ينسند الكابتن، فتعديل أو إلغاء أو تصحيح بعدين
-- بيعرف أي طريق مشي فيه الطلب. فراغ = طلب قديم أو بلا كابتن ⇐ أسبوعي (سلوك اليوم).
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS payout_cycle text
        CHECK (payout_cycle IS NULL OR payout_cycle IN ('daily', 'weekly', 'monthly'));

-- المُطلق بيلقط الدورة من كل طريق بينكتب فيه driver_id (إسناد، قبول، توزيع، تبديل كابتن)
-- — طريق واحد بالقاعدة بدل عشرة بالكود ممكن ينسى واحد منهم.
CREATE OR REPLACE FUNCTION orders_payout_cycle_snap() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'INSERT' OR NEW.driver_id IS DISTINCT FROM OLD.driver_id THEN
        IF NEW.driver_id IS NULL THEN
            NEW.payout_cycle := NULL;
        ELSE
            NEW.payout_cycle := (SELECT u.payout_cycle FROM users u WHERE u.id = NEW.driver_id);
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS orders_payout_cycle_snap ON orders;
CREATE TRIGGER orders_payout_cycle_snap
    BEFORE INSERT OR UPDATE OF driver_id ON orders
    FOR EACH ROW EXECUTE FUNCTION orders_payout_cycle_snap();

-- ── ٣ · نوع القيد بالمحفظة: «أجرتك قبضتها كاش» ───────────────────────
-- الأجر بينقيّد متل اليوم (driver_earning) وبعده سطر سالب بنفس المرجع: انصرفلو كاش من نقد
-- الزبون. فمحفظته ما بتتغيّر، وحسبة الخزينة والدفتر متل ما هي.
SELECT wallet_kinds_add('driver_fee_cash');

-- ── ٤ · نوع السطر بالصندوق: «أجرتك — خليتها معك» ────────────────────
-- سطر سالب بنفس المرجع بيقابل سطر المحفظة: الصندوق بيطالبه بحصة المنصة بس.
ALTER TABLE driver_cash_entries DROP CONSTRAINT IF EXISTS driver_cash_entries_kind_check;
ALTER TABLE driver_cash_entries ADD CONSTRAINT driver_cash_entries_kind_check
    CHECK (kind IN ('order_collection', 'settlement', 'adjustment', 'commission_waived',
                    'recipient_cash_returned', 'collection_reversed', 'store_commission_fix',
                    'driver_fee_kept'));

-- ── ٥ · دفعة الدورة من اللوحة ────────────────────────────────────────
-- «دفعت» بيمشي بطريق طلبات السحب نفسه (payout_requests + payout بالمحفظة)، والعلامة بتقول إنها
-- دفعة دورة سجّلتها الإدارة مو طلب سحب من الكابتن.
ALTER TABLE payout_requests
    ADD COLUMN IF NOT EXISTS cycle_payout boolean NOT NULL DEFAULT false;
