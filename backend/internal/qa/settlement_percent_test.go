package qa

// ══════════════════════════════════════════════════════════════════════
// **نسبةُ المتجر تتثبّت لحظةَ الاستلام** — خلل PD-1 (٢٠٢٦-١١-٠٥)
// ══════════════════════════════════════════════════════════════════════
//
// **كان التسليمُ يسقط** إن بدّل المندوبُ أو الأدمنُ نسبةَ عمولة المتجر بعد أن استلم السائقُ
// منه: نداءُ التسوية الاحتياطيُّ عند التسليم يُعيد حسابَ حقّ المتجر بالنسبة الحيّة، ويجد الصفَّ
// المقيَّد عند الاستلام بمبلغٍ آخر — `XS-1` ⇒ ٥٠٠، **والسائقُ لا يستطيع «سلّمت»** حتّى تُعاد
// النسبة.
//
// **وصار**: النسبةُ تُكتب في صفّ التسوية (`merchant_settlements.commission_percent`) وتُقرأ منه.
// الطلبُ المستلَمُ يبقى على نسبة استلامه، **والجديدةُ تسري على كلّ طلبٍ لم يُستلم بعد.**

import (
	"net/http"
	"os"
	"testing"
)

// pd1Steps **يقود الطلبَ بانتقالات السائق الحقيقيّة** — ويسقط عند أوّل ردّ.
func pd1Steps(t *testing.T, h *Harness, oid string, drv *User, steps ...string) {
	t.Helper()
	for _, to := range steps {
		if to == "delivered" {
			h.authorizeProofExempt(oid)
		}
		if got := h.POST("/api/v1/driver/orders/"+oid+"/transition", drv.Token,
			map[string]any{"to": to}); got.Code >= 400 {
			t.Fatalf("الانتقالُ إلى %s رُدّ: %s", to, got)
		}
	}
}

