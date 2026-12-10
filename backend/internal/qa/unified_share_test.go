package qa

// ══════════════════════════════════════════════════════════════════════
// **حصّةٌ وحدةٌ للمنصّة من كلّ التوصيلات** (قرارُ المالك ٢٠٢٦-١٢-١٠)
// ══════════════════════════════════════════════════════════════════════
//
// «نسبة وحدة لكل أنواع التوصيل»: المفتاحُ `delivery.share_unified` شغّالاً ⇒ حصّةُ
// `delivery.share_all` (نسبةً أو مبلغاً) لكلّ نوع — العاديّ و«لدي توصيلة» وطلب الواتساب
// هنا، والمشترياتُ والأمانةُ في `orders/unified_share_test.go`. مطفأً ⇒ كلُّ نوعٍ بحصّته.
// **والحصّةُ تُلقَط على الطلب يومَ إنشائه** — فقلبُ المفتاح لا يمسّ طلباً قائماً.

import (
	"net/http"
	"testing"
)

// ushrOn **يشغّل الحصّةَ الموحّدة** بطريقةٍ وقيمة.
func ushrOn(h *Harness, mode, value string) {
	h.Setting("delivery.share_unified", "true")
	h.Setting("delivery.share_all_mode", `"`+mode+`"`)
	h.Setting("delivery.share_all", value)
}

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

// TestUSHR01_StandardOrderUsesUnifiedShare **الطلبُ العاديّ: الموحّدةُ نسبةً ثمّ مبلغاً، ومطفأً حصّتُه.**
//
//	حصّةُ العاديّ ١٠٪ · الموحّدةُ ٢٠٪ ⇒ السائقُ ٤٠٠ · الموحّدةُ ١٢٠ ثابتة ⇒ ٣٨٠ · مطفأً ⇒ ٤٥٠
func TestUSHR01_StandardOrderUsesUnifiedShare(t *testing.T) {
	h := New(t)
	h.oldScaleMoney()
	treasury(t, h)
	waiverSettings(h)
	h.Setting("delivery.share_standard", "10")
	h.Setting("delivery.share_standard_mode", `"percent"`)
	m := h.Factory().Merchant()
	item := h.NewItemFor(m, 1000)

	ushrOn(h, "percent", "20")
	if fee, df, pct, fixed := ushrMoney(t, h, ushrStandard(t, h, item)); fee != 500 || df != 400 || pct != 20 || fixed != 0 {
		t.Fatalf("**الموحّدةُ ٢٠٪**: أجرة %d سائق %d لقطة %d/%d — يُنتظر ٥٠٠ و٤٠٠ و٢٠/٠", fee, df, pct, fixed)
	}
	h.Setting("delivery.share_all_mode", `"fixed"`)
	h.Setting("delivery.share_all", "120")
	if _, df, pct, fixed := ushrMoney(t, h, ushrStandard(t, h, item)); df != 380 || pct != 0 || fixed != 120 {
		t.Fatalf("**الموحّدةُ ١٢٠ ثابتة**: سائق %d لقطة %d/%d — يُنتظر ٣٨٠ و٠/١٢٠", df, pct, fixed)
	}
	h.Setting("delivery.share_unified", "false")
	if _, df, pct, fixed := ushrMoney(t, h, ushrStandard(t, h, item)); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("**المفتاحُ مطفأ ⇒ حصّةُ العاديّ ١٠٪**: سائق %d لقطة %d/%d — يُنتظر ٤٥٠", df, pct, fixed)
	}
}

