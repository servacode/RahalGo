package qa

// ══════════════════════════════════════════════════════════════════════
// **سؤالُ العمولة عند الاستلام** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — `orders/store_commission_ask.go`
// ══════════════════════════════════════════════════════════════════════
//
// كلُّ جوابٍ في طلب الواتساب (النموذج ٢) وفي المشتريات، والاقتطاعُ من الطلب الجاي، والنسخةُ القديمة،
// والإلزام، والتصحيح — **وثوابتُ المال خضراءُ في كلّ سيناريو.**

import (
	"net/http"
	"strconv"
	"testing"
)

const pcommStoreDebtSQL = `SELECT COALESCE(sum(amount), 0)::bigint, COALESCE(sum(amount - settled), 0)::bigint
	FROM financial_obligations WHERE order_id = $1 AND cause = 'store_commission_unpaid'`

func pcommDebt(t *testing.T, h *Harness, id string) (amount, open int64) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), pcommStoreDebtSQL, id).Scan(&amount, &open); err != nil {
		t.Fatal(err)
	}
	return
}

func pcommBox(t *testing.T, h *Harness, id string) (n int64) {
	t.Helper()
	_ = h.Pool.QueryRow(ctxBG(), `SELECT COALESCE(sum(amount), 0)::bigint FROM driver_cash_entries
		WHERE ref = $1 AND kind IN ('order_collection', 'store_commission_fix')`, id).Scan(&n)
	return
}

func pcommProfit(t *testing.T, h *Harness, id string) (n int64) {
	t.Helper()
	_ = h.Pool.QueryRow(ctxBG(), `SELECT COALESCE(sum(amount), 0)::bigint FROM wallet_transactions
		WHERE ref = $1 AND kind = 'platform_profit'`, id).Scan(&n)
	return
}

// pcommFind **صفُّ الطلب في أيّ مكانٍ من الردّ.**
func pcommFind(v any, id string) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		if x["id"] == id {
			return x
		}
		for _, c := range x {
			if m := pcommFind(c, id); m != nil {
				return m
			}
		}
	case []any:
		for _, c := range x {
			if m := pcommFind(c, id); m != nil {
				return m
			}
		}
	}
	return nil
}

func pcommHeaders(build int) map[string]string {
	return map[string]string{"X-RahalGo-Client": "android-driver", "X-RahalGo-Version": strconv.Itoa(build)}
}

// pcommDrive **يمشي الطلبَ إلى التسليم** — وجوابُ العمولة مع «استلمت».
func pcommDrive(t *testing.T, h *Harness, id string, goods int64, ans map[string]any) {
	t.Helper()
	drv := h.driverOf(id)
	step := func(body map[string]any) {
		t.Helper()
		if r := h.POST("/api/v1/driver/orders/"+id+"/transition", drv.Token, body); r.Code >= 400 {
			t.Fatalf("الانتقالُ %v: %s", body, r)
		}
	}
	step(map[string]any{"to": "at_pickup"})
	if goods > 0 {
		if r := h.POST("/api/v1/driver/orders/"+id+"/fetch-amount", drv.Token, map[string]any{"amount": goods}); r.Code != http.StatusOK {
			t.Fatalf("الثمن: %s", r)
		}
	}
	b := map[string]any{"to": "picked_up"}
	if ans != nil {
		b["store_commission"] = ans
	}
	step(b)
	step(map[string]any{"to": "on_the_way"})
	step(map[string]any{"to": "at_dropoff"})
	h.authorizeProofExempt(id)
	step(map[string]any{"to": "delivered"})
}

