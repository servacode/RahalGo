package qa

// ══════════════════════════════════════════════════════════════════════
// **النموذج ٢ صار الوحيد** — قرارُ المالك ٢٠٢٦-١٢-١١ (GOUT01..)
// ══════════════════════════════════════════════════════════════════════
//
// «من الكابتن ما بيدخل عالحسابات غير عمولة المتجر وأجرة التوصيل» — وثمنُ البضاعة بين الكابتن والمتجر
// والزبون برّا الحسابات:
//
//	GOUT01  كلُّ طلبٍ جديدٍ نموذجُه ٢ بلا مفتاح — والمفتاحُ `finance.goods_outside` حُذف من الفهرس
//	GOUT02  دينُ المتجر القديم لا يُقتطع من دفعة الكابتن — يدفع حقَّه كاملاً، والدينُ يبقى للإدارة
//	GOUT03  طلبٌ انتقل بعد الاستلام: صندوقُ الأوّل (دفع للمتجر) العمولة، والثاني (سلّم) الأجرة وأجرُه له
//	GOUT04  كشفُ نقد الكابتن: كلُّ سطرٍ بما يخصّه، وحصّةُ المنصّة من الأجرة على سطر من سلّم

import (
	"net/http"
	"testing"

	"github.com/servacode/rahalgo/backend/internal/obligations"
	"github.com/servacode/rahalgo/backend/internal/settings"
)

// goutPrep **منصّةٌ بخزينةٍ ومتجرٌ بعمولة ١٠٪ وصنفٌ بلا هامش** (كلفتُه = سعرُ الزبون = ١٠٠٠٠).
func goutPrep(t *testing.T, h *Harness) (*Merchant, *Item) {
	t.Helper()
	wsPrep(t, h)
	m := h.Factory().Merchant(Commission(10))
	return m, h.NewItemPriced(m, 10_000, 10_000)
}