// TestUSHR02_MerchantDeliveryUsesUnifiedShare **«لدي توصيلة»: حصّتُها ١٠٪، والموحّدةُ تسبقها شغّالة.**
func TestUSHR02_MerchantDeliveryUsesUnifiedShare(t *testing.T) {
	h := New(t)
	m := newMDFx(t, h, "منطقةُ USHR-02")
	fundWallet(t, h, m.admin, m.fx.M.Owner.ID, 5000)

	ushrOn(h, "percent", "30")
	if fee, df, pct, _ := ushrMoney(t, h, m.create(t, h, "merchant", uniq("ushr02a"))); fee != 500 || df != 350 || pct != 30 {
		t.Fatalf("**الموحّدةُ ٣٠٪**: أجرة %d سائق %d لقطة %d — يُنتظر ٥٠٠ و٣٥٠ و٣٠", fee, df, pct)
	}
	h.Setting("delivery.share_all_mode", `"fixed"`)
	h.Setting("delivery.share_all", "75")
	if _, df, _, fixed := ushrMoney(t, h, m.create(t, h, "merchant", uniq("ushr02b"))); df != 425 || fixed != 75 {
		t.Fatalf("**الموحّدةُ ٧٥ ثابتة**: سائق %d لقطة %d — يُنتظر ٤٢٥ و٧٥", df, fixed)
	}
	h.Setting("delivery.share_unified", "false")
	if _, df, pct, fixed := ushrMoney(t, h, m.create(t, h, "merchant", uniq("ushr02c"))); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("**مطفأ ⇒ حصّةُ «لدي توصيلة» ١٠٪**: سائق %d لقطة %d/%d", df, pct, fixed)
	}
}

// TestUSHR03_WhatsAppOrderUsesUnifiedShare **طلبُ الواتساب: حصّتُه ١٠٪، والموحّدةُ تسبقها شغّالة.**
func TestUSHR03_WhatsAppOrderUsesUnifiedShare(t *testing.T) {
	h := New(t)
	w := newWAFx(t, h, "منطقةُ USHR-03")

	ushrOn(h, "percent", "40")
	c := waEngineCreate(t, h, w.md.admin.ID, w.typed())
	if fee, df, pct, _ := ushrMoney(t, h, c.ID); fee != 500 || df != 300 || pct != 40 {
		t.Fatalf("**الموحّدةُ ٤٠٪**: أجرة %d سائق %d لقطة %d — يُنتظر ٥٠٠ و٣٠٠ و٤٠", fee, df, pct)
	}
	h.Setting("delivery.share_all_mode", `"fixed"`)
	h.Setting("delivery.share_all", "60")
	c = waEngineCreate(t, h, w.md.admin.ID, w.typed())
	if _, df, _, fixed := ushrMoney(t, h, c.ID); df != 440 || fixed != 60 {
		t.Fatalf("**الموحّدةُ ٦٠ ثابتة**: سائق %d لقطة %d — يُنتظر ٤٤٠ و٦٠", df, fixed)
	}
	h.Setting("delivery.share_unified", "false")
	c = waEngineCreate(t, h, w.md.admin.ID, w.typed())
	if _, df, pct, fixed := ushrMoney(t, h, c.ID); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("**مطفأ ⇒ حصّةُ الواتساب ١٠٪**: سائق %d لقطة %d/%d", df, pct, fixed)
	}
}

// TestUSHR04_FlipDoesNotTouchExistingOrder **قلبُ المفتاح لا يمسّ طلباً قائماً** — لا لقطتَه
// ولا أجرَ سائقه عند التسليم، والثوابتُ الماليّةُ نظيفة.
func TestUSHR04_FlipDoesNotTouchExistingOrder(t *testing.T) {
	h := New(t)
	h.oldScaleMoney()
	treasury(t, h)
	waiverSettings(h)
	h.Setting("delivery.share_standard", "10")
	h.Setting("delivery.share_standard_mode", `"percent"`)
	base := financialBaseline(t, h, coFamilies...)
	m := h.Factory().Merchant()
	item := h.NewItemFor(m, 1000)

	oid := ushrStandard(t, h, item)
	if _, df, pct, fixed := ushrMoney(t, h, oid); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("قبل القلب: سائق %d لقطة %d/%d — يُنتظر ٤٥٠ و١٠/٠", df, pct, fixed)
	}

	ushrOn(h, "fixed", "200")
	if _, df, pct, fixed := ushrMoney(t, h, oid); df != 450 || pct != 10 || fixed != 0 {
		t.Fatalf("**قلبُ المفتاح بدّل طلباً قائماً**: سائق %d لقطة %d/%d", df, pct, fixed)
	}
	drv := h.driverOf(oid)
	deliverOrder(t, h, oid, drv)
	if got := ledgerByRef(t, h, oid, "driver_earning"); got != 450 {
		t.Fatalf("**أجرُ السائق عند التسليم %d — يُنتظر ٤٥٠ من اللقطة** لا من الموحّدة", got)
	}
	// **والطلبُ الجديدُ بعد القلب يأخذ الموحّدة.**
	if _, df, _, fixed := ushrMoney(t, h, ushrStandard(t, h, item)); df != 300 || fixed != 200 {
		t.Fatalf("الطلبُ الجديد بعد القلب: سائق %d لقطة %d — يُنتظر ٣٠٠ و٢٠٠", df, fixed)
	}
	assertNewViolations(t, h, base, coFamilies...)
}

