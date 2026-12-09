package qa

// «أسعاره ممكن تتغيّر» لكل متجر، وإخفاء/إظهار كل أصناف متجر دفعة واحدة (قرارات المالك ٢٠٢٦-١٢-٠٦).

import (
	"context"
	"testing"
)

func publicStoreFlag(t *testing.T, h *Harness, id string) bool {
	t.Helper()
	r := h.GET("/api/v1/public/stores/"+id, "")
	if r.Code != 200 {
		t.Fatalf("صفحة المتجر: %s", r)
	}
	st, _ := r.JSON()["store"].(map[string]any)
	v, present := st["price_may_change"]
	if !present {
		t.Fatalf("الحقل price_may_change غائب عن رأس المتجر: %v", st)
	}
	return v == true
}

// **المتجرُ يحمل العلَم افتراضاً مشغَّلاً** (قرار المالك ٢٠٢٦-١٢-٠٩: «شغّل لكل المتاجر التنبيه
// بشكل افتراضي القديم والجديد»)، **والأدمن يطفئه ويشغّله**، فيصل إلى رأس المتجر وإلى أصنافه (للسلّة).
func TestPriceMayChange_FlagReachesCustomerPayloads(t *testing.T) {
	h := New(t)
	m := h.Factory().Merchant()
	item := h.NewItemFor(m, 1000)
	admin := h.NewUser("admin")

	if !publicStoreFlag(t, h, m.ID) {
		t.Fatal("الافتراضي يجب أن يكون مشغَّلاً لكل متجر جديد")
	}
	r := h.GET("/api/v1/public/items/"+item.ID, "")
	it, _ := r.JSON()["item"].(map[string]any)
	if r.Code != 200 || it["price_may_change"] != true {
		t.Fatalf("الصنف لا يحمل علَم متجره (تحتاجه السلّة): %s", r)
	}
	// ولا يمسّ سعراً.
	if it["price"] != float64(1000) {
		t.Fatalf("السعر تغيّر: %v", it["price"])
	}
	// والأدمن يطفئه.
	if r := h.PATCH("/api/v1/admin/merchants/"+m.ID, admin.Token, map[string]any{"price_may_change": false}); r.Code >= 400 {
		t.Fatalf("الأدمن لم يستطع إطفاء العلَم: %s", r)
	}
	if publicStoreFlag(t, h, m.ID) {
		t.Fatal("لم ينطفئ")
	}
	// ويشغّله من جديد.
	h.PATCH("/api/v1/admin/merchants/"+m.ID, admin.Token, map[string]any{"price_may_change": true})
	if !publicStoreFlag(t, h, m.ID) {
		t.Fatal("رأس المتجر لم يحمل العلَم بعد تشغيله")
	}
	var n int
	if err := h.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM audit_log WHERE entity_id = $1::text AND action = 'admin.merchant_price_notice'`, m.ID).Scan(&n); err != nil || n != 2 {
		t.Fatalf("حدث التدقيق: n=%d err=%v", n, err)
	}
}

func availableCounts(t *testing.T, h *Harness, merchantID string) (avail, hidden int) {
	t.Helper()
	if err := h.Pool.QueryRow(context.Background(), `
		SELECT count(*) FILTER (WHERE available), count(*) FILTER (WHERE NOT available)
		  FROM menu_items WHERE merchant_id = $1::uuid`, merchantID).Scan(&avail, &hidden); err != nil {
		t.Fatal(err)
	}
	return
}

// **الأدمن يخفي كل أصناف متجر ثم يُظهرها، ولا يمسّ متجراً آخر، ومالكُ المتجر نفسُه لا يملكه.**
func TestAdminBulkAvailability_HideAndShowAll(t *testing.T) {
	h := New(t)
	f := h.Factory()
	m := f.Merchant()
	other := f.Merchant()
	h.NewItemFor(m, 1000)
	h.NewItemFor(m, 2000)
	h.NewItemFor(other, 3000)
	admin := h.NewUser("admin")
	path := "/api/v1/admin/merchants/" + m.ID + "/menu/availability"

	if r := h.POST(path, m.Owner.Token, map[string]any{"available": false}); r.Code != 403 {
		t.Fatalf("مالك المتجر يجب أن يُمنع: %d", r.Code)
	}
	if r := h.POST(path, admin.Token, map[string]any{}); r.Code != 400 {
		t.Fatalf("جسم بلا available: %d", r.Code)
	}
	r := h.POST(path, admin.Token, map[string]any{"available": false})
	if r.Code != 200 || r.JSON()["changed"] != float64(2) {
		t.Fatalf("الإخفاء: %s", r)
	}
	if a, hd := availableCounts(t, h, m.ID); a != 0 || hd != 2 {
		t.Fatalf("بعد الإخفاء: avail=%d hidden=%d", a, hd)
	}
	if a, hd := availableCounts(t, h, other.ID); a != 1 || hd != 0 {
		t.Fatalf("متجرٌ آخر تأثّر: avail=%d hidden=%d", a, hd)
	}
	if r := h.POST(path, admin.Token, map[string]any{"available": false}); r.JSON()["changed"] != float64(0) {
		t.Fatalf("إعادة الإخفاء يجب ألا تغيّر شيئاً: %s", r)
	}
	r = h.POST(path, admin.Token, map[string]any{"available": true})
	if r.Code != 200 || r.JSON()["changed"] != float64(2) {
		t.Fatalf("الإظهار: %s", r)
	}
	if a, hd := availableCounts(t, h, m.ID); a != 2 || hd != 0 {
		t.Fatalf("بعد الإظهار: avail=%d hidden=%d", a, hd)
	}
	var n int
	if err := h.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM audit_log WHERE entity_id = $1::text AND action = 'admin.menu_bulk_availability'`, m.ID).Scan(&n); err != nil || n < 2 {
		t.Fatalf("أحداث التدقيق: n=%d err=%v", n, err)
	}
}
