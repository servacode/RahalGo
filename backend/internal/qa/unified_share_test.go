package qa

// ══════════════════════════════════════════════════════════════════════
// **حصّةٌ وحدةٌ للمنصّة من كلّ التوصيلات** (قرارُ المالك ٢٠٢٦-١٢-١٠، وصارت بلا مفتاح ٢٠٢٦-١٢-١١)
// ══════════════════════════════════════════════════════════════════════
//
// `delivery.share_all` نسبةً هي المصدرُ الوحيد لحصّة المنصّة من كلّ نوع — العاديّ و«لدي توصيلة»
// وطلب الواتساب هنا، والمشترياتُ والأمانةُ في `orders/unified_share_test.go`.
// **والحصّةُ تُلقَط على الطلب يومَ إنشائه** — فتغييرُها لا يمسّ طلباً قائماً.

import (
	"net/http"
	"testing"
)

// ushrMoney **أجرةُ الطلب وأجرُ السائق ولقطةُ الحصّة** كما كُتبت.
func ushrMoney(t *testing.T, h *Harness, oid string) (fee, driverFee, pct, fixed int64) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT delivery_fee + promo_delivery_waived, driver_fee,
		       snap_platform_delivery_percent, snap_platform_delivery_fixed
		  FROM orders WHERE id = $1::uuid`, oid).Scan(&fee, &driverFee, &pct, &fixed); err != nil {
		t.Fatalf("قراءةُ الطلب: %v", err)
	}
	return
}

// ushrStandard **طلبٌ عاديٌّ جديد** بأجرة ٥٠٠ — بزبونٍ جديدٍ لكلّ طلب.
func ushrStandard(t *testing.T, h *Harness, item *Item) string {
	t.Helper()
	cust := h.Customer()
	made := h.POSTKey("/api/v1/orders", cust.Token, uniq("ushr"), orderBody(item, 1))
	if made.Code >= 400 {
		t.Fatalf("إنشاءُ الطلب: %s", made)
	}
	oid, _ := made.JSON()["id"].(string)
	return oid
}

// TestUSHR01_StandardOrderUsesUnifiedShare **الطلبُ العاديّ بالحصّة الواحدة.**
//
//	٢٠٪ ⇒ السائقُ ٤٠٠ · ١٠٪ ⇒ ٤٥٠
func TestUSHR01_StandardOrderUsesUnifiedShare(t *testing.T) {
	h := New(t)
	h.oldScaleMoney()
	treasury(t, h)
	waiverSettings(h)
	m := h.Factory().Merchant()
	item := h.NewItemFor(m, 1000)

	h.Setting("delivery.share_all", "20")
	if fee, df, pct, fixed := ushrMoney(t, h, ushrStandard(t, h, item)); fee != 500 || df != 400 || pct != 20 || fixed != 0 {
		t.Fatalf("**الحصّةُ ٢٠٪**: أجرة %d سائق %d لقطة %d/%d — يُنتظر ٥٠٠ و٤٠٠ و٢٠/٠", fee, df, pct, fixed)
	}
	h.Setting("delivery.share_all", "10")
	if _, df, pct, fixed := ushrMoney(t, h, ushrStandard(t, h, item)); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("**الحصّةُ ١٠٪**: سائق %d لقطة %d/%d — يُنتظر ٤٥٠", df, pct, fixed)
	}
}

// TestUSHR02_MerchantDeliveryUsesUnifiedShare **«لدي توصيلة» بالحصّة الواحدة.**
func TestUSHR02_MerchantDeliveryUsesUnifiedShare(t *testing.T) {
	h := New(t)
	m := newMDFx(t, h, "منطقةُ USHR-02")
	fundWallet(t, h, m.admin, m.fx.M.Owner.ID, 5000)

	h.Setting("delivery.share_all", "30")
	if fee, df, pct, _ := ushrMoney(t, h, m.create(t, h, "merchant", uniq("ushr02a"))); fee != 500 || df != 350 || pct != 30 {
		t.Fatalf("**الحصّةُ ٣٠٪**: أجرة %d سائق %d لقطة %d — يُنتظر ٥٠٠ و٣٥٠ و٣٠", fee, df, pct)
	}
}

// TestUSHR03_WhatsAppOrderUsesUnifiedShare **طلبُ الواتساب بالحصّة الواحدة.**
func TestUSHR03_WhatsAppOrderUsesUnifiedShare(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "منطقةُ USHR-03")

	h.Setting("delivery.share_all", "40")
	c := waEngineCreate(t, h, w.md.admin.ID, w.typed())
	if fee, df, pct, _ := ushrMoney(t, h, c.ID); fee != 500 || df != 300 || pct != 40 {
		t.Fatalf("**الحصّةُ ٤٠٪**: أجرة %d سائق %d لقطة %d — يُنتظر ٥٠٠ و٣٠٠ و٤٠", fee, df, pct)
	}
}

// TestUSHR04_FlipDoesNotTouchExistingOrder **تغييرُ الحصّة لا يمسّ طلباً قائماً** — لا لقطتَه
// ولا أجرَ سائقه عند التسليم، والثوابتُ الماليّةُ نظيفة.
func TestUSHR04_FlipDoesNotTouchExistingOrder(t *testing.T) {
	h := New(t)
	h.oldScaleMoney()
	treasury(t, h)
	waiverSettings(h)
	h.Setting("delivery.share_all", "10")
	base := financialBaseline(t, h, coFamilies...)
	m := h.Factory().Merchant()
	item := h.NewItemFor(m, 1000)

	oid := ushrStandard(t, h, item)
	if _, df, pct, fixed := ushrMoney(t, h, oid); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("قبل التغيير: سائق %d لقطة %d/%d — يُنتظر ٤٥٠ و١٠/٠", df, pct, fixed)
	}

	h.Setting("delivery.share_all", "40")
	if _, df, pct, fixed := ushrMoney(t, h, oid); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("**تغييرُ الحصّة بدّل طلباً قائماً**: سائق %d لقطة %d/%d", df, pct, fixed)
	}
	drv := h.driverOf(oid)
	deliverOrder(t, h, oid, drv)
	if got := ledgerByRef(t, h, oid, "driver_earning"); got != 450 {
		t.Fatalf("**أجرُ السائق عند التسليم %d — يُنتظر ٤٥٠ من اللقطة**", got)
	}
	if _, df, pct, _ := ushrMoney(t, h, ushrStandard(t, h, item)); df != 300 || pct != 40 {
		t.Fatalf("الطلبُ الجديد بعد التغيير: سائق %d لقطة %d — يُنتظر ٣٠٠ و٤٠", df, pct)
	}
	assertNewViolations(t, h, base, coFamilies...)
}

// TestUSHR05_UnifiedShareCappedAt90 **حدُّ التسعين على الحصّة** — ومفاتيحُ الطريقة والمفتاحُ القديمُ لا تُكتب.
func TestUSHR05_UnifiedShareCappedAt90(t *testing.T) {
	h := New(t)
	admin := h.NewUser("admin")
	key := "delivery.share_all"
	h.Setting(key, "10")
	res := h.Call("PUT", "/api/v1/admin/settings/"+key, admin.Token, map[string]any{"value": 95}, nil)
	if res.Code != http.StatusBadRequest || res.Err() != "platform_share_over_max" {
		t.Fatalf("نسبةُ ٩٥ ⇒ %s — والمنتظَرُ platform_share_over_max", res)
	}
	if res := h.Call("PUT", "/api/v1/admin/settings/"+key, admin.Token, map[string]any{"value": 90}, nil); res.Code != http.StatusOK {
		t.Fatalf("نسبةُ ٩٠ ⇒ %s", res)
	}
	for _, gone := range []string{key + "_mode", "delivery.share_unified", "delivery.share_standard"} {
		if res := h.Call("PUT", "/api/v1/admin/settings/"+gone, admin.Token, map[string]any{"value": "fixed"}, nil); res.Code < 400 {
			t.Fatalf("**مفتاحٌ محذوف %s قُبل** ⇒ %s", gone, res)
		}
	}
}

// TestUSHR06_MoneyExampleFollowsUnified **المثالُ الحيُّ في الإعدادات يتبع الحصّة الواحدة.**
func TestUSHR06_MoneyExampleFollowsUnified(t *testing.T) {
	h := New(t)
	h.oldScaleMoney()
	admin := h.NewUser("admin")
	h.Setting("delivery.fee", "500")
	h.Setting("delivery.share_all", "10")
	ex := func() (driver, share int64) {
		r := h.GET("/api/v1/admin/settings/money-example?amount=500", admin.Token)
		if r.Code != http.StatusOK {
			t.Fatalf("المثال: %s", r)
		}
		return num(r.JSON()["driver_gets"]), num(r.JSON()["platform_fee_share"])
	}
	if d, s := ex(); d != 450 || s != 50 {
		t.Fatalf("١٠٪: السائق %d والحصّة %d — يُنتظر ٤٥٠ و٥٠", d, s)
	}
	h.Setting("delivery.share_all", "24")
	if d, s := ex(); d != 380 || s != 120 {
		t.Fatalf("**٢٤٪**: السائق %d والحصّة %d — يُنتظر ٣٨٠ و١٢٠", d, s)
	}
}
