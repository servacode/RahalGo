package qa

// ══════════════════════════════════════════════════════════════════════
// **حصّةُ المنصّة وعددُ الطلبات لكلّ كابتن** (قرارُ المالك ٢٠٢٦-١٢-١٠) — `PCAP`
// ══════════════════════════════════════════════════════════════════════
//
// عمودان في تبويب الكباتن بصفحة الأرباح: «حصة المنصة» = `delivery_fee + promo_delivery_waived
// − driver_fee` لطلباته المسلّمة، و«عدد الطلبات». **والطلبُ في مدّة آخر قيد ربحٍ له** كالكشف
// واليوميّة — **فمجموعُ العمود على الكباتن = سطرُ «حصّة التوصيل» في كشف المدّة نفسِها.**
//
// والقيودُ تُنقل إلى أيّامٍ قديمةٍ لا يشاركها فيها غيرُها (`pdayDays`)، فالأرقامُ لها وحدَها.

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"
)

// pcapDeliver **طلبٌ مسلّمٌ بيد كابتنٍ معيّن** — لا بكابتنٍ جديدٍ لكلّ طلب.
func pcapDeliver(t *testing.T, h *Harness, item *Item, drv *User) string {
	t.Helper()
	made := h.POSTKey("/api/v1/orders", h.Customer().Token, uniq("k"), orderBody(item, 2))
	if made.Code >= 400 {
		t.Fatalf("إنشاءُ الطلب: %s", made)
	}
	oid, _ := made.JSON()["id"].(string)
	if _, err := h.Pool.Exec(ctxBG(), `
		UPDATE orders SET driver_id = $2::uuid, status = 'assigned' WHERE id = $1::uuid`, oid, drv.ID); err != nil {
		t.Fatalf("إسنادُ الكابتن: %v", err)
	}
	deliverOrder(t, h, oid, drv)
	return oid
}

// pcapCell عمودٌ في سطر كابتن.
type pcapCell struct{ share, n int64 }

// pcapTab **تبويبُ الكباتن كلُّه** — كلُّ الصفحات، والقيمتان الجديدتان لكلّ كابتن.
func pcapTab(t *testing.T, h *Harness, tok, from, to string) map[string]pcapCell {
	t.Helper()
	out := map[string]pcapCell{}
	seen := 0
	for p := 1; p < 50; p++ {
		qs := url.Values{"tab": {"drivers"}, "from": {from}, "to": {to}, "page": {strconv.Itoa(p)}, "per_page": {"100"}}
		r := h.GET("/api/v1/admin/profits?"+qs.Encode(), tok)
		if r.Code != http.StatusOK {
			t.Fatalf("تبويبُ الكباتن: %s", r)
		}
		j := r.JSON()
		cols, _ := j["columns"].([]any)
		si, ni := -1, -1
		for i, c := range cols {
			switch c {
			case "platform_share":
				si = i
			case "orders":
				ni = i
			}
		}
		if si < 0 || ni < 0 {
			t.Fatalf("العمودان غائبان: %v", cols)
		}
		rows, _ := j["rows"].([]any)
		for _, x := range rows {
			m, _ := x.(map[string]any)
			v, _ := m["values"].([]any)
			f := func(i int) int64 { n, _ := v[i].(float64); return int64(n) }
			out[m["user_id"].(string)] = pcapCell{f(si), f(ni)}
		}
		seen += len(rows)
		if total, _ := j["total"].(float64); seen >= int(total) || len(rows) == 0 {
			break
		}
	}
	return out
}

// pcapSetup **كابتنان وأربعةُ طلبات** على ثلاثة أيّام:
//
//	A: a ظهرَ D1 · b العاشرةَ صباحَ D2
//	B: c الساعة ٣ فجرَ D2 (فهو من يوم حساب D1) · d العاشرةَ صباحَ D3
func pcapSetup(t *testing.T, h *Harness) (d1, d2, d3 string, capA, capB *User, a, b, c, d string) {
	t.Helper()
	_, d1, d2 = pdayDays()
	t2, _ := time.Parse("2006-01-02", d2)
	d3 = t2.AddDate(0, 0, 1).Format("2006-01-02")
	treasury(t, h)
	h.Setting("platform.day_start_hour", "9")
	h.Setting("delivery.fee", "10000")
	h.Setting("delivery.share_standard", "20")
	h.Setting("delivery.share_standard_mode", `"percent"`)
	m := h.Factory().Merchant(Commission(10))
	item := h.NewItemPriced(m, 10_000, 11_000)
	capA, capB = h.NewUser("driver"), h.NewUser("driver")
	a, b = pcapDeliver(t, h, item, capA), pcapDeliver(t, h, item, capA)
	c, d = pcapDeliver(t, h, item, capB), pcapDeliver(t, h, item, capB)
	pdayMove(t, h, a, d1+" 14:00")
	pdayMove(t, h, b, d2+" 10:00")
	pdayMove(t, h, c, d2+" 03:00")
	pdayMove(t, h, d, d3+" 10:00")
	return
}