// TestUSHR05_UnifiedShareCappedAt90 **حدُّ التسعين على الموحّدة كالخمسة** — والمبلغُ الثابتُ بلا سقف نسبة.
func TestUSHR05_UnifiedShareCappedAt90(t *testing.T) {
	h := New(t)
	admin := h.NewUser("admin")
	key := "delivery.share_all"
	// **ويُرجَع المفتاحُ بعد الاختبار** — `PUT` أدناه يكتبه في القاعدة.
	h.Setting("delivery.share_unified", "false")
	h.Setting(key+"_mode", `"percent"`)
	h.Setting(key, "10")
	res := h.Call("PUT", "/api/v1/admin/settings/"+key, admin.Token, map[string]any{"value": 95}, nil)
	if res.Code != http.StatusBadRequest || res.Err() != "platform_share_over_max" {
		t.Fatalf("نسبةُ ٩٥ ⇒ %s — والمنتظَرُ platform_share_over_max", res)
	}
	if res := h.Call("PUT", "/api/v1/admin/settings/"+key+"_mode", admin.Token, map[string]any{"value": "fixed"}, nil); res.Code != http.StatusOK {
		t.Fatalf("قلبُ الطريقة إلى مبلغ ⇒ %s", res)
	}
	if res := h.Call("PUT", "/api/v1/admin/settings/"+key, admin.Token, map[string]any{"value": 500}, nil); res.Code != http.StatusOK {
		t.Fatalf("مبلغٌ ثابتٌ ٥٠٠ ⇒ %s", res)
	}
	res = h.Call("PUT", "/api/v1/admin/settings/"+key+"_mode", admin.Token, map[string]any{"value": "percent"}, nil)
	if res.Code != http.StatusBadRequest || res.Err() != "platform_share_over_max" {
		t.Fatalf("قلبُ الطريقة إلى نسبة على ٥٠٠ ⇒ %s", res)
	}
	if res := h.Call("PUT", "/api/v1/admin/settings/delivery.share_unified", admin.Token, map[string]any{"value": true}, nil); res.Code != http.StatusOK {
		t.Fatalf("تشغيلُ المفتاح ⇒ %s", res)
	}
}

// TestUSHR06_MoneyExampleFollowsUnified **المثالُ الحيُّ في الإعدادات يتبع الموحّدةَ شغّالة.**
func TestUSHR06_MoneyExampleFollowsUnified(t *testing.T) {
	h := New(t)
	h.oldScaleMoney()
	admin := h.NewUser("admin")
	h.Setting("delivery.fee", "500")
	h.Setting("delivery.share_standard", "10")
	h.Setting("delivery.share_standard_mode", `"percent"`)
	ex := func() (driver, share int64) {
		r := h.GET("/api/v1/admin/settings/money-example?amount=500", admin.Token)
		if r.Code != http.StatusOK {
			t.Fatalf("المثال: %s", r)
		}
		return num(r.JSON()["driver_gets"]), num(r.JSON()["platform_fee_share"])
	}
	if d, s := ex(); d != 450 || s != 50 {
		t.Fatalf("مطفأ: السائق %d والحصّة %d — يُنتظر ٤٥٠ و٥٠", d, s)
	}
	ushrOn(h, "fixed", "120")
	if d, s := ex(); d != 380 || s != 120 {
		t.Fatalf("**الموحّدةُ ١٢٠ ثابتة**: السائق %d والحصّة %d — يُنتظر ٣٨٠ و١٢٠", d, s)
	}
}
