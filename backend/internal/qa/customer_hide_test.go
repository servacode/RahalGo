package qa

// **الزبون يمسح سجلَّ طلباته من عنده** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — `CHIST`.
// الإخفاءُ من قائمة الزبون وصفحته وحدَهما، والطلبُ باقٍ لكلّ من سواه.

import (
	"fmt"
	"net/http"
	"testing"
)

func chistListIDs(t *testing.T, h *Harness, tok string) map[string]bool {
	t.Helper()
	r := h.GET("/api/v1/my/orders?per_page=100", tok)
	if r.Code != http.StatusOK {
		t.Fatalf("قائمةُ الزبون: %s", r)
	}
	out := map[string]bool{}
	list, _ := r.JSON()["orders"].([]any)
	for _, o := range list {
		if m, ok := o.(map[string]any); ok {
			if id, _ := m["id"].(string); id != "" {
				out[id] = true
			}
		}
	}
	return out
}

// chistSetStatus **يكتب الحالَ مباشرةً** — والإخفاءُ ما بيمسّ المال، فما في داعي نمشي الطلبَ لآخره.
//
// **وبيرجّع الحالَ القديم بالخاتمة**: طلبٌ «مسلَّم» بلا قيود مال بيضلّ بالقاعدة بعد الفحص
// فبيقرأه `moneycheck` خرقاً (FI-04.a «مسلَّمٌ بلا مستحقّ متجر») وهو مو من المنتج.
func chistSetStatus(t *testing.T, h *Harness, oid, st string) {
	t.Helper()
	var was string
	if err := h.Pool.QueryRow(ctxBG(), `SELECT status FROM orders WHERE id = $1::uuid`, oid).Scan(&was); err != nil {
		t.Fatalf("الحال القديم: %v", err)
	}
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET status = $2 WHERE id = $1::uuid`, oid, st); err != nil {
		t.Fatalf("الحال: %v", err)
	}
	t.Cleanup(func() {
		_, _ = h.Pool.Exec(ctxBG(), `UPDATE orders SET status = $2 WHERE id = $1::uuid`, oid, was)
	})
}

func chistFx(t *testing.T, h *Harness) (cust *User, item *Item) {
	t.Helper()
	wsPrep(t, h)
	m := h.Factory().Merchant(Commission(10))
	return h.Customer(), h.NewItemPriced(m, 10_000, 11_000)
}

func TestCHIST01_HideSingleFinishedStaysForAdmin(t *testing.T) {
	h := New(t)
	cust, item := chistFx(t, h)
	oid := wsMake(t, h, cust, wsBody(item, 1, "cash", ""), 0)
	chistSetStatus(t, h, oid, "delivered")
	if !chistListIDs(t, h, cust.Token)[oid] {
		t.Fatal("الطلبُ المسلَّم غائبٌ قبل الإخفاء")
	}
	if r := h.POST("/api/v1/my/orders/"+oid+"/hide", cust.Token, nil); r.Code != http.StatusOK {
		t.Fatalf("الإخفاء: %s", r)
	}
	if chistListIDs(t, h, cust.Token)[oid] {
		t.Fatal("الطلبُ المخفيُّ ما زال في قائمة الزبون")
	}
	if r := h.GET("/api/v1/my/orders/"+oid, cust.Token); r.Code != http.StatusNotFound {
		t.Fatalf("صفحةُ المخفيّ عند الزبون: %d والمنتظَر 404", r.Code)
	}
	adm := h.NewUser("admin")
	if r := h.GET("/api/v1/admin/orders/"+oid, adm.Token); r.Code != http.StatusOK {
		t.Fatalf("الأدمن لا يرى الطلب المخفيّ: %s", r)
	}
	var n int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM audit_log WHERE action = 'customer.order_hidden' AND entity_id = $1`, oid).Scan(&n)
	if n != 1 {
		t.Fatalf("سجلُّ التدقيق: %d", n)
	}
}