// pd1Row **صفُّ تسوية المتجر في الطلب** — مبلغُه وطريقتُه ونسبتُه نصّاً (فارغةٌ إن لم تُكتب).
func pd1Row(t *testing.T, h *Harness, oid, merchantID string) (amount int64, method, pct string) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT amount + adjusted_amount, method, COALESCE(commission_percent::text, '')
		  FROM merchant_settlements WHERE order_id = $1::uuid AND merchant_id = $2::uuid`,
		oid, merchantID).Scan(&amount, &method, &pct); err != nil {
		t.Fatalf("صفُّ التسوية: %v", err)
	}
	return amount, method, pct
}

// TestCommissionChangeAfterPickupStillDelivers **T0a — استلامٌ بعشرة، ثمّ تبديلُ النسبة إلى
// خمسة، ثمّ التسليم ⇒ يُسلَّم، وحقُّ المتجر وعمولةُ المنصّة بعشرة.** بالطريقين: تبديلُ المندوب
// لمتجرٍ «محفظة» وتبديلُ الأدمن لمتجرٍ «نقداً». **وطلبٌ بعد التبديل يُسوّى بالخمسة.**
func TestCommissionChangeAfterPickupStillDelivers(t *testing.T) {
	for _, tc := range []struct {
		name, by, method string
		earningKind      string
	}{
		{"rep_patch_wallet_store", "rep", "wallet", "merchant_earning"},
		{"admin_patch_cash_store", "admin", "cash", "merchant_cash_accrued"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := New(t)
			// **طلبٌ قديمٌ من النموذج ١** — فرعُه باقٍ لما فُتح قبل ٢٠٢٦-١٢-١١ (`LegacyMoneyModel`).
			h.LegacyMoneyModel()
			treasury(t, h)
			h.Setting("merchants.commission_percent", "10")
			f := h.Factory()
			rep := h.NewUser("sales")
			admin := h.NewUser("admin")
			m := f.Merchant(OwnedByRep(rep.ID), Commission(10))
			if tc.method == "cash" {
				coSetCash(t, h, m.ID)
			}
			item := h.NewItemFor(m, 10_000)
			base := financialBaseline(t, h)

			cust := h.Customer()
			made := h.POSTKey("/api/v1/orders", cust.Token, uniq("pd1"), orderBody(item, 1))
			if made.Code >= 400 {
				t.Fatalf("إنشاءُ الطلب: %s", made)
			}
			oid, _ := made.JSON()["id"].(string)
			drv := h.driverOf(oid)
			pd1Steps(t, h, oid, drv, "at_pickup", "picked_up")

			// **عند الاستلام**: ١٠٬٠٠٠ − ١٠٪ = ٩٬٠٠٠ — **والنسبةُ مكتوبةٌ في الصفّ.**
			amount, method, pct := pd1Row(t, h, oid, m.ID)
			if amount != 9_000 || method != tc.method {
				t.Fatalf("صفُّ الاستلام: %d %s — يُنتظر 9000 %s", amount, method, tc.method)
			}
			if pct != "10.00" {
				t.Errorf("نسبةُ صفّ الاستلام %q — يُنتظر 10.00", pct)
			}

			// **ثمّ تُبدَّل النسبةُ والبضاعةُ في يد السائق.**
			var r Res
			if tc.by == "rep" {
				r = h.PATCH("/api/v1/rep/stores/"+m.ID+"/commission", rep.Token,
					map[string]any{"percent": 5})
			} else {
				r = h.PATCH("/api/v1/admin/merchants/"+m.ID, admin.Token,
					map[string]any{"commission_percent": 5})
			}
			if r.Code != http.StatusOK {
				t.Fatalf("تبديلُ النسبة (%s): %s", tc.by, r)
			}
			if got := merchantCommissionText(t, h, m.ID); got != "5.00" {
				t.Fatalf("نسبةُ المتجر بعد التبديل %q — يُنتظر 5.00", got)
			}

			// **والتسليمُ يمرّ** — كان يُردّ ٥٠٠ (XS-1: 9000 ≠ 9500).
			pd1Steps(t, h, oid, drv, "on_the_way", "at_dropoff", "delivered")
			if st := h.statusOf(oid); st != "delivered" {
				t.Fatalf("الحالُ %q — يُنتظر delivered", st)
			}
			amount, _, pct = pd1Row(t, h, oid, m.ID)
			if amount != 9_000 || pct != "10.00" {
				t.Errorf("صفُّ التسوية بعد التسليم: %d بنسبة %q — يُنتظر 9000 بنسبة 10.00", amount, pct)
			}
			if _, _, _, _, commission := coOrderMoney(t, h, oid); commission != 1_000 {
				t.Errorf("عمولةُ المنصّة %d — يُنتظر 1000 (نسبةُ الاستلام)", commission)
			}
			if got := ledgerByRef(t, h, oid, tc.earningKind); got != 9_000 {
				t.Errorf("قيدُ حقّ المتجر (%s) %d — يُنتظر 9000", tc.earningKind, got)
			}

			// **والنسبةُ الجديدة تسري على طلبٍ لم يُستلم بعد.**
			made2 := h.POSTKey("/api/v1/orders", cust.Token, uniq("pd1b"), orderBody(item, 1))
			if made2.Code >= 400 {
				t.Fatalf("إنشاءُ الطلب الثاني: %s", made2)
			}
			oid2, _ := made2.JSON()["id"].(string)
			deliverOrder(t, h, oid2, h.driverOf(oid2))
			if amount, _, pct := pd1Row(t, h, oid2, m.ID); amount != 9_500 || pct != "5.00" {
				t.Errorf("الطلبُ بعد التبديل: %d بنسبة %q — يُنتظر 9500 بنسبة 5.00", amount, pct)
			}
			if _, _, _, _, commission := coOrderMoney(t, h, oid2); commission != 500 {
				t.Errorf("عمولةُ الطلب بعد التبديل %d — يُنتظر 500", commission)
			}

			assertNewViolations(t, h, base)
		})
	}
}

// pd1Pct **نسبةُ صفّ التسوية نصّاً** — فارغةٌ إن لم تُكتب.
func pd1Pct(t *testing.T, h *Harness, oid, merchantID string) string {
	t.Helper()
	_, _, pct := pd1Row(t, h, oid, merchantID)
	return pct
}

// TestSettlementPercentBackfill **صفوفُ ما قبل الهجرة 0506 في طلبٍ لم يُسلَّم تُعبّأ نسبتُها.**
//
// طلبٌ استُلم قبل النشر صفُّه بلا نسبة، **فيبقى على الحيّة** — وتبديلُها قبل التسليم يُسقطه بـ
// XS-1 كما كان (خلل PD-1). **فالهجرةُ تكتب النسبةَ لصفوف الطلبات المفتوحة** — وتكتبها حيث تُعيد
// مبلغَ الصفّ بعينه وحدَه: **صفٌّ لا تطابقه النسبةُ الحاليّة** (بُدّلت بين الاستلام والنشر) **يبقى
// فارغاً** فلا تُثبَّت عليه نسبةٌ لم يُسوَّ بها، ويبقى علاجُه القديم (إعادةُ النسبة) نافعاً.
// **والمسلَّمُ لا يُمسّ.**
func TestSettlementPercentBackfill(t *testing.T) {
	h := New(t)
	treasury(t, h)
	h.Setting("merchants.commission_percent", "10")
	f := h.Factory()
	admin := h.NewUser("admin")
	open := f.Merchant(Commission(10))
	coSetCash(t, h, open.ID)
	moved := f.Merchant(Commission(10))
	itemOpen := h.NewItemFor(open, 10_000)
	itemMoved := h.NewItemFor(moved, 10_000)
	base := financialBaseline(t, h)
	cust := h.Customer()

	place := func(item *Item, key string) (string, *User) {
		t.Helper()
		made := h.POSTKey("/api/v1/orders", cust.Token, uniq(key), orderBody(item, 1))
		if made.Code >= 400 {
			t.Fatalf("إنشاءُ الطلب: %s", made)
		}
		oid, _ := made.JSON()["id"].(string)
		return oid, h.driverOf(oid)
	}
	// أ: مستلَمٌ من متجرٍ نقديّ — نسبتُه لم تتبدّل.
	oidA, drvA := place(itemOpen, "bfA")
	pd1Steps(t, h, oidA, drvA, "at_pickup", "picked_up")
	// ب: مستلَمٌ، **ونسبةُ متجره بُدّلت قبل النشر.**
	oidB, drvB := place(itemMoved, "bfB")
	pd1Steps(t, h, oidB, drvB, "at_pickup", "picked_up")
	// ج: مسلَّم.
	oidC, drvC := place(itemOpen, "bfC")
	deliverOrder(t, h, oidC, drvC)

	// **صفوفٌ كأنّها كُتبت قبل الهجرة** — بلا نسبة.
	if _, err := h.Pool.Exec(ctxBG(), `
		UPDATE merchant_settlements SET commission_percent = NULL
		 WHERE order_id = ANY($1::uuid[])`, []string{oidA, oidB, oidC}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctxBG(),
		`UPDATE merchants SET commission_percent = 5 WHERE id = $1::uuid`, moved.ID); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile("../migrate/migrations/0506_settlement_percent.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctxBG(), string(raw)); err != nil {
		t.Fatalf("الهجرة 0506: %v", err)
	}

	if got := pd1Pct(t, h, oidA, open.ID); got != "10.00" {
		t.Errorf("أ (مفتوحٌ، نسبتُه كما سُوّي) بعد الهجرة %q — يُنتظر 10.00", got)
	}
	if got := pd1Pct(t, h, oidB, moved.ID); got != "" {
		t.Errorf("ب (نسبتُه بُدّلت قبل النشر) بعد الهجرة %q — يُنتظر فارغاً: 5 لا تُعيد مبلغَ صفّه", got)
	}
	if got := pd1Pct(t, h, oidC, open.ID); got != "" {
		t.Errorf("ج (مسلَّم) بعد الهجرة %q — يُنتظر فارغاً: المسلَّمُ لا يُمسّ", got)
	}

	// **والتسليمُ بعد تبديل النسبة يمرّ** — كان يُردّ ٥٠٠ (XS-1: 9000 ≠ 9500).
	if r := h.PATCH("/api/v1/admin/merchants/"+open.ID, admin.Token,
		map[string]any{"commission_percent": 5}); r.Code != http.StatusOK {
		t.Fatalf("تبديلُ النسبة: %s", r)
	}
	pd1Steps(t, h, oidA, drvA, "on_the_way", "at_dropoff", "delivered")
	if amount, _, pct := pd1Row(t, h, oidA, open.ID); amount != 9_000 || pct != "10.00" {
		t.Errorf("أ بعد التسليم: %d بنسبة %q — يُنتظر 9000 بنسبة 10.00", amount, pct)
	}
	if _, _, _, _, commission := coOrderMoney(t, h, oidA); commission != 1_000 {
		t.Errorf("عمولةُ أ %d — يُنتظر 1000 (نسبةُ الاستلام)", commission)
	}

	// **وعلاجُ ب القديمُ باقٍ**: تُعاد النسبةُ فيُسلَّم.
	if _, err := h.Pool.Exec(ctxBG(),
		`UPDATE merchants SET commission_percent = 10 WHERE id = $1::uuid`, moved.ID); err != nil {
		t.Fatal(err)
	}
	pd1Steps(t, h, oidB, drvB, "on_the_way", "at_dropoff", "delivered")

	assertNewViolations(t, h, base)
}

// pd1Money **عمولةُ المنصّة وصافي المتجر ونسبتُه كما يردّها بابٌ للطلب.**
func pd1Money(t *testing.T, h *Harness, path, token string) (commission, net, pct float64) {
	t.Helper()
	r := h.GET(path, token)
	if r.Code != http.StatusOK {
		t.Fatalf("%s: %s", path, r)
	}
	j := r.JSON()
	commission, _ = j["platform_commission"].(float64)
	net, _ = j["merchant_net"].(float64)
	pct, _ = j["commission_percent"].(float64)
	return commission, net, pct
}

// TestCommissionShownAtSettledPercent **ما يُعرض للمكتب وللمتجر بعد الاستلام بنسبة الاستلام.**
//
// المتجرُ «نقداً» سُوّي عند الاستلام بعشرة (٩٬٠٠٠ دفعها السائق)، **ثمّ بُدّلت نسبتُه إلى خمسة.**
// كان كرتُ الطلب في اللوحة (`fillOrderCommission`) وبطاقةُ المتجر (`fillMerchantMoney`) يحسبان
// بالحيّة: عمولة ٥٠٠ وصافٍ ٩٬٥٠٠ — **والدفترُ ٩٬٠٠٠، فيقرأ المتجرُ غيرَ ما قبض.** ⇒ ١٬٠٠٠ و٩٬٠٠٠
// قبل التسليم وبعده؛ **وطلبٌ لم يُستلم بعد يُعرض بالحيّة.**
func TestCommissionShownAtSettledPercent(t *testing.T) {
	h := New(t)
	treasury(t, h)
	h.Setting("merchants.commission_percent", "10")
	f := h.Factory()
	admin := h.NewUser("admin")
	m := f.Merchant(Commission(10))
	coSetCash(t, h, m.ID)
	item := h.NewItemFor(m, 10_000)
	base := financialBaseline(t, h)
	cust := h.Customer()

	made := h.POSTKey("/api/v1/orders", cust.Token, uniq("pd1v"), orderBody(item, 1))
	if made.Code >= 400 {
		t.Fatalf("إنشاءُ الطلب: %s", made)
	}
	oid, _ := made.JSON()["id"].(string)
	drv := h.driverOf(oid)
	pd1Steps(t, h, oid, drv, "at_pickup", "picked_up")
	if r := h.PATCH("/api/v1/admin/merchants/"+m.ID, admin.Token,
		map[string]any{"commission_percent": 5}); r.Code != http.StatusOK {
		t.Fatalf("تبديلُ النسبة: %s", r)
	}

	check := func(when string) {
		t.Helper()
		for _, v := range []struct{ who, path, token string }{
			{"المكتب", "/api/v1/admin/orders/" + oid, admin.Token},
			{"المتجر", "/api/v1/merchant/orders/" + oid, m.Owner.Token},
		} {
			c, n, p := pd1Money(t, h, v.path, v.token)
			if c != 1_000 || n != 9_000 || p != 10 {
				t.Errorf("%s %s: عمولة %v · صافٍ %v · نسبة %v — يُنتظر 1000 · 9000 · 10 (نسبةُ الاستلام)",
					v.who, when, c, n, p)
			}
		}
	}
	check("بعد الاستلام")
	pd1Steps(t, h, oid, drv, "on_the_way", "at_dropoff", "delivered")
	check("بعد التسليم")

	// **وطلبٌ لم يُستلم بعدُ بالنسبة الحاليّة.**
	made2 := h.POSTKey("/api/v1/orders", cust.Token, uniq("pd1v2"), orderBody(item, 1))
	if made2.Code >= 400 {
		t.Fatalf("إنشاءُ الطلب الثاني: %s", made2)
	}
	oid2, _ := made2.JSON()["id"].(string)
	for _, v := range []struct{ who, path, token string }{
		{"المكتب", "/api/v1/admin/orders/" + oid2, admin.Token},
		{"المتجر", "/api/v1/merchant/orders/" + oid2, m.Owner.Token},
	} {
		if c, n, p := pd1Money(t, h, v.path, v.token); c != 500 || n != 9_500 || p != 5 {
			t.Errorf("%s قبل الاستلام: عمولة %v · صافٍ %v · نسبة %v — يُنتظر 500 · 9500 · 5", v.who, c, n, p)
		}
	}

	assertNewViolations(t, h, base)
}