// goutBox **ما قُيّد في صندوق كابتنٍ عن الطلب** (`order_collection`).
func goutBox(t *testing.T, h *Harness, oid, driverID string) int64 {
	t.Helper()
	var n int64
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT COALESCE(sum(amount), 0) FROM driver_cash_entries
		 WHERE ref = $1 AND kind = 'order_collection' AND driver_id = $2::uuid`, oid, driverID).Scan(&n); err != nil {
		t.Fatalf("قراءةُ الصندوق: %v", err)
	}
	return n
}

// GOUT01 · لا مفتاح، وكلُّ طلبٍ جديدٍ من النموذج ٢.
func TestGOUT01_EveryNewOrderIsModel2(t *testing.T) {
	h := New(t)
	_, item := goutPrep(t, h)
	if _, ok := settings.Lookup("finance.goods_outside"); ok {
		t.Errorf("**المفتاحُ `finance.goods_outside` ما زال في الفهرس** — يُنتظر حذفُه")
	}
	oid := wsMake(t, h, h.Customer(), wsBody(item, 1, "cash", ""), 0)
	if m := moneyModelOf(t, h, oid); m != 2 {
		t.Fatalf("**نموذجُ الطلب الجديد %d** — يُنتظر ٢ بلا أيّ مفتاح", m)
	}
}

// GOUT02 · دينُ المتجر لا يمرّ بدفعة الكابتن.
func TestGOUT02_StoreDebtNotTakenFromCaptainPayment(t *testing.T) {
	h := New(t)
	m, item := goutPrep(t, h)
	base := financialBaseline(t, h, m2Checks...)
	if _, err := obligations.Create(ctxBG(), h.Pool, obligations.PartyMerchant, m.ID, 4_000,
		obligations.CauseLegacy, "", nil); err != nil {
		t.Fatalf("زرعُ دين المتجر: %v", err)
	}
	oid := wsMake(t, h, h.Customer(), wsBody(item, 1, "cash", ""), 0)
	drv := h.driverOf(oid)
	wsDrive(t, h, oid, drv, "at_pickup")

	// ── ما يُقال للكابتن قبل الاستلام: حقُّ المتجر كاملاً بلا «دين سابق» ──
	o := pcommFind(h.GET("/api/v1/driver/orders", drv.Token).JSON(), oid)
	if o == nil {
		t.Fatalf("الطلبُ غائبٌ عن قائمة الكابتن")
	}
	pays, _ := o["pay_merchants"].([]any)
	if len(pays) != 1 {
		t.Fatalf("pay_merchants %v — يُنتظر متجرٌ واحد", o["pay_merchants"])
	}
	p, _ := pays[0].(map[string]any)
	if amt, _ := p["amount"].(float64); amt != 9_000 || p["debt_cut"] != nil {
		t.Errorf("**ما يدفعه الكابتنُ للمتجر %v ودينٌ مقتطَع %v** — يُنتظر ٩٠٠٠ كاملاً بلا اقتطاع", p["amount"], p["debt_cut"])
	}

	wsDrive(t, h, oid, drv, "picked_up", "on_the_way", "at_dropoff", "delivered")
	var reversed, reversals int64
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT COALESCE(sum(reversed_amount), 0),
		       (SELECT count(*) FROM merchant_settlement_reversals r
		          JOIN merchant_settlements x ON x.id = r.settlement_id WHERE x.order_id = $1::uuid)
		  FROM merchant_settlements WHERE order_id = $1::uuid`, oid).Scan(&reversed, &reversals); err != nil {
		t.Fatal(err)
	}
	if reversed != 0 || reversals != 0 {
		t.Errorf("**اقتُطع من حقّ المتجر %d (%d سطر)** — يُنتظر صفر", reversed, reversals)
	}
	debt, err := obligations.Balance(ctxBG(), h.Pool, obligations.PartyMerchant, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if debt != 4_000 {
		t.Errorf("**دينُ المتجر بعد التسليم %d** — يُنتظر ٤٠٠٠ كما هو (الإدارةُ تحصّله لحالها)", debt)
	}
	// الصندوقُ: الأجرةُ والعمولةُ وحدَهما.
	if box := goutBox(t, h, oid, drv.ID); box != 300+1_000 {
		t.Errorf("**صندوقُ الكابتن %d** — يُنتظر الأجرة ٣٠٠ + العمولة ١٠٠٠ = ١٣٠٠", box)
	}
	assertNewViolations(t, h, base, m2Checks...)
}

// goutReassigned **طلبٌ نقداً استلمه كابتنٌ وسلّمه غيرُه** — النقلُ مباشرةً في القاعدة كما يُسند
// `driverOf` (اختبارُ المال لا غرفةِ الطوارئ).
func goutReassigned(t *testing.T, h *Harness, item *Item) (oid string, a, b *User) {
	t.Helper()
	oid = wsMake(t, h, h.Customer(), wsBody(item, 1, "cash", ""), 0)
	a = h.driverOf(oid)
	wsDrive(t, h, oid, a, "at_pickup", "picked_up")
	b = h.NewUser("driver")
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET driver_id = $2::uuid WHERE id = $1::uuid`, oid, b.ID); err != nil {
		t.Fatalf("نقلُ الطلب: %v", err)
	}
	wsDrive(t, h, oid, b, "on_the_way", "at_dropoff", "delivered")
	return oid, a, b
}

// GOUT03 · طلبٌ انتقل بعد الاستلام: كلُّ كابتنٍ بما يخصّه.
func TestGOUT03_ReassignedOrderSplitsCommissionAndFee(t *testing.T) {
	h := New(t)
	_, item := goutPrep(t, h)
	base := financialBaseline(t, h, m2Checks...)
	oid, a, b := goutReassigned(t, h, item)

	if box := goutBox(t, h, oid, a.ID); box != 1_000 {
		t.Errorf("**صندوقُ الأوّل (دفع للمتجر) %d** — يُنتظر العمولة ١٠٠٠", box)
	}
	if box := goutBox(t, h, oid, b.ID); box != 300 {
		t.Errorf("**صندوقُ الثاني (سلّم) %d** — يُنتظر الأجرة ٣٠٠ وحدَها (ثمنُ البضاعة بينهما برّا الحسابات)", box)
	}
	var driverFee, earnedB, earnedA, debts, profit int64
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT o.driver_fee,
		       COALESCE((SELECT sum(amount) FROM wallet_transactions
		                  WHERE ref = $1 AND kind = 'driver_earning' AND user_id = $2::uuid), 0),
		       COALESCE((SELECT sum(amount) FROM wallet_transactions
		                  WHERE ref = $1 AND kind = 'driver_earning' AND user_id = $3::uuid), 0),
		       (SELECT count(*) FROM order_driver_debts WHERE order_id = $1::uuid),
		       COALESCE((SELECT sum(amount) FROM wallet_transactions WHERE ref = $1 AND kind = 'platform_profit'), 0)
		  FROM orders o WHERE o.id = $1::uuid`, oid, b.ID, a.ID).
		Scan(&driverFee, &earnedB, &earnedA, &debts, &profit); err != nil {
		t.Fatal(err)
	}
	if earnedB != driverFee || earnedA != 0 {
		t.Errorf("أجرُ الكابتن: الثاني %d والأوّل %d — يُنتظر الثاني %d كاملاً", earnedB, earnedA, driverFee)
	}
	if debts != 0 {
		t.Errorf("«ديون الطلبات» %d — يُنتظر صفر (الزبونُ دفع نقداً)", debts)
	}
	// ربحُ المنصّة = العمولة + حصّتُها من الأجرة.
	if want := 1_000 + 300 - driverFee; profit != want {
		t.Errorf("ربحُ المنصّة %d — يُنتظر العمولة ١٠٠٠ + الأجرة ٣٠٠ − أجرُ الكابتن %d = %d", profit, driverFee, want)
	}
	assertNewViolations(t, h, base, m2Checks...)
}