func TestCHIST02_OpenOrderRefused(t *testing.T) {
	h := New(t)
	cust, item := chistFx(t, h)
	oid := wsMake(t, h, cust, wsBody(item, 1, "cash", ""), 0)
	r := h.POST("/api/v1/my/orders/"+oid+"/hide", cust.Token, nil)
	if r.Code != http.StatusConflict {
		t.Fatalf("إخفاءُ طلبٍ جارٍ: %s", r)
	}
	if !chistListIDs(t, h, cust.Token)[oid] {
		t.Fatal("الطلبُ الجاري اختفى")
	}
}

func TestCHIST03_HideAllOnlyFinishedAndCount(t *testing.T) {
	h := New(t)
	cust, item := chistFx(t, h)
	var done []string
	for i, st := range []string{"delivered", "cancelled", "rejected"} {
		oid := wsMake(t, h, cust, wsBody(item, 1, "cash", ""), 0)
		chistSetStatus(t, h, oid, st)
		done = append(done, oid)
		_ = i
	}
	open := wsMake(t, h, cust, wsBody(item, 1, "cash", ""), 0)
	r := h.POST("/api/v1/my/orders/hide-finished", cust.Token, nil)
	if r.Code != http.StatusOK || r.JSON()["hidden"] != float64(3) {
		t.Fatalf("مسحُ الكلّ: %s", r)
	}
	ids := chistListIDs(t, h, cust.Token)
	for _, d := range done {
		if ids[d] {
			t.Fatalf("منتهٍ ما زال ظاهراً: %s", d)
		}
	}
	if !ids[open] {
		t.Fatal("الطلبُ الجاري اختفى")
	}
	if r := h.POST("/api/v1/my/orders/hide-finished", cust.Token, nil); r.JSON()["hidden"] != float64(0) {
		t.Fatalf("المرّةُ الثانية: %s", r)
	}
}

func TestCHIST04_OtherCustomerCannotHide(t *testing.T) {
	h := New(t)
	cust, item := chistFx(t, h)
	oid := wsMake(t, h, cust, wsBody(item, 1, "cash", ""), 0)
	chistSetStatus(t, h, oid, "delivered")
	other := h.Customer()
	if r := h.POST("/api/v1/my/orders/"+oid+"/hide", other.Token, nil); r.Code != http.StatusNotFound {
		t.Fatalf("زبونٌ آخر: %s", r)
	}
	if r := h.POST("/api/v1/my/orders/hide-finished", other.Token, nil); r.JSON()["hidden"] != float64(0) {
		t.Fatalf("مسحُ الآخر مسّ طلبَ غيره: %s", r)
	}
	if !chistListIDs(t, h, cust.Token)[oid] {
		t.Fatal("طلبُ صاحبه اختفى بفعل غيره")
	}
}

func TestCHIST05_HiddenOrderStillCounts(t *testing.T) {
	h := New(t)
	cust, item := chistFx(t, h)
	oid := wsMake(t, h, cust, wsBody(item, 1, "cash", ""), 0)
	chistSetStatus(t, h, oid, "delivered")
	count := func() string {
		var s string
		_ = h.Pool.QueryRow(ctxBG(), fmt.Sprintf(`SELECT count(*)::text || '/' || COALESCE(sum(total),0)::text FROM orders
			WHERE customer_id = '%s' AND status = 'delivered'`, cust.ID)).Scan(&s)
		return s
	}
	card := func() string { return h.GET("/api/v1/my/stamp-card", cust.Token).String() }
	before, cardBefore := count(), card()
	if r := h.POST("/api/v1/my/orders/hide-finished", cust.Token, nil); r.Code != http.StatusOK {
		t.Fatalf("%s", r)
	}
	if count() != before || card() != cardBefore {
		t.Fatalf("الإخفاءُ غيّر العدّ: %s→%s · البطاقة %s→%s", before, count(), cardBefore, card())
	}
}
