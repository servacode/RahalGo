package qa

// ══════════════════════════════════════════════════════════════════════
// **«اليوميّة» في صفحة الأرباح** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — `PDAY`
// ══════════════════════════════════════════════════════════════════════
//
// سطرٌ لكلّ يوم حساب (٩ ← ٩ بدمشق): حصّةُ المنصّة من أجور التوصيل · عمولاتُ المتاجر مع
// الهامش · مجموعُهما. **ومجموعُ المدّة = سطرا الكشف نفسِه** («عمولة المنصّة» و«حصّة التوصيل»).
//
// والطلباتُ تُنقل قيودُها إلى أيّامٍ قديمةٍ (قبل الإطلاق بسنين) لا يشاركها فيها غيرُها، فالأرقامُ لها وحدَها.

import (
	"net/http"
	"testing"
	"time"

	"github.com/servacode/rahalgo/backend/internal/orders"
)

// pdayDays **يومان قديمان لا يشاركها فيهما أحد** — مختلفان في كلّ تشغيل، فالقاعدةُ المشتركة
// لا تُراكم طلباتِ تشغيلٍ سابق في يومَي هذا التشغيل.
func pdayDays() (d0, d1, d2 string) {
	base := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(time.Now().UnixNano()%3000)*3)
	return base.Format("2006-01-02"), base.AddDate(0, 0, 1).Format("2006-01-02"), base.AddDate(0, 0, 2).Format("2006-01-02")
}

// pdayMove **ينقل قيودَ الطلب كلَّها وتسليمَه إلى لحظةٍ بدمشق**.
func pdayMove(t *testing.T, h *Harness, oid, damascus string) {
	t.Helper()
	if _, err := h.Pool.Exec(ctxBG(), `
		UPDATE wallet_transactions SET created_at = ($2::timestamp AT TIME ZONE 'Asia/Damascus')
		 WHERE ref = $1`, oid, damascus); err != nil {
		t.Fatalf("نقلُ القيود: %v", err)
	}
	if _, err := h.Pool.Exec(ctxBG(), `
		UPDATE orders SET delivered_at = ($2::timestamp AT TIME ZONE 'Asia/Damascus'),
		       closed_at = ($2::timestamp AT TIME ZONE 'Asia/Damascus')
		 WHERE id = $1::uuid`, oid, damascus); err != nil {
		t.Fatalf("نقلُ التسليم: %v", err)
	}
}