// TestPCOMM01_WhatsAppAnswers **واتسابٌ من متجرنا، ثمنُه ٢٤٠٠ وعمولتُه ٢٤٠ وأجرتُه ٦٠٠** — لكلّ جوابٍ صندوقُه
// وعمولتُه ودينُه. **وعلى الشيفرة القديمة يسقط**: الصندوقُ ٨٤٠ في كلّها ولا دين.
func TestPCOMM01_WhatsAppAnswers(t *testing.T) {
	for _, c := range []struct {
		name                       string
		ans                        map[string]any
		box, commission, debt, pro int64
	}{
		{"نعم كاملة", map[string]any{"answer": "full"}, 840, 240, 0, 300},
		{"أقلّ", map[string]any{"answer": "partial", "amount": 100}, 700, 100, 140, 160},
		{"رفض", map[string]any{"answer": "refused"}, 600, 0, 240, 60},
		{"نسيت", map[string]any{"answer": "forgot"}, 840, 240, 0, 300},
		{"نسخة قديمة", nil, 840, 240, 0, 300},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := New(t)
			w := newWAComm(t, h, "منطقةُ PCOMM-01", 0)
			base := financialBaseline(t, h, m2Checks...)
			id := w.ourStore(t, h, nil)
			pcommDrive(t, h, id, 2400, c.ans)
			if got := pcommBox(t, h, id); got != c.box {
				t.Errorf("**الصندوق** %d والمنتظَر %d", got, c.box)
			}
			if got := waPlatformCommission(t, h, id); got != c.commission {
				t.Errorf("**العمولة** %d والمنتظَر %d", got, c.commission)
			}
			if got, _ := pcommDebt(t, h, id); got != c.debt {
				t.Errorf("**دينُ المتجر** %d والمنتظَر %d", got, c.debt)
			}
			if got := pcommProfit(t, h, id); got != c.pro {
				t.Errorf("**حصّةُ المنصّة** %d والمنتظَر %d", got, c.pro)
			}
			rows := h.GET("/api/v1/admin/merchants/"+w.w.md.fx.M.ID+"/unpaid-commissions", h.NewUser("admin").Token)
			if rows.Code != http.StatusOK {
				t.Fatalf("صفحةُ المتجر: %s", rows)
			}
			list, _ := rows.JSON()["rows"].([]any)
			want := 0
			if a, _ := c.ans["answer"].(string); a == "partial" || a == "refused" || a == "forgot" {
				want = 1
			}
			if len(list) != want {
				t.Errorf("**سجلُّ المتجر** %d سطر والمنتظَر %d", len(list), want)
			}
			assertNewViolations(t, h, base, m2Checks...)
		})
	}
}

// TestPCOMM02_NextOrderKeepsDebt **دينُ العمولة لا ينقص من دفعة الطلب الجاي** (قرارُ المالك ٢٠٢٦-١٢-١١،
// يلغي اقتطاعَ ٢٠٢٦-١٢-٠٢): الكابتنُ يدفع للمتجر الثمنَ ناقصَ العمولة وحدَها، وصندوقُه الأجرةُ والعمولة، **والدينُ
// يبقى مفتوحاً تحصّله الإدارةُ لحالها.**
func TestPCOMM02_NextOrderKeepsDebt(t *testing.T) {
	h := New(t)
	w := newWAComm(t, h, "منطقةُ PCOMM-02", 0)
	base := financialBaseline(t, h, m2Checks...)
	first := w.ourStore(t, h, nil)
	pcommDrive(t, h, first, 2400, map[string]any{"answer": "refused"})
	if _, open := pcommDebt(t, h, first); open != 240 {
		t.Fatalf("الدين %d", open)
	}
	second := w.ourStore(t, h, nil)
	drv := h.driverOf(second)
	if r := h.POST("/api/v1/driver/orders/"+second+"/transition", drv.Token, map[string]any{"to": "at_pickup"}); r.Code >= 400 {
		t.Fatal(r)
	}
	if r := h.POST("/api/v1/driver/orders/"+second+"/fetch-amount", drv.Token, map[string]any{"amount": 1000}); r.Code != http.StatusOK {
		t.Fatal(r)
	}
	// الثمنُ ١٠٠٠ − العمولة ١٠٠ = ٩٠٠ بلا دين، والسؤالُ عن العمولة ١٠٠ وحدَها.
	var ask map[string]any
	if m := pcommFind(h.GET("/api/v1/driver/orders", drv.Token).JSON(), second); m != nil {
		ask, _ = m["commission_ask"].(map[string]any)
		pays, _ := m["pay_merchants"].([]any)
		if len(pays) != 1 || pays[0].(map[string]any)["amount"].(float64) != 900 || pays[0].(map[string]any)["debt_cut"] != nil {
			t.Fatalf("**ادفع للمتجر**: %v والمنتظَر 900 بلا اقتطاع دين", pays)
		}
	}
	if ask == nil || ask["amount"].(float64) != 100 || ask["kind"] != "partner" {
		t.Fatalf("**السؤال**: %v والمنتظَر 100", ask)
	}
	for _, b := range []map[string]any{
		{"to": "picked_up", "store_commission": map[string]any{"answer": "full"}},
		{"to": "on_the_way"}, {"to": "at_dropoff"},
	} {
		if r := h.POST("/api/v1/driver/orders/"+second+"/transition", drv.Token, b); r.Code >= 400 {
			t.Fatal(r)
		}
	}
	h.authorizeProofExempt(second)
	if r := h.POST("/api/v1/driver/orders/"+second+"/transition", drv.Token, map[string]any{"to": "delivered"}); r.Code >= 400 {
		t.Fatal(r)
	}
	if got := pcommBox(t, h, second); got != 600+100 {
		t.Errorf("**الصندوق** %d والمنتظَر 700 (الأجرة والعمولة)", got)
	}
	if _, open := pcommDebt(t, h, first); open != 240 {
		t.Errorf("**الدينُ تغيّر**: %d — يُنتظر 240 مفتوحاً للإدارة", open)
	}
	if got := pcommProfit(t, h, second); got != 60+100 {
		t.Errorf("**حصّةُ المنصّة** %d والمنتظَر 160", got)
	}
	assertNewViolations(t, h, base, m2Checks...)
}

