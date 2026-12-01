package qa

import (
	"strings"
	"testing"
)

// TestWAPLIVE01_RecipientNudgedAfterPickupThenLive **مستلمُ طلب الواتساب** (قرارُ المالك ٢٠٢٦-١٢-٠١):
// ما بينطلب موقعه بالأوّل، وبعد ما يستلم الكابتن الطلب بتوصله رسالة «شارك موقعك المباشر» باسم المتجر
// مرّة وحدة، **وكلُّ تحديثٍ مباشرٍ منه بيصير موقعاً مباشراً للطلب** بلا حساب.
//
// **وعلى الشيفرة القديمة يسقط**: لا رسالة بعد الاستلام، والتحديثُ التاني ما بينكتب.
func TestWAPLIVE01_RecipientNudgedAfterPickupThenLive(t *testing.T) {
	h := New(t)
	w := waSimpleFx(t, h, "منطقةُ WA-PLIVE-01")
	n := armFeedback(t, h, true)
	h.Setting("orders.live_nudge_enabled", "true")
	ops := h.NewUser("operations")
	phone := uniqPhone()
	id := waCreated(t, waPost(t, h, ops.Token, waSimpleBody(phone, 600)))
	// **وطلبُ الموقع المباشر من لحظة الإنشاء** (قرارُ المالك ٢٠٢٦-١٢-٠١، ثانياً).
	if msgs := n.toNoFee(phone); len(msgs) != 1 || !strings.Contains(msgs[0].text, "شارك الموقع المباشر") {
		t.Fatalf("**ما انطلب الموقع المباشر بالأوّل**: %+v", msgs)
	}

	// ── قبل الاستلام ما في تذكير ──────────────────────────────────────────
	drv := h.driverOf(id)
	_ = drv
	// **والعدُّ عامٌّ لكلّ طلبات القاعدة** — فيُقرأ ما وصل هذا الرقمَ لا العدد.
	h.API.SweepWAPartyLiveNudge(ctxBG())
	if msgs := n.toNoFee(phone); len(msgs) != 1 {
		t.Fatalf("**تذكيرٌ قبل الاستلام**: %+v", msgs)
	}

	// ── استلم الكابتن من دقيقتين ───────────────────────────────────────────
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET status = 'picked_up', picked_up_at = now() - interval '2 minutes'
		WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctxBG(), `INSERT INTO order_events (order_id, from_status, to_status, created_at)
		VALUES ($1, 'at_pickup', 'picked_up', now() - interval '2 minutes')`, id); err != nil {
		t.Fatal(err)
	}
	h.API.SweepWAPartyLiveNudge(ctxBG())
	msgs := n.toNoFee(phone)
	if len(msgs) != 2 || !strings.Contains(msgs[1].text, "لديك طلب من فلافل الأمير") ||
		!strings.Contains(msgs[1].text, "شارك الموقع المباشر") {
		t.Fatalf("**نصُّ التذكير**: %+v", msgs)
	}
	h.API.SweepWAPartyLiveNudge(ctxBG())
	if again := n.toNoFee(phone); len(again) != 2 {
		t.Fatalf("**التذكير انبعت مرّتين**: %+v", again)
	}

	// ── أوّلُ نقطةٍ مباشرة ثمّ تحديث ─────────────────────────────────────────
	if r := h.API.HandleWALocationKind(ctxBG(), phone, w.md.dropLat, w.md.dropLng, 6, true); r == "" {
		t.Fatal("**لا ردَّ على أوّل موقع**")
	}
	lat2, lng2 := w.md.dropLat+0.001, w.md.dropLng+0.001
	_ = h.API.HandleWALocationKind(ctxBG(), phone, lat2, lng2, 6, true)
	var gotLat, gotLng float64
	var hasCustomer bool
	if err := h.Pool.QueryRow(ctxBG(), `SELECT ST_Y(point::geometry), ST_X(point::geometry), customer_id IS NOT NULL
		FROM order_live_locations WHERE order_id = $1`, id).Scan(&gotLat, &gotLng, &hasCustomer); err != nil {
		t.Fatalf("**ما في موقع مباشر للطلب**: %v", err)
	}
	if !nearF(gotLat, lat2) || !nearF(gotLng, lng2) || hasCustomer {
		t.Fatalf("**الموقع المباشر**: %v,%v · حساب %v", gotLat, gotLng, hasCustomer)
	}
	// **والكابتن بيشوفه.**
	got := driverOrderOf(t, h, drv.Token, id)
	if got["customer_live"] == nil {
		t.Fatalf("**الكابتن ما بيشوف الموقع المباشر**")
	}
}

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