// TestPCAP01_PerCaptainShareAndCount **لكلّ كابتن حصّةُ المنصّة من طلباته في المدّة وعددُها**
// — والطلبُ بين منتصف الليل والتاسعة ليوم الحساب السابق.
func TestPCAP01_PerCaptainShareAndCount(t *testing.T) {
	h := New(t)
	d1, d2, d3, capA, capB, a, b, c, d := pcapSetup(t, h)
	_, tok := capUserWithCaps(t, h, "finance.read")

	exp := func(ids ...string) pcapCell {
		del, _ := pdayExpect(t, h, ids...)
		if del <= 0 {
			t.Fatalf("منتظرٌ صفريّ لـ%v — الطلبُ بلا حصّة", ids)
		}
		return pcapCell{del, int64(len(ids))}
	}
	for _, x := range []struct {
		from, to string
		a, b     pcapCell
	}{
		{d1, d2, exp(a, b), exp(c)},
		{d1, d1, exp(a), exp(c)},
		{d2, d2, exp(b), pcapCell{}},
		{d2, d3, exp(b), exp(d)},
		{d1, d3, exp(a, b), exp(c, d)},
	} {
		got := pcapTab(t, h, tok, x.from, x.to)
		if got[capA.ID] != x.a || got[capB.ID] != x.b {
			t.Errorf("المدّة %s..%s: A %v (يُنتظر %v) · B %v (يُنتظر %v)",
				x.from, x.to, got[capA.ID], x.a, got[capB.ID], x.b)
		}
	}
}

// TestPCAP02_ColumnSumEqualsStatement **مجموعُ العمود على الكباتن = سطرُ «حصّة التوصيل»** في
// كشف المدّة نفسِها — وعددُ الطلبات = عددُ طلبات الكشف المسلّمة.
func TestPCAP02_ColumnSumEqualsStatement(t *testing.T) {
	h := New(t)
	d1, d2, d3, _, _, _, _, _, _ := pcapSetup(t, h)
	_, tok := capUserWithCaps(t, h, "finance.read")

	for _, rg := range [][2]string{{d1, d1}, {d2, d2}, {d3, d3}, {d1, d2}, {d1, d3}} {
		var share, n int64
		for _, v := range pcapTab(t, h, tok, rg[0], rg[1]) {
			share += v.share
			n += v.n
		}
		del, _ := pdayLines(t, h, tok, rg[0], rg[1])
		daily := pdayDaily(t, h, tok, rg[0], rg[1])
		tot, _ := daily["total"].(map[string]any)
		if del == 0 || share != del || n != feeNum(tot, "orders") {
			t.Errorf("المدّة %v: مجموعُ الكباتن %d (%d طلب) — والكشف %d (%d طلب)",
				rg, share, n, del, feeNum(tot, "orders"))
		}
	}
}

// TestPCAP03_OtherTabsUntouched **العمودان للكباتن وحدَهم** — الزبائنُ والمندوبون بأعمدتهم.
func TestPCAP03_OtherTabsUntouched(t *testing.T) {
	h := New(t)
	_, tok := capUserWithCaps(t, h, "finance.read")
	for _, tab := range []string{"customers", "reps"} {
		r := h.GET("/api/v1/admin/profits?tab="+tab, tok)
		if r.Code != http.StatusOK {
			t.Fatalf("%s: %s", tab, r)
		}
		cols, _ := r.JSON()["columns"].([]any)
		for _, c := range cols {
			if c == "platform_share" || c == "orders" {
				t.Errorf("%s: عمودُ الكباتن ظهر هنا: %v", tab, cols)
			}
		}
	}
}