// TestPCOMM03_RequiredForNewBuild **النسخةُ الجديدة ما بتكمّل بلا جواب** — والقديمةُ بتكمّل.
func TestPCOMM03_RequiredForNewBuild(t *testing.T) {
	h := New(t)
	w := newWAComm(t, h, "منطقةُ PCOMM-03", 0)
	h.Setting("drivers.commission_ask_build", "32")
	id := w.ourStore(t, h, nil)
	drv := h.driverOf(id)
	_ = h.POST("/api/v1/driver/orders/"+id+"/transition", drv.Token, map[string]any{"to": "at_pickup"})
	_ = h.POST("/api/v1/driver/orders/"+id+"/fetch-amount", drv.Token, map[string]any{"amount": 2400})
	url := "/api/v1/driver/orders/" + id + "/transition"
	r := h.Call("POST", url, drv.Token, map[string]any{"to": "picked_up"}, pcommHeaders(32))
	if r.Code != http.StatusUnprocessableEntity || r.Err() != "store_commission_required" {
		t.Fatalf("**استلم بلا جواب**: %s", r)
	}
	for _, bad := range []map[string]any{{"answer": "partial", "amount": 999}, {"answer": "other_yes", "amount": 5}, {"answer": "x"}} {
		r := h.Call("POST", url, drv.Token, map[string]any{"to": "picked_up", "store_commission": bad}, pcommHeaders(32))
		if r.Err() != "store_commission_invalid" {
			t.Fatalf("**جوابٌ غلط انقبل** %v: %s", bad, r)
		}
	}
	if r := h.Call("POST", url, drv.Token, map[string]any{"to": "picked_up"}, pcommHeaders(31)); r.Code >= 400 {
		t.Fatalf("**النسخةُ القديمة انمنعت**: %s", r)
	}
}

// TestPCOMM04_FixAfterDelivery **تصحيحُ المكتب بعد التسليم** — «نسيت» ← «رفض»: صندوقُ الكابتن يرجع له ٢٤٠ والدينُ
// على المتجر، ثمّ «رفض» ← «كامل» يعكسها. **وبسبب إلزاميّ، وبصلاحيّة الماليّة.**
func TestPCOMM04_FixAfterDelivery(t *testing.T) {
	h := New(t)
	w := newWAComm(t, h, "منطقةُ PCOMM-04", 0)
	base := financialBaseline(t, h, m2Checks...)
	id := w.ourStore(t, h, nil)
	pcommDrive(t, h, id, 2400, map[string]any{"answer": "forgot"})
	admin := h.NewUser("admin")
	url := "/api/v1/admin/orders/" + id + "/store-commission"
	if r := h.POST(url, admin.Token, map[string]any{"answer": "refused"}); r.Err() != "store_commission_reason" {
		t.Fatalf("**بلا سبب**: %s", r)
	}
	if r := h.POST(url, h.NewUser("operations").Token, map[string]any{"answer": "refused", "reason": "x"}); r.Code != http.StatusForbidden {
		t.Fatalf("**صلاحيّة**: %s", r)
	}
	fix := func(answer string, box, commission, debt, profit int64) {
		t.Helper()
		if r := h.POST(url, admin.Token, map[string]any{"answer": answer, "reason": "تأكدنا من المتجر"}); r.Code != http.StatusOK {
			t.Fatalf("التصحيح %s: %s", answer, r)
		}
		_, open := pcommDebt(t, h, id)
		if b, c, p := pcommBox(t, h, id), waPlatformCommission(t, h, id), pcommProfit(t, h, id); b != box || c != commission || open != debt || p != profit {
			t.Fatalf("**%s**: صندوق %d/%d عمولة %d/%d دين %d/%d ربح %d/%d", answer, b, box, c, commission, open, debt, p, profit)
		}
		assertNewViolations(t, h, base, m2Checks...)
	}
	fix("refused", 600, 0, 240, 60)
	fix("full", 840, 240, 0, 300)
	fix("refused", 600, 0, 240, 60)
}