// GOUT04 · كشفُ النقد: سطرُ الأوّل عمولةٌ كلُّه، وسطرُ الثاني أجرةٌ ومعه حصّةُ المنصّة.
func TestGOUT04_CashStatementPartsPerCaptain(t *testing.T) {
	h := New(t)
	_, item := goutPrep(t, h)
	oid, a, b := goutReassigned(t, h, item)
	admin := h.NewUser("admin")
	var driverFee int64
	if err := h.Pool.QueryRow(ctxBG(), `SELECT driver_fee FROM orders WHERE id = $1::uuid`, oid).Scan(&driverFee); err != nil {
		t.Fatal(err)
	}
	entry := func(u *User) map[string]any {
		t.Helper()
		r := h.GET("/api/v1/admin/drivers/"+u.ID+"/cash", admin.Token)
		if r.Code != http.StatusOK {
			t.Fatalf("كشفُ النقد: %s", r)
		}
		list, _ := r.JSON()["entries"].([]any)
		for _, x := range list {
			e, _ := x.(map[string]any)
			if e["kind"] == "order_collection" && e["order_id"] == oid {
				return e
			}
		}
		t.Fatalf("لا سطرَ تحصيلٍ للطلب في كشف %s: %s", u.ID, r)
		return nil
	}
	ea, eb := entry(a), entry(b)
	if ea["fee_part"] != 0.0 || ea["commission_part"] != 1_000.0 || ea["platform_share"] != nil {
		t.Errorf("**سطرُ الأوّل** أجرة %v عمولة %v حصّة %v — يُنتظر ٠ و١٠٠٠ وبلا حصّة",
			ea["fee_part"], ea["commission_part"], ea["platform_share"])
	}
	if eb["fee_part"] != 300.0 || eb["commission_part"] != 0.0 || eb["platform_share"] != float64(300-driverFee) {
		t.Errorf("**سطرُ الثاني** أجرة %v عمولة %v حصّة %v — يُنتظر ٣٠٠ و٠ و%d",
			eb["fee_part"], eb["commission_part"], eb["platform_share"], 300-driverFee)
	}
	if ea["money_model"] != 2.0 || eb["money_model"] != 2.0 {
		t.Errorf("نموذجُ المال في الكشف %v / %v — يُنتظر ٢", ea["money_model"], eb["money_model"])
	}
}