// pdayExpect **ما يُنتظر من أعمدة الطلبات مباشرةً** — حصّةُ التوصيل والعمولةُ مع الهامش.
func pdayExpect(t *testing.T, h *Harness, ids ...string) (delivery, commission int64) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT COALESCE(sum(o.delivery_fee + o.promo_delivery_waived - o.driver_fee), 0)::bigint,
		       COALESCE(sum(o.platform_commission + `+orders.OrderMarginSQL("o.id")+`
		         + COALESCE((SELECT sum(oi.offer_cut * oi.qty) FROM order_items oi
		                      WHERE oi.order_id = o.id AND oi.offer_borne_by = 'platform'), 0)), 0)::bigint
		FROM orders o WHERE o.id = ANY($1::uuid[])`, ids).Scan(&delivery, &commission); err != nil {
		t.Fatalf("المنتظر: %v", err)
	}
	return
}

func pdayDaily(t *testing.T, h *Harness, tok, from, to string) map[string]any {
	t.Helper()
	r := h.GET("/api/v1/admin/profits/daily?from="+from+"&to="+to, tok)
	if r.Code != http.StatusOK {
		t.Fatalf("اليوميّة: %s", r)
	}
	return r.JSON()
}

// pdayLines **سطرا الكشف** — عمولةُ المنصّة وحصّةُ التوصيل.
func pdayLines(t *testing.T, h *Harness, tok, from, to string) (delivery, commission int64) {
	t.Helper()
	r := h.GET("/api/v1/admin/profits?tab=platform&from="+from+"&to="+to, tok)
	if r.Code != http.StatusOK {
		t.Fatalf("الكشف: %s", r)
	}
	lines, _ := r.JSON()["lines"].([]any)
	for _, x := range lines {
		l, _ := x.(map[string]any)
		switch l["key"] {
		case "delivery_share":
			delivery = feeNum(l, "amount")
		case "commission":
			commission = feeNum(l, "amount")
		}
	}
	return
}

func pdayRow(d map[string]any, day string) map[string]any {
	days, _ := d["days"].([]any)
	for _, x := range days {
		if m, _ := x.(map[string]any); m != nil && m["day"] == day {
			return m
		}
	}
	return nil
}

// pdaySetup **ثلاثةُ طلباتٍ مسلّمة** على يومين: الأوّل ظهرَ D1، والثاني الساعة ٣ فجرَ D2
// (فهو من يوم حساب D1)، والثالث العاشرة صباحَ D2.
func pdaySetup(t *testing.T, h *Harness, pdayD1, pdayD2 string) (a, b, c string) {
	t.Helper()
	treasury(t, h)
	h.Setting("platform.day_start_hour", "9")
	// **حصّةٌ للمنصّة من الأجرة** — وإلّا كان سطرُ التوصيل صفراً لا يُثبت شيئاً.
	h.Setting("delivery.fee", "10000")
	h.Setting("delivery.share_standard", "20")
	h.Setting("delivery.share_standard_mode", `"percent"`)
	m := h.Factory().Merchant(Commission(10))
	item := h.NewItemPriced(m, 10_000, 11_000)
	a, b, c = placeAndDeliver(t, h, item), placeAndDeliver(t, h, item), placeAndDeliver(t, h, item)
	pdayMove(t, h, a, pdayD1+" 14:00")
	pdayMove(t, h, b, pdayD2+" 03:00")
	pdayMove(t, h, c, pdayD2+" 10:00")
	return
}

// TestPDAY01_SplitByAccountDay **كلُّ طلبٍ في يوم حسابه** — وما بين منتصف الليل والتاسعة لليوم السابق.
func TestPDAY01_SplitByAccountDay(t *testing.T) {
	h := New(t)
	d0, pdayD1, pdayD2 := pdayDays()
	a, b, c := pdaySetup(t, h, pdayD1, pdayD2)
	_, tok := capUserWithCaps(t, h, "finance.read")

	d := pdayDaily(t, h, tok, pdayD1, pdayD2)
	r1, r2 := pdayRow(d, pdayD1), pdayRow(d, pdayD2)
	if r1 == nil || r2 == nil {
		t.Fatalf("اليومان غير موجودين: %v", d["days"])
	}
	if days, _ := d["days"].([]any); len(days) != 2 || days[0].(map[string]any)["day"] != pdayD2 {
		t.Errorf("يُنتظر يومان والأحدثُ أوّلاً: %v", d["days"])
	}
	for _, x := range []struct {
		day  string
		row  map[string]any
		ids  []string
		nOrd int64
	}{{pdayD1, r1, []string{a, b}, 2}, {pdayD2, r2, []string{c}, 1}} {
		del, com := pdayExpect(t, h, x.ids...)
		if del <= 0 || com <= 0 {
			t.Fatalf("%s: منتظرٌ صفريّ (توصيل %d عمولة %d) — الطلبُ بلا ربح", x.day, del, com)
		}
		if feeNum(x.row, "orders") != x.nOrd || feeNum(x.row, "delivery_share") != del ||
			feeNum(x.row, "commission") != com || feeNum(x.row, "total") != del+com {
			t.Errorf("%s: %v — يُنتظر %d طلب، توصيل %d، عمولة %d، مجموع %d", x.day, x.row, x.nOrd, del, com, del+com)
		}
	}
	tot, _ := d["total"].(map[string]any)
	if feeNum(tot, "total") != feeNum(r1, "total")+feeNum(r2, "total") || feeNum(tot, "orders") != 3 {
		t.Errorf("المجموع %v — يُنتظر مجموعُ اليومين", tot)
	}

	// **والأيّامُ الصفريّة تظهر** في مدّةٍ محدودة — يومٌ قبلهما بلا حركة.
	z := pdayDaily(t, h, tok, d0, pdayD2)
	if days, _ := z["days"].([]any); len(days) != 3 || pdayRow(z, d0) == nil || feeNum(pdayRow(z, d0), "total") != 0 {
		t.Errorf("مدّةُ ثلاثة أيّام: %v — يُنتظر ٣ سطور أوّلُها صفريّ", z["days"])
	}
}

// TestPDAY02_TotalsEqualStatement **مجموعُ المدّة = سطرا الكشف** — يوماً يوماً وللمدّة كلّها.
func TestPDAY02_TotalsEqualStatement(t *testing.T) {
	h := New(t)
	_, pdayD1, pdayD2 := pdayDays()
	pdaySetup(t, h, pdayD1, pdayD2)
	_, tok := capUserWithCaps(t, h, "finance.read")

	for _, rg := range [][2]string{{pdayD1, pdayD1}, {pdayD2, pdayD2}, {pdayD1, pdayD2}, {"", ""}} {
		d := pdayDaily(t, h, tok, rg[0], rg[1])
		tot, _ := d["total"].(map[string]any)
		del, com := pdayLines(t, h, tok, rg[0], rg[1])
		if feeNum(tot, "delivery_share") != del || feeNum(tot, "commission") != com {
			t.Errorf("المدّة %v: اليوميّة %v — والكشف توصيل %d عمولة %d", rg, tot, del, com)
		}
		// ومجموعُ السطور = سطرُ المجموع.
		var sum int64
		days, _ := d["days"].([]any)
		for _, x := range days {
			sum += feeNum(x.(map[string]any), "total")
		}
		if sum != feeNum(tot, "total") {
			t.Errorf("المدّة %v: مجموعُ الأيّام %d ≠ سطرُ المجموع %d", rg, sum, feeNum(tot, "total"))
		}
	}
}

// TestPDAY03_NeedsFinanceRead **بقدرة صفحة الأرباح نفسِها** — ومن لا يقرأ المال يُردّ.
func TestPDAY03_NeedsFinanceRead(t *testing.T) {
	h := New(t)
	_, pdayD1, pdayD2 := pdayDays()
	_, tok := capUserWithCaps(t, h, "orders.read")
	if r := h.GET("/api/v1/admin/profits/daily?from="+pdayD1+"&to="+pdayD2, tok); r.Code != http.StatusForbidden {
		t.Errorf("بلا finance.read: %s — يُنتظر ٤٠٣", r)
	}
	_, ok := capUserWithCaps(t, h, "finance.read")
	if r := h.GET("/api/v1/admin/profits/daily?from="+pdayD1+"&to="+pdayD2, ok); r.Code != http.StatusOK {
		t.Errorf("بـfinance.read: %s — يُنتظر ٢٠٠", r)
	}
	if r := h.GET("/api/v1/admin/profits/daily?from="+pdayD2+"&to="+pdayD1, ok); r.Code < 400 {
		t.Errorf("مدّةٌ مقلوبة: %s — يُنتظر رفض", r)
	}
}
