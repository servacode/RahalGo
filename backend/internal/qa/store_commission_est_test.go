package qa

import (
	"encoding/json"
	"net/http"
	"testing"
)

// adminOrderData **ملفُّ الطلب كما تقرؤه اللوحة.**
func adminOrderData(t *testing.T, h *Harness, token, id string) map[string]any {
	t.Helper()
	r := h.GET("/api/v1/admin/orders/"+id, token)
	if r.Code != http.StatusOK {
		t.Fatalf("ملفُّ الطلب: %s", r)
	}
	var body struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatalf("ردٌّ غيرُ مقروء: %v", err)
	}
	return body.Data
}

// TestSTORECOMM01_PartnerPurchaseOnCardAndCaptain **مشترياتٌ حُوّلت لمتجرٍ تابعٍ بعمولة ١٠٪**
// (قرارُ المالك ٢٠٢٦-١٢-٠١): على الكرت النسبةُ قبل الثمن، ثمّ ١٠٪ من ٢٠٠٠ = ٢٠٠ بعده؛
// **والكابتنُ يرى العمولةَ تحت «ادفع للمتجر»** (`pay_merchants`: ١٨٠٠ من ٢٠٠٠ ناقصَ ٢٠٠).
//
// **وعلى الشيفرة القديمة يسقط**: لا `store_commission_*` على ملفّ الطلب.
func TestSTORECOMM01_PartnerPurchaseOnCardAndCaptain(t *testing.T) {
	h := New(t)
	ops := h.NewUser("operations")
	store := h.NewItem(1000)
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE merchants SET commission_percent = 10 WHERE id = $1`,
		store.MerchantID); err != nil {
		t.Fatal(err)
	}
	id, _ := h.partnerPurchaseOrder(t, "كيلو رز")
	if r := h.POST("/api/v1/admin/orders/"+id+"/partner", ops.Token,
		map[string]any{"merchant_id": store.MerchantID}); r.Code >= 400 {
		t.Fatalf("الربط: %s", r)
	}
	o := adminOrderData(t, h, ops.Token, id)
	if o["store_commission_pct"] != 10.0 || o["store_commission_est"] != nil {
		t.Fatalf("**قبل الثمن**: النسبة %v والمبلغ %v", o["store_commission_pct"], o["store_commission_est"])
	}
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET custom_goods_amount = 2000, custom_goods_pending = false
		WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	o = adminOrderData(t, h, ops.Token, id)
	if o["store_commission_est"] != 200.0 {
		t.Fatalf("**العمولةُ على الكرت %v والمنتظَر 200**", o["store_commission_est"])
	}
	drv := h.driverOf(id)
	d := driverOrderOf(t, h, drv.Token, id)
	if d["store_commission_est"] != nil {
		t.Fatalf("**تقديرُ اللوحة وصل الكابتن**")
	}
	pays, _ := d["pay_merchants"].([]any)
	if len(pays) != 1 {
		t.Fatalf("**ادفع للمتجر**: %v", d["pay_merchants"])
	}
	p, _ := pays[0].(map[string]any)
	if p["amount"] != 1800.0 || p["platform_cut"] != 200.0 || p["store_gross"] != 2000.0 {
		t.Fatalf("**سطرُ العمولة عند الكابتن**: %v", p)
	}
}

// TestSTORECOMM02_WhatsAppOurStoreOnCard **طلبُ واتسابٍ من متجرنا بعمولة ١٠٪** — على الكرت النسبةُ قبل
// كتابة الثمن، و١٠٪ من ٢٤٠٠ = ٢٤٠ بعده (قرارُ المالك ٢٠٢٦-١٢-٠١).
func TestSTORECOMM02_WhatsAppOurStoreOnCard(t *testing.T) {
	h := New(t)
	c := newWAComm(t, h, "منطقةُ STORE-COMM-02", 0)
	id := c.ourStore(t, h, nil)
	o := adminOrderData(t, h, c.ops.Token, id)
	if o["store_commission_pct"] != 10.0 || o["store_commission_est"] != nil {
		t.Fatalf("**قبل الثمن**: النسبة %v والمبلغ %v", o["store_commission_pct"], o["store_commission_est"])
	}
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET collect_amount = 2400 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	o = adminOrderData(t, h, c.ops.Token, id)
	if o["store_commission_est"] != 240.0 {
		t.Fatalf("**العمولةُ على الكرت %v والمنتظَر 240**", o["store_commission_est"])
	}
}
