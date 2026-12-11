package qa

// ══════════════════════════════════════════════════════════════════════
// **كلُّ أجور التوصيل من مكانٍ واحد** (قرارُ المالك ٢٠٢٦-١٢-١١) — `UFEE`
// ══════════════════════════════════════════════════════════════════════
//
//	١ أجرةُ كلّ نوعٍ (العاديّ · «لدي توصيلة» · الواتساب · المشتريات · الأمانة) أجرةُ منطقة نقطة التسليم
//	٢ المنطقةُ بلا أجرةٍ تأخذ الأجرةَ الافتراضيّةَ الواحدة `delivery.fee` (١٥٠ بالهجرة)
//	٣ حصّةُ المنصّة نسبةٌ واحدةٌ `delivery.share_all` (٣٥٪ بالهجرة) لكلّ الأنواع، وسقفُها ٩٠
//	٤ الكابتنُ لا يغيّر الأجرة — يُردّ ولا يتحرّك الطلب
//	٥ أجرةُ الإدارة اليدويّةُ نهائيّة — لا تعيدها المنطقة
//	٦ الطلبُ القائمُ لا يتبدّل بتغيير المنطقة أو الحصّة
//	٧ انتظارُ موقع زبون الواتساب دائمٌ بلا مفتاح (`TestWAZF08_SwitchOffAsToday`)
//	٨ الثوابتُ الماليّةُ نظيفةٌ بعد التسليم
//	٩ الهجرةُ ٠٥٨٥ تكتب ١٥٠ و٣٥ وتحذف المفاتيحَ القديمة
//
// **وخطُّ أساس الاختبار** (`testdb`) يصفّر الأجرةَ والحصّة بعد الهجرات — فهنا تُكتبان صراحةً.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
)

type ufeeRow struct {
	fee, driverFee, pct, fixed int64
	manual                     bool
}

func ufeeOrder(t *testing.T, h *Harness, id string) ufeeRow {
	t.Helper()
	var r ufeeRow
	if err := h.Pool.QueryRow(ctxBG(), `SELECT COALESCE(custom_fee, delivery_fee + promo_delivery_waived), driver_fee,
		snap_platform_delivery_percent, snap_platform_delivery_fixed, fee_manual
		FROM orders WHERE id = $1::uuid`, id).Scan(&r.fee, &r.driverFee, &r.pct, &r.fixed, &r.manual); err != nil {
		t.Fatalf("قراءةُ الطلب: %v", err)
	}
	return r
}

// ufeeCustom **طلبٌ خاصٌّ من الزبون إلى نقطة التسليم** — ويُسنَد لكابتن.
func ufeeCustom(t *testing.T, h *Harness, lat, lng float64, amanah bool) (id string, drv *User) {
	t.Helper()
	h.Setting("launch.customer_custom_orders", "true")
	b := zoneCustomBody(lat, lng)
	if amanah {
		b["custom_mode"] = "amanah"
		b["holder_name"] = "أبو علي"
		b["holder_phone"] = "0933 123 456"
	}
	r := h.POSTKey("/api/v1/orders/custom", h.Customer().Token, uniq("ufee-c"), b)
	if r.Code >= 400 {
		t.Fatalf("الطلبُ الخاصّ: %s", r)
	}
	id, _ = r.JSON()["id"].(string)
	drv = h.NewUser("driver")
	assignDriver(t, h, id, drv.ID)
	return id, drv
}

func ufeeSnap(t *testing.T, h *Harness, id string) (snap int64, source string, mayChange bool) {
	t.Helper()
	var s *int64
	if err := h.Pool.QueryRow(ctxBG(), `SELECT custom_fee_snapshot, custom_fee_source, custom_driver_may_change_fee
		FROM orders WHERE id = $1::uuid`, id).Scan(&s, &source, &mayChange); err != nil {
		t.Fatal(err)
	}
	if s != nil {
		snap = *s
	}
	return
}

