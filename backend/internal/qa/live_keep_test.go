package qa

import "testing"

// TestLIVEKEEP01_LastKnownPointStaysForCaptain **آخرُ موقعٍ معروفٍ يبقى عند الكابتن** (قرارُ المالك ٢٠٢٦-١٢-٠١:
// «لازم يحتفظ بموقعه المباشر» لو انقطع نتُّه أو سكّر التطبيق): نقطةٌ عمرُها عشرُ دقائق تصل قائمتَه
// موسومةً `stale`، وحديثةٌ بلا وسم.
//
// **وعلى الشيفرة القديمة يسقط**: ما شاخ فوق الدقيقتين لا يُردّ أصلاً.
func TestLIVEKEEP01_LastKnownPointStaysForCaptain(t *testing.T) {
	h := New(t)
	w := waSimpleFx(t, h, "منطقةُ LIVE-KEEP-01")
	ops := h.NewUser("operations")
	id := waCreated(t, waPost(t, h, ops.Token, waSimpleBody(uniqPhone(), 600)))
	drv := h.driverOf(id)
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET status = 'on_the_way', picked_up_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	put := func(age string) {
		t.Helper()
		if _, err := h.Pool.Exec(ctxBG(), `
			INSERT INTO order_live_locations (order_id, customer_id, point, accuracy_m, at)
			VALUES ($1, NULL, ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography, 8, now() - $4::interval)
			ON CONFLICT (order_id) DO UPDATE SET point = EXCLUDED.point, at = EXCLUDED.at`,
			id, w.md.dropLat, w.md.dropLng, age); err != nil {
			t.Fatal(err)
		}
	}
	put("10 minutes")
	live, _ := driverOrderOf(t, h, drv.Token, id)["customer_live"].(map[string]any)
	if live == nil || live["stale"] != true {
		t.Fatalf("**آخرُ موقعٍ معروفٍ ما وصل الكابتن موسوماً**: %v", live)
	}
	put("10 seconds")
	live, _ = driverOrderOf(t, h, drv.Token, id)["customer_live"].(map[string]any)
	if live == nil || live["stale"] != nil {
		t.Fatalf("**الحديثُ موسومٌ قديماً**: %v", live)
	}
}