// pcommPurchase **مشترياتٌ مسلَّمةٌ نقداً** — بضاعةٌ ٥٠٠ وأجرةٌ ١٠٠، ومتجرٌ تابعٌ بعشرة بالمئة أو بلا متجر.
func pcommPurchase(t *testing.T, h *Harness, model int, partner bool, ans map[string]any) string {
	t.Helper()
	id, _ := h.partnerPurchaseOrder(t, "غرض")
	store := h.NewItem(1000)
	var m any
	var pct any
	if partner {
		m, pct = store.MerchantID, 10
	}
	if _, err := h.Pool.Exec(ctxBG(), `
		UPDATE orders SET custom_goods_amount = 500, custom_goods_pending = false, custom_agreed_at = now(),
		       quote_version = 1, quote_confirmed_version = 1, status = 'at_pickup',
		       delivery_fee = 100, driver_fee = 100, custom_fee = 100, subtotal = 500, total = 600, cash_due = 600,
		       partner_merchant_id = $2, partner_commission_percent = $3, money_model = $4
		 WHERE id = $1::uuid`, id, m, pct, model); err != nil {
		t.Fatal(err)
	}
	drv := h.driverOf(id)
	b := map[string]any{"to": "picked_up"}
	if ans != nil {
		b["store_commission"] = ans
	}
	for _, body := range []map[string]any{b, {"to": "on_the_way"}, {"to": "at_dropoff"}} {
		if r := h.POST("/api/v1/driver/orders/"+id+"/transition", drv.Token, body); r.Code >= 400 {
			t.Fatalf("%v: %s", body, r)
		}
	}
	h.authorizeProofExempt(id)
	if r := h.POST("/api/v1/driver/orders/"+id+"/transition", drv.Token, map[string]any{"to": "delivered"}); r.Code >= 400 {
		t.Fatalf("التسليم: %s", r)
	}
	return id
}

// TestPCOMM05_PurchaseAnswers **المشترياتُ بالنموذجين** — تابعٌ وغيرُ تابع.
func TestPCOMM05_PurchaseAnswers(t *testing.T) {
	for _, model := range []int{1, 2} {
		for _, c := range []struct {
			name                  string
			partner               bool
			ans                   map[string]any
			box, commission, debt int64
		}{
			{"تابع كامل", true, map[string]any{"answer": "full"}, 150, 50, 0},
			{"تابع أقلّ", true, map[string]any{"answer": "partial", "amount": 20}, 120, 20, 30},
			{"تابع رفض", true, map[string]any{"answer": "refused"}, 100, 0, 50},
			{"تابع نسيت", true, map[string]any{"answer": "forgot"}, 150, 50, 0},
			{"غير تابع نعم", false, map[string]any{"answer": "other_yes", "amount": 40}, 140, 40, 0},
			{"غير تابع لا", false, map[string]any{"answer": "other_no"}, 100, 0, 0},
			{"قديمة", true, nil, 150, 50, 0},
		} {
			t.Run(strconv.Itoa(model)+" "+c.name, func(t *testing.T) {
				h := New(t)
				wsPrep(t, h)
				treasury(t, h)
				base := financialBaseline(t, h, m2Checks...)
				id := pcommPurchase(t, h, model, c.partner, c.ans)
				if got := pcommBox(t, h, id); got != c.box {
					t.Errorf("**الصندوق** %d والمنتظَر %d", got, c.box)
				}
				if got := waPlatformCommission(t, h, id); got != c.commission {
					t.Errorf("**العمولة** %d والمنتظَر %d", got, c.commission)
				}
				if got, _ := pcommDebt(t, h, id); got != c.debt {
					t.Errorf("**الدين** %d والمنتظَر %d", got, c.debt)
				}
				assertNewViolations(t, h, base, m2Checks...)
			})
		}
	}
}