// TestUFEE01_EveryKindPricedFromZone **كلُّ نوعٍ بأجرة منطقة نقطة التسليم وحصّة ٣٥٪** (البندان ١ و٣).
//
//	منطقةٌ أجرتُها ١٧٥ والافتراضيّةُ ٩٩٩ ⇒ كلُّ نوعٍ ١٧٥ · السائقُ ١٧٥ − ⌊٦١٫٢٥⌋ = ١١٤ · واللقطةُ ٣٥
func TestUFEE01_EveryKindPricedFromZone(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "منطقةُ UFEE01")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("stamp_card.enabled", "false")
	h.Setting("daily_card.enabled", "false")
	h.Setting("delivery.fee", "999")
	h.Setting("delivery.share_all", "35")
	zfSetFee(t, h, w.md.z.ID, 175)
	want := func(kind string, r ufeeRow) {
		t.Helper()
		if r.fee != 175 || r.driverFee != 114 || r.pct != 35 || r.fixed != 0 {
			t.Errorf("**%s**: أجرة %d سائق %d لقطة %d/%d — والمنتظَر ١٧٥ و١١٤ و٣٥/٠", kind, r.fee, r.driverFee, r.pct, r.fixed)
		}
	}

	// ── «لدي توصيلة» — وعرضُ سعرها ──
	q := h.GET(fmt.Sprintf("%s?lat=%f&lng=%f", w.md.url("/delivery-quote"), w.md.dropLat, w.md.dropLng), w.md.fx.Tok)
	if q.JSON()["fee"] != float64(175) || q.JSON()["fee_basis"] != "zone" {
		t.Errorf("عرضُ سعر «لدي توصيلة»: %s", q)
	}
	want("لدي توصيلة", ufeeOrder(t, h, w.md.create(t, h, "recipient", uniq("ufee01md"))))

	// ── الواتساب ──
	want("واتساب", ufeeOrder(t, h, waEngineCreate(t, h, w.md.admin.ID, w.typed()).ID))

	// ── عرضُ أجرة الخاصّ العامّ ──
	pc := h.GET(fmt.Sprintf("/api/v1/public/custom-fee?lat=%f&lng=%f", w.md.dropLat, w.md.dropLng), "")
	if pc.JSON()["fee"] != float64(175) || pc.JSON()["source"] != "admin_defined" {
		t.Errorf("عرضُ أجرة الخاصّ: %s", pc)
	}

	// ── المشترياتُ والأمانة: لقطةُ أجرة المنطقة، والكابتنُ يوثّقها كما هي ──
	for _, amanah := range []bool{false, true} {
		id, drv := ufeeCustom(t, h, w.md.dropLat, w.md.dropLng, amanah)
		snap, src, may := ufeeSnap(t, h, id)
		if snap != 175 || src != "admin_defined" || may {
			t.Fatalf("**الخاصّ (أمانة=%v)**: لقطة %d مصدر %q يغيّرها الكابتن %v — والمنتظَر ١٧٥ admin_defined لا", amanah, snap, src, may)
		}
		if r := h.POST("/api/v1/driver/orders/"+id+"/agree", drv.Token, map[string]any{"fee": 175}); r.Code >= 400 {
			t.Fatalf("توثيقُ الأجرة نفسِها (أمانة=%v): %s", amanah, r)
		}
		want(fmt.Sprintf("خاصّ (أمانة=%v)", amanah), ufeeOrder(t, h, id))
	}
}

// TestUFEE01b_StandardOrderFromZone **الطلبُ العاديُّ بأجرة منطقته وحصّة ٣٥٪.**
//
//	القريبةُ ١٥٠ ⇒ السائقُ ٩٨ والمنصّةُ ٥٢ · البعيدةُ ٢٠٠ ⇒ السائقُ ١٣٠
func TestUFEE01b_StandardOrderFromZone(t *testing.T) {
	h := New(t)
	zfStandard(t, h)
	h.Setting("delivery.share_all", "35")
	it := h.NewItem(900)
	if q := zfQuote(t, h, h.Customer().Token, it, zovLat, zovLng); q.JSON()["base_fee"] != float64(150) {
		t.Fatalf("عرضُ السعر: %s — والمنتظَر 150", q)
	}
	if r := ufeeOrder(t, h, zfCreate(t, h, h.Customer().Token, it, zovLat, zovLng)); r.fee != 150 || r.driverFee != 98 || r.pct != 35 {
		t.Fatalf("**القريبة**: %+v — والمنتظَر ١٥٠ و٩٨ و٣٥", r)
	}
	if r := ufeeOrder(t, h, zfCreate(t, h, h.Customer().Token, it, zfFarLat, zovLng)); r.fee != 200 || r.driverFee != 130 || r.pct != 35 {
		t.Fatalf("**البعيدة**: %+v — والمنتظَر ٢٠٠ و١٣٠ و٣٥", r)
	}
}

