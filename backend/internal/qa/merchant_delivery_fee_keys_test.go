package qa

// ══════════════════════════════════════════════════════════════════════
// **أجرةُ «لدي توصيلة» من منطقة نقطة التسليم** (قرارُ المالك ٢٠٢٦-١٢-١١)
// ══════════════════════════════════════════════════════════════════════
//
// كانت لها مفاتيحُها (٢٠٢٦-١٠-١٦)، **وصارت كلُّ التوصيلات من مصدرٍ واحد**: أجرةُ المنطقة،
// والمنطقةُ بلا أجرةٍ تأخذ الأجرةَ الافتراضيّة `delivery.fee`. **ويُقاس هنا بعرض السعر والإنشاء معاً.**

import (
	"fmt"
	"net/http"
	"testing"
)

func TestMDFeeKeys_OwnSettingsNotStandard(t *testing.T) {
	h := New(t)
	m := newMDFx(t, h, "منطقةُ مفاتيح التوصيلة")
	quote := func() map[string]any {
		r := h.GET(fmt.Sprintf("%s?lat=%f&lng=%f", m.url("/delivery-quote"), m.dropLat, m.dropLng), m.fx.Tok)
		if r.Code != http.StatusOK {
			t.Fatalf("عرضُ السعر: %d / %s", r.Code, r.Err())
		}
		return r.JSON()
	}

	// ── ١ · المنطقةُ بلا أجرة ⇒ الأجرةُ الافتراضيّة ──
	h.Setting("delivery.fee", "900")
	if j := quote(); j["fee"] != float64(900) || j["fee_basis"] != "zone" {
		t.Fatalf("منطقةٌ بلا أجرة: %v (%v) — والمنتظَر الافتراضيّة 900 zone", j["fee"], j["fee_basis"])
	}

	// ── ٢ · أجرةُ المنطقة تحكم — ومفاتيحُ المسافة القديمةُ لا أثرَ لها ──
	zfSetFee(t, h, m.z.ID, 650)
	h.Setting("delivery.merchant_by_distance", "true")
	h.Setting("delivery.merchant_per_km", "40")
	h.Setting("delivery.merchant_fee", "700")
	if j := quote(); j["fee"] != float64(650) || j["fee_basis"] != "zone" {
		t.Fatalf("أجرةُ المنطقة: %v (%v) — والمنتظَر 650 zone", j["fee"], j["fee_basis"])
	}

	// ── ٣ · والإنشاءُ بالرقم نفسِه ──
	id := m.create(t, h, "recipient", uniq("mdkeys"))
	var fee int64
	_ = h.Pool.QueryRow(ctxBG(), `SELECT delivery_fee FROM orders WHERE id = $1::uuid`, id).Scan(&fee)
	if fee != 650 {
		t.Fatalf("أجرةُ الإنشاء %d — والمنتظَر 650 كعرض السعر", fee)
	}
}
