package qa

// ══════════════════════════════════════════════════════════════════════
// **أجرةُ المنطقة و«صاروا طلبين»** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — `ZFEE`
// ══════════════════════════════════════════════════════════════════════
//
// «منطقة قريبة ١٥٠ وبعيدة ٢٠٠، والطلب من متجرين ٢٥٠ و٣٠٠». المفتاحُ (`delivery.zone_fees_enabled`)
// مطفأً لا يتبدّل رقم؛ مشتعلاً أجرةُ الطلب الجديد أجرةُ منطقة نقطة التسليم، والأرخصُ عند التداخل.
// و«صاروا طلبين» من الكابتن تنتظر الإدارة، ومن موظّف الواتساب تقع فوراً.

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/servacode/rahalgo/backend/internal/notify"
)

const (
	zfFarLat = zovLat + 0.03 // ~٣٫٣ كم شمالاً — منطقةٌ لا تتداخل مع القريبة
)

func zfSetFee(t *testing.T, h *Harness, zoneID string, fee int64) {
	t.Helper()
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE delivery_zones SET zone_fee = $2 WHERE id = $1::uuid`, zoneID, fee); err != nil {
		t.Fatalf("أجرةُ المنطقة: %v", err)
	}
}

func zfOrder(t *testing.T, h *Harness, id string) (fee, waived, split int64, manual bool) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), `SELECT delivery_fee, promo_delivery_waived, split_fee, fee_manual
		FROM orders WHERE id = $1::uuid`, id).Scan(&fee, &waived, &split, &manual); err != nil {
		t.Fatalf("قراءةُ الطلب: %v", err)
	}
	return
}

// zfStandard **حيّان: القريبةُ ١٥٠ والبعيدةُ ٢٠٠، والأجرةُ العامّة ٤٠٠.**
func zfStandard(t *testing.T, h *Harness) (near, far zoneFx) {
	t.Helper()
	ordersOpen(t, h)
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("delivery.fee", "400")
	h.Setting("delivery.by_distance", "false")
	near = newZone(t, h, "ZFEE-قريبة", zovLat, zovLng)
	far = newZone(t, h, "ZFEE-بعيدة", zfFarLat, zovLng)
	keepActiveZones(t, h, near.ID, far.ID)
	zfSetFee(t, h, near.ID, 150)
	zfSetFee(t, h, far.ID, 200)
	return
}

func zfQuote(t *testing.T, h *Harness, tok string, it *Item, lat, lng float64) Res {
	t.Helper()
	return h.POST("/api/v1/public/quote", tok, map[string]any{
		"items": []map[string]any{{"menu_item_id": it.ID, "qty": 1}}, "lat": lat, "lng": lng,
	})
}

func zfCreate(t *testing.T, h *Harness, tok string, it *Item, lat, lng float64) string {
	t.Helper()
	r := h.POSTKey("/api/v1/orders", tok, uniq("zfee"), zoneBody(it, lat, lng))
	if r.Code >= 400 {
		t.Fatalf("الإنشاء: %d / %s", r.Code, r.Err())
	}
	id, _ := r.JSON()["id"].(string)
	return id
}

// TestZFEE01_NearFarOverlapSwitchOutside **قريبة ١٥٠ · بعيدة ٢٠٠ · التداخلُ الأرخص · المطفأُ أجرةُ اليوم ·
// خارجَ المناطق يُردّ · والطلبُ القديمُ لا يتبدّل.**
func TestZFEE01_NearFarOverlapSwitchOutside(t *testing.T) {
	h := New(t)
	near, _ := zfStandard(t, h)
	u := h.Customer()
	it := h.NewItem(900)

	// ── المفتاحُ مطفأ: أجرةُ اليوم ──────────────────────────────────
	h.Setting("delivery.zone_fees_enabled", "false")
	old := zfCreate(t, h, h.Customer().Token, it, zovLat, zovLng)
	if fee, _, _, _ := zfOrder(t, h, old); fee != 400 {
		t.Fatalf("**المفتاحُ مطفأٌ والأجرةُ %d** — والمنتظَر أجرةُ اليوم 400", fee)
	}

	h.Setting("delivery.zone_fees_enabled", "true")
	// ── القريبةُ والبعيدة ───────────────────────────────────────────
	if q := zfQuote(t, h, u.Token, it, zovLat, zovLng); q.JSON()["base_fee"] != float64(150) {
		t.Fatalf("تسعيرةُ القريبة: %s — والمنتظَر 150", q)
	}
	if fee, _, _, _ := zfOrder(t, h, zfCreate(t, h, h.Customer().Token, it, zovLat, zovLng)); fee != 150 {
		t.Fatalf("طلبُ القريبة بأجرة %d — والمنتظَر 150", fee)
	}
	if fee, _, _, _ := zfOrder(t, h, zfCreate(t, h, h.Customer().Token, it, zfFarLat, zovLng)); fee != 200 {
		t.Fatalf("طلبُ البعيدة بأجرة %d — والمنتظَر 200", fee)
	}
	// ── التداخل: الأرخصُ يفوز، والمنطقةُ بلا أجرةٍ لا تُحسب ──────────────
	over := newZone(t, h, "ZFEE-متداخلة", zovLat2, zovLng)
	zero := newZone(t, h, "ZFEE-بلا-أجرة", zovLat, zovLng)
	keepActiveZones(t, h, near.ID, over.ID, zero.ID)
	zfSetFee(t, h, over.ID, 120)
	if fee, _, _, _ := zfOrder(t, h, zfCreate(t, h, h.Customer().Token, it, zovLat, zovLng)); fee != 120 {
		t.Fatalf("**التداخلُ أخذ %d** — والمنتظَر الأرخص 120", fee)
	}
	// ── خارجَ كلّ منطقة: يُردّ كما اليوم (البعيدةُ أُطفئت فنقطتُها خارجَ التغطية) ──
	if r := h.POSTKey("/api/v1/orders", h.Customer().Token, uniq("zfout"), zoneBody(it, zfFarLat, zovLng)); r.Err() != "out_of_zone" {
		t.Fatalf("خارجَ المناطق: %d / %s — والمنتظَر out_of_zone", r.Code, r.Err())
	}
	// ── والطلبُ القديمُ كما هو ──────────────────────────────────────────
	if fee, _, _, _ := zfOrder(t, h, old); fee != 400 {
		t.Fatalf("**الطلبُ القديمُ تبدّلت أجرتُه إلى %d**", fee)
	}
	// ── وكلُّ المناطق بلا أجرة: أجرةُ اليوم رغم المفتاح ───────────────────
	zfSetFee(t, h, near.ID, 0)
	zfSetFee(t, h, over.ID, 0)
	if fee, _, _, _ := zfOrder(t, h, zfCreate(t, h, h.Customer().Token, it, zovLat, zovLng)); fee != 400 {
		t.Fatalf("منطقةٌ بلا أجرة: %d — والمنتظَر 400", fee)
	}
}

// TestZFEE02_TwoStoresKeepExtra **المتجرُ الثاني يُضاف فوق أجرة المنطقة كما اليوم** — ١٥٠ + ١٠٠.
func TestZFEE02_TwoStoresKeepExtra(t *testing.T) {
	h := New(t)
	zfStandard(t, h)
	h.Setting("delivery.zone_fees_enabled", "true")
	h.Setting("orders.max_sources", "2")
	h.Setting("orders.extra_source_fee", "100")
	h.Setting("orders.source_proximity_m", "0")
	h.Setting("orders.source_mid_percent", "0")
	h.Setting("orders.source_far_percent", "0")
	u := h.Customer()
	a, b := h.NewItem(1000), h.NewItem(1000)
	for i, it := range []*Item{a, b} {
		if _, err := h.Pool.Exec(ctxBG(), `UPDATE merchants SET location = ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography
			WHERE id = $1::uuid`, it.MerchantID, zovLat+0.002*float64(i+1), zovLng); err != nil {
			t.Fatal(err)
		}
	}
	r := h.POST("/api/v1/public/quote", u.Token, map[string]any{
		"items": []map[string]any{{"menu_item_id": a.ID, "qty": 1}, {"menu_item_id": b.ID, "qty": 1}},
		"lat":   zovLat, "lng": zovLng,
	})
	if r.Code >= 400 || r.JSON()["base_fee"] != float64(150) || r.JSON()["sources_fee"] != float64(100) {
		t.Fatalf("متجران: %s — والمنتظَر أساس 150 وزيادة 100", r)
	}
}

// TestZFEE03_CustomAndMerchantDelivery **الشراءُ الخاصّ و«لدي توصيلة» بأجرة المنطقة.**
func TestZFEE03_CustomAndMerchantDelivery(t *testing.T) {
	h := New(t)
	m := newMDFx(t, h, "ZFEE03-منطقة")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("stamp_card.enabled", "false")
	h.Setting("daily_card.enabled", "false")
	zfSetFee(t, h, m.z.ID, 150)

	// مطفأ: أجرةُ «لدي توصيلة» من الإعدادات (٥٠٠).
	h.Setting("delivery.zone_fees_enabled", "false")
	if fee, _, _, _ := zfOrder(t, h, m.create(t, h, "recipient", uniq("zf3off"))); fee != 500 {
		t.Fatalf("مطفأ: «لدي توصيلة» بأجرة %d — والمنتظَر 500", fee)
	}
	h.Setting("delivery.zone_fees_enabled", "true")
	if fee, _, _, _ := zfOrder(t, h, m.create(t, h, "recipient", uniq("zf3on"))); fee != 150 {
		t.Fatalf("«لدي توصيلة» بأجرة %d — والمنتظَر أجرةُ المنطقة 150", fee)
	}
	// الشراءُ الخاصّ: لقطةُ أجرة المنصّة أجرةُ المنطقة.
	h.Setting("launch.customer_custom_orders", "true")
	r := h.POSTKey("/api/v1/orders/custom", h.Customer().Token, uniq("zf3c"), zoneCustomBody(m.dropLat, m.dropLng))
	if r.Code >= 400 {
		t.Fatalf("الخاصّ: %d / %s", r.Code, r.Err())
	}
	id, _ := r.JSON()["id"].(string)
	var snap *int64
	var source string
	if err := h.Pool.QueryRow(ctxBG(), `SELECT custom_fee_snapshot, custom_fee_source FROM orders WHERE id = $1::uuid`,
		id).Scan(&snap, &source); err != nil {
		t.Fatal(err)
	}
	if snap == nil || *snap != 150 || source != "admin_defined" {
		t.Fatalf("الخاصّ: لقطة %v ومصدر %q — والمنتظَر 150 وadmin_defined", snap, source)
	}
}

// TestZFEE04_StampCardWaivesZoneFee **بطاقةُ الختم تُعفي من أجرة المنطقة** — الكابتنُ بحصّته منها.
func TestZFEE04_StampCardWaivesZoneFee(t *testing.T) {
	h := New(t)
	m := newMDFx(t, h, "ZFEE04-منطقة")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("stamp_card.enabled", "true")
	h.Setting("stamp_card.size", "1")
	h.Setting("daily_card.enabled", "false")
	h.Setting("delivery.zone_fees_enabled", "true")
	zfSetFee(t, h, m.z.ID, 150)

	id, drv := mdmCreate(t, h, m, "recipient", "", "zf4a")
	mdDriveTo(t, h, id, drv, "at_dropoff")
	mdmDeliver(t, h, id, drv)
	free, _ := mdmCreate(t, h, m, "recipient", "", "zf4b")
	var fee, waived, driverFee int64
	if err := h.Pool.QueryRow(ctxBG(), `SELECT delivery_fee, promo_delivery_waived, driver_fee FROM orders WHERE id = $1`,
		free).Scan(&fee, &waived, &driverFee); err != nil {
		t.Fatal(err)
	}
	if fee != 0 || waived != 150 || driverFee != 135 {
		t.Fatalf("الجائزة: أجرة %d · معفى %d · الكابتن %d — والمنتظَر 0 · 150 · 135", fee, waived, driverFee)
	}
}

// TestZFEE05_FreeDeliveryWaivesZoneFee **عرضُ التوصيل المجانيّ يُعفي من أجرة المنطقة.**
func TestZFEE05_FreeDeliveryWaivesZoneFee(t *testing.T) {
	h := New(t)
	zfStandard(t, h)
	h.Setting("delivery.zone_fees_enabled", "true")
	t.Cleanup(func() { _, _ = h.Pool.Exec(ctxBG(), `DELETE FROM free_delivery_campaigns`) })
	now := time.Now().UTC()
	if _, err := h.Pool.Exec(ctxBG(), `INSERT INTO free_delivery_campaigns (active, starts_at, ends_at, kinds)
		VALUES (true, $1, $2, ARRAY['standard'])`, now.Add(-time.Hour), now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	id := zfCreate(t, h, h.Customer().Token, h.NewItem(900), zovLat, zovLng)
	if fee, waived, _, _ := zfOrder(t, h, id); fee != 0 || waived != 150 {
		t.Fatalf("العرض: أجرة %d ومعفى %d — والمنتظَر 0 و150", fee, waived)
	}
}

// zfBot **رسائلُ الواتساب الخارجة.**
func zfBot(t *testing.T, h *Harness) *wbBot {
	t.Helper()
	bot := &wbBot{}
	h.API.SetMerchantNotifier(bot)
	t.Cleanup(func() { h.API.SetMerchantNotifier(nil) })
	return bot
}

func zfSent(bot *wbBot, text string) bool {
	bot.mu.Lock()
	defer bot.mu.Unlock()
	for _, s := range bot.sent {
		if strings.HasSuffix(s, "|"+text) {
			return true
		}
	}
	return false
}

// zfWA **طلبُ واتسابٍ برقمٍ فريد** — وبلا موقعٍ إن طُلب (بلا أجرة: ينتظر موقعَ الزبون).
//
// **و`withPoint`: الزبونُ بعث موقعَه** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — دبّوسُ الموظّف لا يحدّد الأجرة، فيُكتب
// موقعُ الزبون بعد الإنشاء كما يصل من الواتساب، فتُحسب أجرتُه وينزل.
func zfWA(t *testing.T, h *Harness, w waFx, phone string, withPoint bool) string {
	t.Helper()
	b := w.body()
	b["recipient_phone"] = phone
	if !withPoint {
		delete(b, "lat")
		delete(b, "lng")
	}
	id := waCreated(t, waPost(t, h, w.md.admin.Token, b))
	if withPoint {
		if ok, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id, w.md.dropLat, w.md.dropLng); err != nil || !ok {
			t.Fatalf("موقعُ الزبون: %v %v", ok, err)
		}
	}
	return id
}

// TestZFEE06_WhatsAppFeeBeforeAfterLocation **طلبُ الواتساب بأجرةٍ مؤقّتةٍ ينتظر حتّى يصل الموقع، ثمّ أجرةُ
// المنطقة ورسالتُها أوّلَ مرّة — والأجرةُ اليدويّة لا تتبدّل** (قرارُ المالك ٢٠٢٦-١٢-٠٩؛ تفصيلُه في `WAZF`).
func TestZFEE06_WhatsAppFeeBeforeAfterLocation(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "ZFEE06-منطقة")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("delivery.zone_fees_enabled", "true")
	zfSetFee(t, h, w.md.z.ID, 150)
	bot := zfBot(t, h)

	// بالموقع من البداية: أجرةُ المنطقة.
	if fee, _, _, _ := zfOrder(t, h, zfWA(t, h, w, uniqPhone(), true)); fee != 150 {
		t.Fatalf("واتساب بالموقع: %d — والمنتظَر 150", fee)
	}
	// بلا موقع: أجرةُ اليوم (٥٠٠) مؤقّتةً حتّى يصل.
	id := zfWA(t, h, w, uniqPhone(), false)
	if fee, _, _, _ := zfOrder(t, h, id); fee != 500 {
		t.Fatalf("واتساب قبل الموقع: %d — والمنتظَر 500", fee)
	}
	var number int64
	_ = h.Pool.QueryRow(ctxBG(), `SELECT number FROM orders WHERE id = $1::uuid`, id).Scan(&number)
	if ok, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id, w.md.dropLat, w.md.dropLng); err != nil || !ok {
		t.Fatalf("وصولُ الموقع: %v %v", ok, err)
	}
	fee, _, _, manual := zfOrder(t, h, id)
	if fee != 150 || manual {
		t.Fatalf("بعد الموقع: أجرة %d يدويّة %v — والمنتظَر 150 وغيرُ يدويّة", fee, manual)
	}
	if !zfSent(bot, "وصل الموقع ✅ أجرة التوصيل لطلبك رقم #"+itoa64(number)+": 150 ل.س.") {
		t.Fatalf("**رسالةُ الزبون لم تُرسَل**: %v", bot.sent)
	}

	// الأجرةُ اليدويّة (المكتوبةُ بالنموذج) لا تتبدّل بالموقع.
	b := w.body()
	b["recipient_phone"] = uniqPhone()
	delete(b, "lat")
	delete(b, "lng")
	b["fee"] = 500
	id2 := waCreated(t, waPost(t, h, w.md.admin.Token, b))
	if _, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id2, w.md.dropLat, w.md.dropLng); err != nil {
		t.Fatal(err)
	}
	if fee, _, _, _ := zfOrder(t, h, id2); fee != 500 {
		t.Fatalf("**الأجرةُ اليدويّة تبدّلت إلى %d**", fee)
	}
}

// TestZFEE07_CaptainSplitApproveRejectRevert **الكابتنُ يطلب ⇐ لا تتبدّل حتّى توافق الإدارة ⇐ ١٥٠+١٠٠،
// و«رجع طلب واحد» فوراً، والرفضُ لا يمسّ، والأجرةُ اليدويّة تُردّ.**
func TestZFEE07_CaptainSplitApproveRejectRevert(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "ZFEE07-منطقة")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("delivery.zone_fees_enabled", "true")
	h.Setting("orders.extra_source_fee", "100")
	h.Setting("orders.source_mid_percent", "0")
	h.Setting("drivers.split_request_build", "33")
	zfSetFee(t, h, w.md.z.ID, 150)
	bot := zfBot(t, h)

	id := zfWA(t, h, w, uniqPhone(), true)
	drv := h.driverOf(id)
	hdr := pcommHeaders(33)
	url := "/api/v1/driver/orders/" + id + "/split"
	admin := w.md.admin.Token

	reqID := func() string {
		r := h.POST(url, drv.Token, map[string]any{})
		if r.Code != http.StatusOK {
			t.Fatalf("طلبُ الكابتن: %d / %s", r.Code, r.Err())
		}
		req, _ := r.JSON()["request"].(map[string]any)
		rid, _ := req["id"].(string)
		if rid == "" {
			t.Fatalf("لا معرّف: %s", r)
		}
		return rid
	}

	rid := reqID()
	if fee, _, _, _ := zfOrder(t, h, id); fee != 150 {
		t.Fatalf("**الأجرةُ تبدّلت قبل الموافقة**: %d", fee)
	}
	// الكابتنُ يرى حاله بنسخته.
	if l := h.Call("GET", "/api/v1/driver/orders", drv.Token, nil, hdr); !strings.Contains(l.String(), `"pending":true`) {
		t.Fatalf("حالُ الطلب عند الكابتن: %s", l)
	}
	if l := h.GET("/api/v1/admin/split-requests", admin); !strings.Contains(l.String(), rid) {
		t.Fatalf("صفحةُ الطلبات: %s", l)
	}
	if r := h.POST("/api/v1/admin/split-requests/"+rid+"/approve", admin, map[string]any{}); r.Code != http.StatusOK {
		t.Fatalf("الموافقة: %d / %s", r.Code, r.Err())
	}
	if fee, _, split, manual := zfOrder(t, h, id); fee != 250 || split != 100 || manual {
		t.Fatalf("بعد الموافقة: أجرة %d زيادة %d يدويّة %v — والمنتظَر 250 و100 وغيرُ يدويّة", fee, split, manual)
	}
	if !zfSent(bot, "صارت الأجرة 250 ليرة") {
		t.Fatalf("رسالةُ الزبون بعد الموافقة: %v", bot.sent)
	}
	// «رجع طلب واحد» فوراً بلا موافقة.
	if r := h.Call("DELETE", url, drv.Token, nil, hdr); r.Code != http.StatusOK {
		t.Fatalf("الرجوع: %d / %s", r.Code, r.Err())
	}
	if fee, _, split, _ := zfOrder(t, h, id); fee != 150 || split != 0 {
		t.Fatalf("بعد الرجوع: %d / %d — والمنتظَر 150 / 0", fee, split)
	}
	// الرفضُ لا يمسّ الأجرة.
	rid = reqID()
	if r := h.POST("/api/v1/admin/split-requests/"+rid+"/reject", admin, map[string]any{"note": "طلب واحد"}); r.Code != http.StatusOK {
		t.Fatalf("الرفض: %d / %s", r.Code, r.Err())
	}
	if fee, _, _, _ := zfOrder(t, h, id); fee != 150 {
		t.Fatalf("**الرفضُ بدّل الأجرة**: %d", fee)
	}
	// الأجرةُ اليدويّة تُردّ من أوّلها.
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET fee_manual = true WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if r := h.POST(url, drv.Token, map[string]any{}); r.Err() != "fee_manual_locked" {
		t.Fatalf("اليدويّة: %d / %s — والمنتظَر fee_manual_locked", r.Code, r.Err())
	}
}

// TestZFEE08_WhatsAppStaffCommand **الموظّفُ يكتب «صاروا طلبين»/«طلب واحد» بمحادثة الزبون ⇐ تقع فوراً
// ورسالةُ الأجرة تصل؛ وطلبان مفتوحان أو طلبٌ مسلَّمٌ ⇐ لا شيء.**
func TestZFEE08_WhatsAppStaffCommand(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "ZFEE08-منطقة")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	h.Setting("delivery.zone_fees_enabled", "true")
	h.Setting("orders.extra_source_fee", "100")
	h.Setting("orders.source_mid_percent", "0")
	zfSetFee(t, h, w.md.z.ID, 150)
	bot := zfBot(t, h)

	phone := uniqPhone()
	id := zfWA(t, h, w, phone, true)
	var stored string
	if err := h.Pool.QueryRow(ctxBG(), `SELECT recipient_phone FROM orders WHERE id = $1::uuid`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	staff := func(text string) {
		h.API.HandleWABotMenu(context.Background(), notify.MenuInbound{From: stored, Kind: notify.MenuText, Text: text, Outgoing: true})
	}

	staff("صاروا طلبين")
	if fee, _, split, _ := zfOrder(t, h, id); fee != 250 || split != 100 {
		t.Fatalf("«صاروا طلبين»: %d / %d — والمنتظَر 250 / 100", fee, split)
	}
	if !zfSent(bot, "صارت الأجرة 250 ليرة") {
		t.Fatalf("رسالةُ الزبون: %v", bot.sent)
	}
	staff("طلب واحد")
	if fee, _, split, _ := zfOrder(t, h, id); fee != 150 || split != 0 {
		t.Fatalf("«طلب واحد»: %d / %d — والمنتظَر 150 / 0", fee, split)
	}
	if !zfSent(bot, "صارت الأجرة 150 ليرة") {
		t.Fatalf("رسالةُ الرجوع: %v", bot.sent)
	}
	staff("صارو طلبين")
	if fee, _, _, _ := zfOrder(t, h, id); fee != 250 {
		t.Fatalf("«صارو طلبين»: %d — والمنتظَر 250", fee)
	}
	staff("طلب واحد")

	// الأجرةُ اليدويّة: لا شيء.
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET fee_manual = true WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	staff("صاروا طلبين")
	if fee, _, _, _ := zfOrder(t, h, id); fee != 150 {
		t.Fatalf("**اليدويّةُ تبدّلت**: %d", fee)
	}
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET fee_manual = false WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}

	// طلبان مفتوحان لنفس الرقم: لا شيء.
	id2 := zfWA(t, h, w, phone, true)
	staff("صاروا طلبين")
	for _, x := range []string{id, id2} {
		if fee, _, _, _ := zfOrder(t, h, x); fee != 150 {
			t.Fatalf("**طلبان مفتوحان وتبدّلت أجرة**: %d", fee)
		}
	}

	// بعد التسليم: لا شيء.
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET status = 'delivered', delivered_at = now()
		WHERE id = ANY($1::uuid[])`, []string{id, id2}); err != nil {
		t.Fatal(err)
	}
	staff("صاروا طلبين")
	if fee, _, _, _ := zfOrder(t, h, id); fee != 150 {
		t.Fatalf("**طلبٌ مسلَّمٌ تبدّلت أجرتُه**: %d", fee)
	}
}