// TestUFEE02_ZoneWithoutFeeTakesDefault **منطقةٌ بلا أجرة ⇒ الأجرةُ الافتراضيّة** — لكلّ نوع.
func TestUFEE02_ZoneWithoutFeeTakesDefault(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "منطقةُ UFEE02")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("stamp_card.enabled", "false")
	h.Setting("daily_card.enabled", "false")
	h.Setting("delivery.fee", "150")
	h.Setting("delivery.share_all", "35")
	zfSetFee(t, h, w.md.z.ID, 0)
	for kind, id := range map[string]string{
		"لدي توصيلة": w.md.create(t, h, "recipient", uniq("ufee02md")),
		"واتساب":     waEngineCreate(t, h, w.md.admin.ID, w.typed()).ID,
	} {
		if r := ufeeOrder(t, h, id); r.fee != 150 || r.driverFee != 98 || r.pct != 35 {
			t.Errorf("**%s**: %+v — والمنتظَر ١٥٠ و٩٨ و٣٥", kind, r)
		}
	}
	id, _ := ufeeCustom(t, h, w.md.dropLat, w.md.dropLng, true)
	if snap, src, _ := ufeeSnap(t, h, id); snap != 150 || src != "admin_defined" {
		t.Errorf("**الأمانة**: لقطة %d مصدر %q — والمنتظَر ١٥٠", snap, src)
	}
	if pc := h.GET("/api/v1/public/custom-fee", ""); pc.JSON()["fee"] != float64(150) {
		t.Errorf("عرضُ أجرة الخاصّ بلا نقطة: %s — والمنتظَر الافتراضيّة 150", pc)
	}
}

// TestUFEE04_CaptainCannotChangeFee **الكابتنُ يُردّ إن غيّر الأجرة — والطلبُ لا يتحرّك** (البند ٤).
func TestUFEE04_CaptainCannotChangeFee(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "منطقةُ UFEE04")
	h.Setting("delivery.share_all", "35")
	zfSetFee(t, h, w.md.z.ID, 175)
	id, drv := ufeeCustom(t, h, w.md.dropLat, w.md.dropLng, false)

	r := h.POST("/api/v1/driver/orders/"+id+"/agree", drv.Token, map[string]any{"fee": 999})
	if r.Code != http.StatusForbidden || r.Err() != "forbidden" {
		t.Fatalf("**الكابتنُ غيّر الأجرة**: %s — والمنتظَر 403 forbidden", r)
	}
	var fee *int64
	var ver int64
	if err := h.Pool.QueryRow(ctxBG(), `SELECT custom_fee, quote_version FROM orders WHERE id = $1::uuid`, id).Scan(&fee, &ver); err != nil {
		t.Fatal(err)
	}
	if fee != nil || ver != 0 {
		t.Fatalf("**الردُّ حرّك الطلب**: أجرة %v نسخة %d", fee, ver)
	}
	// **وصفرٌ (لم يكتب أجرة) يوثّق أجرةَ المنطقة.**
	if r := h.POST("/api/v1/driver/orders/"+id+"/agree", drv.Token, map[string]any{"fee": 0, "step": "fee"}); r.Code >= 400 {
		t.Fatalf("التوثيقُ بلا أجرة: %s", r)
	}
	if o := ufeeOrder(t, h, id); o.fee != 175 {
		t.Fatalf("الأجرةُ بعد التوثيق %d — والمنتظَر ١٧٥", o.fee)
	}
	// **والمفتاحُ القديمُ لو بقي في القاعدة لا يفتح الباب.**
	h.Setting("delivery.custom_driver_may_change_fee", "true")
	id2, drv2 := ufeeCustom(t, h, w.md.dropLat, w.md.dropLng, true)
	if r := h.POST("/api/v1/driver/orders/"+id2+"/agree", drv2.Token, map[string]any{"fee": 400}); r.Code != http.StatusForbidden {
		t.Fatalf("**المفتاحُ القديمُ فتح الباب**: %s", r)
	}
}

// TestUFEE05_AdminOverrideIsFinal **أجرةُ الإدارة اليدويّةُ نهائيّة** — المنطقةُ لا تعيدها (البند ٥).
func TestUFEE05_AdminOverrideIsFinal(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "UFEE05", true)
	h.Setting("delivery.share_all", "35")
	b := z.w.body()
	b["recipient_phone"] = uniqPhone()
	id := waCreated(t, waPost(t, h, z.admin.Token, b))
	if r := h.POST("/api/v1/admin/orders/"+id+"/delivery-fee", z.admin.Token,
		map[string]any{"fee": 260, "reason": "اتّفاق الإدارة"}); r.Code != http.StatusOK {
		t.Fatalf("أجرةُ الإدارة: %s", r)
	}
	o := wzOrder(t, h, id)
	if o.fee != 260 || !o.manual {
		t.Fatalf("بعد أجرة الإدارة: %+v — والمنتظَر ٢٦٠ يدويّة", o)
	}
	// **وأجرةُ المنطقة تتبدّل بعدها — والطلبُ على أجرة الإدارة.**
	zfSetFee(t, h, z.w.md.z.ID, 90)
	if o := wzOrder(t, h, id); o.fee != 260 || !o.manual {
		t.Fatalf("**المنطقةُ أعادت أجرةَ الإدارة**: %+v", o)
	}
}

// TestUFEE06_ExistingOrderUnaffected **الطلبُ القائمُ لا يتبدّل** بتغيير المنطقة والافتراضيّة والحصّة (البند ٦).
func TestUFEE06_ExistingOrderUnaffected(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "منطقةُ UFEE06")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("stamp_card.enabled", "false")
	h.Setting("daily_card.enabled", "false")
	h.Setting("delivery.share_all", "35")
	zfSetFee(t, h, w.md.z.ID, 175)
	md := w.md.create(t, h, "recipient", uniq("ufee06"))
	wa := waEngineCreate(t, h, w.md.admin.ID, w.typed()).ID
	before := map[string]ufeeRow{md: ufeeOrder(t, h, md), wa: ufeeOrder(t, h, wa)}

	zfSetFee(t, h, w.md.z.ID, 400)
	h.Setting("delivery.fee", "777")
	h.Setting("delivery.share_all", "60")
	for id, b := range before {
		if a := ufeeOrder(t, h, id); a != b {
			t.Fatalf("**طلبٌ قائمٌ تبدّل**: %+v ⇒ %+v", b, a)
		}
	}
	// **والجديدُ بالقيم الجديدة.**
	if r := ufeeOrder(t, h, w.md.create(t, h, "recipient", uniq("ufee06n"))); r.fee != 400 || r.pct != 60 {
		t.Fatalf("الطلبُ الجديد: %+v — والمنتظَر ٤٠٠ و٦٠", r)
	}
}

// TestUFEE08_DeliveredInvariantsClean **طلبٌ عاديٌّ بالافتراضيّة ١٥٠ وحصّة ٣٥ يُسلَّم** — أجرُ الكابتن ٩٨
// في الدفتر، والثوابتُ الماليّةُ نظيفة (البند ٨).
func TestUFEE08_DeliveredInvariantsClean(t *testing.T) {
	h := New(t)
	treasury(t, h)
	waiverSettings(h)
	h.Setting("delivery.fee", "150")
	h.Setting("delivery.share_all", "35")
	base := financialBaseline(t, h, coFamilies...)
	item := h.NewItemFor(h.Factory().Merchant(), 1000)
	oid := ushrStandard(t, h, item)
	if r := ufeeOrder(t, h, oid); r.fee != 150 || r.driverFee != 98 || r.pct != 35 {
		t.Fatalf("الطلب: %+v — والمنتظَر ١٥٠ و٩٨ و٣٥", r)
	}
	deliverOrder(t, h, oid, h.driverOf(oid))
	if got := ledgerByRef(t, h, oid, "driver_earning"); got != 98 {
		t.Fatalf("أجرُ الكابتن في الدفتر %d — والمنتظَر ٩٨", got)
	}
	assertNewViolations(t, h, base, coFamilies...)
}

// TestUFEE09_MigrationSetsOneSource **الهجرةُ ٠٥٨٥: الافتراضيّةُ ١٥٠ والحصّةُ ٣٥، والمفاتيحُ القديمةُ محذوفة.**
// تُعاد في معاملةٍ تُلغى — فلا تمسّ خطَّ أساس الاختبار.
func TestUFEE09_MigrationSetsOneSource(t *testing.T) {
	h := New(t)
	raw, err := os.ReadFile("../migrate/migrations/0585_delivery_fee_one_source.sql")
	if err != nil {
		t.Fatalf("**الهجرةُ غائبة**: %v", err)
	}
	ctx := context.Background()
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	old := []string{"delivery.zone_fees_enabled", "delivery.share_unified", "delivery.share_standard",
		"delivery.share_merchant_mode", "delivery.merchant_fee", "delivery.whatsapp_base_fee",
		"delivery.by_distance", "delivery.custom_fee_source", "delivery.custom_driver_may_change_fee",
		"delivery.custom_fee_min"}
	for _, k := range old {
		if _, err := tx.Exec(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, '1'::jsonb)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, k); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE app_settings SET value = '500'::jsonb WHERE key IN ('delivery.fee', 'delivery.share_all')`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(raw)); err != nil {
		t.Fatalf("الهجرة: %v", err)
	}
	var fee, share string
	if err := tx.QueryRow(ctx, `SELECT
		(SELECT value::text FROM app_settings WHERE key = 'delivery.fee'),
		(SELECT value::text FROM app_settings WHERE key = 'delivery.share_all')`).Scan(&fee, &share); err != nil {
		t.Fatal(err)
	}
	if fee != "150" || share != "35" {
		t.Fatalf("**الافتراضيّة %s والحصّة %s** — والمنتظَر ١٥٠ و٣٥", fee, share)
	}
	var left int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM app_settings WHERE key = ANY($1)`, old).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("**بقي %d مفتاحٌ قديم**", left)
	}
}
