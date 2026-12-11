package qa

// ══════════════════════════════════════════════════════════════════════
// **قبضُ مستحقّات الكابتن: يومي · أسبوعي · شهري** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — `PAYC`
// ══════════════════════════════════════════════════════════════════════
//
// يومي ⇐ حصّتُه من الأجرة بتضلّ بجيبه (`driver_fee_cash` −K بالمحفظة و`driver_fee_kept` −K بالصندوق)،
// وصندوقُه بيطالبه بحصّة المنصّة بس. أسبوعي/شهري ⇐ متل اليوم، والإدارةُ بتدفع بيوم الدفع بـ«دفعت».
// **والدورةُ تنلقط على الطلب لحظةَ إسناده** — فالتغييرُ بيمشي من الطلب الجاي.
// وكلُّ سيناريو مال يُختم بثوابت الدفتر بلا خرقٍ جديد (ومنها FI-18).

import (
	"net/http"
	"testing"
	"time"

	"github.com/servacode/rahalgo/backend/internal/obligations"
)

var paycChecks = []string{"FI-03", "FI-04", "FI-05", "FI-06", "FI-09", "FI-10", "FI-13", "FI-14", "FI-15", "FI-17", "FI-18"}

// paycApp **ترويسةُ نسخة كابتنٍ تعرف الاختيار** (٣٣ فما فوق).
var paycApp = map[string]string{"X-RahalGo-Client": "rahalgo-driver", "X-RahalGo-Version": "33"}

func paycSet(t *testing.T, h *Harness, drv *User, cycle string) Res {
	t.Helper()
	return h.Call("PUT", "/api/v1/driver/payout-cycle", drv.Token, map[string]any{"cycle": cycle}, paycApp)
}

func paycDriver(t *testing.T, h *Harness, cycle string) *User {
	t.Helper()
	d := h.NewUser("driver")
	if cycle != "weekly" {
		if r := paycSet(t, h, d, cycle); r.Code != http.StatusOK {
			t.Fatalf("اختيارُ الدورة %s: %s", cycle, r)
		}
	}
	return d
}

// paycAssign **إسنادٌ بالقاعدة كـ`driverOf`** — والمُطلِقُ يلقط دورةَ الكابتن على الطلب.
func paycAssign(t *testing.T, h *Harness, oid string, drv *User) {
	t.Helper()
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET driver_id = $2::uuid, status = 'assigned' WHERE id = $1::uuid`,
		oid, drv.ID); err != nil {
		t.Fatalf("الإسناد: %v", err)
	}
}

// paycPrep **أجرةٌ ٣٠٠ ومتجرٌ بعمولة ١٠٪** — والنموذجُ المطلوب.
func paycPrep(t *testing.T, h *Harness, model int) *Item {
	t.Helper()
	wsPrep(t, h)
	if model == 2 {
		h.Setting("finance.goods_outside", "true")
	} else {
		h.Setting("finance.goods_outside", "false")
	}
	m := h.Factory().Merchant(Commission(10))
	return h.NewItemPriced(m, 10_000, 11_000)
}

func paycOrder(t *testing.T, h *Harness, item *Item, drv *User) string {
	t.Helper()
	oid := wsMake(t, h, h.Customer(), wsBody(item, 1, "cash", ""), 0)
	paycAssign(t, h, oid, drv)
	return oid
}

type paycFacts struct {
	cycle                              string
	driverFee, walletNet, earned, kept int64
	box, keptBox, profit               int64
}

func paycRead(t *testing.T, h *Harness, oid, drvID string) paycFacts {
	t.Helper()
	var f paycFacts
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT COALESCE(o.payout_cycle, ''), o.driver_fee,
		  COALESCE((SELECT sum(amount) FROM wallet_transactions WHERE ref = $1 AND user_id = $2::uuid), 0)::bigint,
		  COALESCE((SELECT sum(amount) FROM wallet_transactions WHERE ref = $1 AND user_id = $2::uuid
		              AND kind = 'driver_earning'), 0)::bigint,
		  COALESCE((SELECT -sum(amount) FROM wallet_transactions WHERE ref = $1 AND user_id = $2::uuid
		              AND kind = 'driver_fee_cash'), 0)::bigint,
		  COALESCE((SELECT sum(amount) FROM driver_cash_entries WHERE ref = $1 AND driver_id = $2::uuid), 0)::bigint,
		  COALESCE((SELECT -sum(amount) FROM driver_cash_entries WHERE ref = $1 AND driver_id = $2::uuid
		              AND kind = 'driver_fee_kept'), 0)::bigint,
		  COALESCE((SELECT sum(amount) FROM wallet_transactions WHERE ref = $1 AND kind = 'platform_profit'), 0)::bigint
		FROM orders o WHERE o.id = $1::uuid`, oid, drvID).
		Scan(&f.cycle, &f.driverFee, &f.walletNet, &f.earned, &f.kept, &f.box, &f.keptBox, &f.profit); err != nil {
		t.Fatalf("وقائعُ الطلب: %v", err)
	}
	return f
}

// paycDaily **طلبٌ يوميٌّ مسلَّم**: أجرُه كلُّه بجيبه، ومحفظتُه ما تحرّكت، والسطران متساويان.
func paycDaily(t *testing.T, label string, f paycFacts) {
	t.Helper()
	if f.cycle != "daily" || f.driverFee <= 0 || f.kept != f.driverFee || f.keptBox != f.kept || f.walletNet != 0 {
		t.Errorf("%s: %+v — يُنتظر يومي، وما انصرف = أجرُه = سطرُ الصندوق، ومحفظتُه من الطلب صفر", label, f)
	}
}

func paycOrderView(t *testing.T, h *Harness, drv *User, oid string, headers map[string]string) map[string]any {
	t.Helper()
	r := h.Call("GET", "/api/v1/driver/orders", drv.Token, nil, headers)
	if r.Code != http.StatusOK {
		t.Fatalf("قائمةُ الكابتن: %s", r)
	}
	for _, x := range mdList(r) {
		if m, _ := x.(map[string]any); m != nil && m["id"] == oid {
			return m
		}
	}
	t.Fatalf("الطلبُ ليس بقائمة الكابتن: %s", r)
	return nil
}

// TestPAYC01_DailyKeepsFeeWeeklyUnchanged **يومي: صندوقُه بيطالبه بحصّة المنصّة بس، ومحفظتُه ما بتزيد ·
// أسبوعي متل اليوم** — بالنموذجين ١ و٢، وربحُ المنصّة نفسُه بالحالتين. **وبطاقةُ «شو بتسلّم»** للنسخة ٣٣.
func TestPAYC01_DailyKeepsFeeWeeklyUnchanged(t *testing.T) { paycKeepsFee(t, 1) }

// TestPAYC01b_DailyKeepsFeeModel2 **نفسُه بالنموذج ٢** (البضاعةُ خارجَ الدفتر).
func TestPAYC01b_DailyKeepsFeeModel2(t *testing.T) { paycKeepsFee(t, 2) }

// paycKeepsFee **مصنعٌ واحدٌ لكلّ فحص** — مصنعان بفحصٍ واحد بيتصادموا بالأرقام.
func paycKeepsFee(t *testing.T, model int) {
	h := New(t)
	{
		item := paycPrep(t, h, model)
		base := financialBaseline(t, h, paycChecks...)
		wd := paycDriver(t, h, "weekly")
		dd := paycDriver(t, h, "daily")
		ow := paycOrder(t, h, item, wd)
		od := paycOrder(t, h, item, dd)

		if model == 1 {
			v := paycOrderView(t, h, dd, od, paycApp)
			ho, _ := v["handover"].(map[string]any)
			if ho == nil || ho["keeps_fee"] != true || ho["cycle"] != "daily" || feeNum(ho, "store_commission") <= 0 ||
				feeNum(ho, "driver_fee") <= 0 {
				t.Errorf("**بطاقةُ التسليم للكابتن اليوميّ**: %v — يُنتظر يومي، بتاخد حصّتك، وعمولةُ متجرٍ موجبة", v["handover"])
			}
			if v := paycOrderView(t, h, wd, ow, paycApp); v["handover"] == nil || v["handover"].(map[string]any)["keeps_fee"] != false {
				t.Errorf("بطاقةُ الأسبوعيّ: %v — يُنتظر keeps_fee=false", v["handover"])
			}
			if v := paycOrderView(t, h, dd, od, nil); v["handover"] != nil {
				t.Errorf("**نسخةٌ قديمة وصلتها البطاقة**: %v", v["handover"])
			}
		}

		deliverOrder(t, h, ow, wd)
		deliverOrder(t, h, od, dd)
		fw, fd := paycRead(t, h, ow, wd.ID), paycRead(t, h, od, dd.ID)
		if fw.cycle != "weekly" || fw.kept != 0 || fw.keptBox != 0 || fw.walletNet != fw.driverFee {
			t.Errorf("نموذج %d أسبوعي: %+v — يُنتظر متل اليوم: أجرُه بمحفظته وما انصرف شي", model, fw)
		}
		paycDaily(t, "نموذج يومي", fd)
		if fd.driverFee != fw.driverFee || fd.box != fw.box-fd.driverFee {
			t.Errorf("نموذج %d: صندوقُ اليوميّ %d والأسبوعيّ %d وأجرُه %d — يُنتظر الفرقُ أجرَه بالضبط",
				model, fd.box, fw.box, fd.driverFee)
		}
		if fd.profit != fw.profit {
			t.Errorf("نموذج %d: ربحُ المنصّة يومي %d وأسبوعي %d — يُنتظر نفسَه", model, fd.profit, fw.profit)
		}
		var held int64
		_ = h.Pool.QueryRow(ctxBG(), `SELECT COALESCE((SELECT held FROM driver_cash_boxes WHERE driver_id = $1::uuid), 0)`,
			dd.ID).Scan(&held)
		if held != fd.box {
			t.Errorf("نموذج %d: صندوقُ اليوميّ كلُّه %d — يُنتظر %d (حصّةُ المنصّة وعمولةُ المتجر)", model, held, fd.box)
		}
		assertNewViolations(t, h, base, paycChecks...)
	}
}

// TestPAYC02_SwitchAppliesFromNextOrder **التغييرُ بيمشي من الطلب الجاي** — والمسنَدُ يبقى على لقطته.
func TestPAYC02_SwitchAppliesFromNextOrder(t *testing.T) {
	h := New(t)
	item := paycPrep(t, h, 1)
	base := financialBaseline(t, h, paycChecks...)
	drv := paycDriver(t, h, "weekly")

	if g := h.Call("GET", "/api/v1/driver/payout-cycle", drv.Token, nil, paycApp); g.Code != 200 ||
		g.JSON()["cycle"] != "weekly" || g.JSON()["available"] != true || g.JSON()["weekly_day"] != float64(4) {
		t.Fatalf("دورةُ الكابتن الجديد: %s — يُنتظر أسبوعي ومتاح ويومُ الدفع الخميس", g)
	}
	if g := h.GET("/api/v1/driver/payout-cycle", drv.Token); g.JSON()["available"] != false {
		t.Errorf("**نسخةٌ بلا ترويسة شافت الاختيار**: %s", g)
	}
	if r := paycSet(t, h, drv, "yearly"); r.Code != http.StatusBadRequest {
		t.Errorf("دورةٌ غريبة: %s — يُنتظر ٤٠٠", r)
	}

	first := paycOrder(t, h, item, drv)
	if r := paycSet(t, h, drv, "daily"); r.Code != 200 || r.JSON()["changed"] != true {
		t.Fatalf("التغييرُ ليومي: %s", r)
	}
	if r := paycSet(t, h, drv, "daily"); r.JSON()["changed"] != false {
		t.Errorf("نفسُ الدورة مرّتين: %s — يُنتظر changed=false", r)
	}
	deliverOrder(t, h, first, drv)
	if f := paycRead(t, h, first, drv.ID); f.cycle != "weekly" || f.kept != 0 || f.walletNet != f.driverFee {
		t.Errorf("**الطلبُ المسنَدُ قبل التغيير صار يومي**: %+v", f)
	}
	next := paycOrder(t, h, item, drv)
	deliverOrder(t, h, next, drv)
	paycDaily(t, "الطلبُ الجاي", paycRead(t, h, next, drv.ID))

	// ورجوعُه أسبوعي بيمشي كمان من الجاي.
	if r := paycSet(t, h, drv, "weekly"); r.Code != 200 {
		t.Fatalf("رجوعُه أسبوعي: %s", r)
	}
	third := paycOrder(t, h, item, drv)
	deliverOrder(t, h, third, drv)
	if f := paycRead(t, h, third, drv.ID); f.cycle != "weekly" || f.kept != 0 {
		t.Errorf("بعد رجوعه أسبوعي: %+v", f)
	}
	var audits int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM audit_log WHERE action = 'driver.payout_cycle_changed'
		AND entity_id = $1`, drv.ID).Scan(&audits)
	if audits != 2 {
		t.Errorf("سجلُّ التغيير %d — يُنتظر ٢", audits)
	}
	assertNewViolations(t, h, base, paycChecks...)
}

// TestPAYC03_AllDailyButton **«خلص»: كلُّ الكباتن يومي** — للأدمن وحدَه، وبتأكيد، وبعدها بيختار كلّ واحد.
func TestPAYC03_AllDailyButton(t *testing.T) {
	h := New(t)
	// **القاعدةُ مشتركة** — ترجع دوراتُ الكباتن كما كانت بعد الفحص.
	before := map[string]string{}
	rows, err := h.Pool.Query(ctxBG(), `SELECT u.id::text, u.payout_cycle FROM users u
		WHERE u.payout_cycle <> 'daily' AND EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role_code = 'driver')`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, c string
		_ = rows.Scan(&id, &c)
		before[id] = c
	}
	rows.Close()
	t.Cleanup(func() {
		for id, c := range before {
			_, _ = h.Pool.Exec(ctxBG(), `UPDATE users SET payout_cycle = $2 WHERE id = $1::uuid`, id, c)
		}
	})

	a := paycDriver(t, h, "weekly")
	b := paycDriver(t, h, "monthly")
	before[a.ID], before[b.ID] = "weekly", "monthly"
	ops := h.NewUser("operations")
	if r := h.POST("/api/v1/admin/captain-payouts/all-daily", ops.Token, map[string]any{"confirm": true}); r.Code != http.StatusForbidden {
		t.Errorf("**موظّفٌ ضغط «خلص»**: %s — يُنتظر ٤٠٣", r)
	}
	admin := h.NewUser("admin")
	if r := h.POST("/api/v1/admin/captain-payouts/all-daily", admin.Token, map[string]any{}); r.Err() != "all_daily_confirm" {
		t.Errorf("بلا تأكيد: %s — يُنتظر all_daily_confirm", r)
	}
	r := h.POST("/api/v1/admin/captain-payouts/all-daily", admin.Token, map[string]any{"confirm": true})
	if r.Code != 200 || feeNum(r.JSON(), "switched") < 2 {
		t.Fatalf("«خلص»: %s", r)
	}
	for _, d := range []*User{a, b} {
		if g := h.Call("GET", "/api/v1/driver/payout-cycle", d.Token, nil, paycApp); g.JSON()["cycle"] != "daily" {
			t.Errorf("بعد «خلص» الكابتن %s: %s — يُنتظر يومي", d.ID, g)
		}
	}
	var left int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM users u WHERE u.payout_cycle <> 'daily'
		AND EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role_code = 'driver')`).Scan(&left)
	if left != 0 {
		t.Errorf("**بقي %d كابتن مو يومي بعد «خلص»**", left)
	}
	var audits int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM audit_log WHERE action = 'drivers.payout_cycle_all_daily'
		AND actor_user_id = $1::uuid`, admin.ID).Scan(&audits)
	if audits != 1 {
		t.Errorf("سجلُّ «خلص» %d — يُنتظر ١", audits)
	}
	// **وبعدها بيرجع يختار.**
	if r := paycSet(t, h, a, "weekly"); r.Code != 200 || r.JSON()["changed"] != true {
		t.Errorf("الاختيارُ بعد «خلص»: %s", r)
	}
}

// TestPAYC04_DailyWithDebtOrAdvance **دينٌ قديم أو سلفة: بيسلّم أكتر لحتّى يخلصوا** — والالتزامُ متّسق.
func TestPAYC04_DailyWithDebtOrAdvance(t *testing.T) {
	h := New(t)
	item := paycPrep(t, h, 1)
	base := financialBaseline(t, h, paycChecks...)

	// ── دينٌ أصغر من أجره: ما بيضلّ معه غير الباقي ──────────────────────
	small := paycDriver(t, h, "daily")
	if _, err := obligations.Create(ctxBG(), h.Pool, obligations.PartyDriver, small.ID, 100, obligations.CauseLegacy, "", nil); err != nil {
		t.Fatalf("الدين: %v", err)
	}
	o1 := paycOrder(t, h, item, small)
	deliverOrder(t, h, o1, small)
	f := paycRead(t, h, o1, small.ID)
	if f.earned != f.driverFee-100 || f.kept != f.driverFee-100 || f.keptBox != f.kept || f.walletNet != 0 {
		t.Errorf("دينٌ ١٠٠: %+v — يُنتظر الأجرُ ناقص ١٠٠ والباقي معه، ومحفظتُه صفر", f)
	}
	if left, err := obligations.Balance(ctxBG(), h.Pool, obligations.PartyDriver, small.ID); err != nil || left != 0 {
		t.Errorf("**الدينُ ما تسوّى**: %d (%v)", left, err)
	}

	// ── دينٌ أكبر من أجره: بيسلّم كلّ النقد، والباقي من الدين مفتوح ─────────
	big := paycDriver(t, h, "daily")
	if _, err := obligations.Create(ctxBG(), h.Pool, obligations.PartyDriver, big.ID, 5_000, obligations.CauseLegacy, "", nil); err != nil {
		t.Fatalf("الدين: %v", err)
	}
	o2 := paycOrder(t, h, item, big)
	deliverOrder(t, h, o2, big)
	g := paycRead(t, h, o2, big.ID)
	if g.kept != 0 || g.keptBox != 0 || g.earned != 0 {
		t.Errorf("دينٌ ٥٠٠٠: %+v — يُنتظر الأجرُ كلُّه للدين وما بيضلّ معه شي", g)
	}
	if left, _ := obligations.Balance(ctxBG(), h.Pool, obligations.PartyDriver, big.ID); left != 5_000-g.driverFee {
		t.Errorf("باقي الدين %d — يُنتظر %d", left, 5_000-g.driverFee)
	}

	// ── سلفة ٥٠٠: الأجرُ بيسدّها، وما بيضلّ معه شي ─────────────────────────
	adv := paycDriver(t, h, "daily")
	fin, approver := h.NewUser("finance"), h.NewUser("admin")
	r := walletPropose(h, fin, adv.ID, map[string]any{"amount": 500, "kind": "advance", "note": "سلفة PAYC"})
	if r.Code != 201 {
		t.Fatalf("السلفة: %s", r)
	}
	reqID, _ := r.JSON()["request_id"].(string)
	if ok := h.POST("/api/v1/admin/wallet-requests/"+reqID+"/approve", approver.Token, map[string]any{}); ok.Code != 200 {
		t.Fatalf("موافقةُ السلفة: %s", ok)
	}
	o3 := paycOrder(t, h, item, adv)
	deliverOrder(t, h, o3, adv)
	a := paycRead(t, h, o3, adv.ID)
	if a.kept != 0 || a.keptBox != 0 || a.walletNet != a.driverFee {
		t.Errorf("سلفة: %+v — يُنتظر الأجرُ يسدّ السلفة وما بيضلّ معه شي", a)
	}
	if b := walletBalance(t, h, adv.ID); b != -500+a.driverFee {
		t.Errorf("محفظتُه بعد التسليم %d — يُنتظر %d", b, -500+a.driverFee)
	}
	assertNewViolations(t, h, base, paycChecks...)
}

// TestPAYC05_FeeEditBeforeAndAfterDelivery **تعديلُ الأجرة قبل التسليم: بيضلّ معه الأجرُ الجديد ·
// وبعد التسليم مرفوض.**
func TestPAYC05_FeeEditBeforeAndAfterDelivery(t *testing.T) {
	h := New(t)
	item := paycPrep(t, h, 1)
	base := financialBaseline(t, h, paycChecks...)
	drv := paycDriver(t, h, "daily")
	admin := h.NewUser("admin")
	oid := paycOrder(t, h, item, drv)
	old := paycRead(t, h, oid, drv.ID).driverFee
	if r := feeEditCall(h, admin.Token, oid, 600, false); r.Code != http.StatusOK {
		t.Fatalf("تعديلُ الأجرة قبل التسليم: %s", r)
	}
	deliverOrder(t, h, oid, drv)
	f := paycRead(t, h, oid, drv.ID)
	if f.driverFee <= old {
		t.Errorf("أجرُ الكابتن بعد الزيادة %d وقبلها %d — يُنتظر أكبر", f.driverFee, old)
	}
	paycDaily(t, "بعد تعديل الأجرة", f)
	if r := feeEditCall(h, admin.Token, oid, 900, false); r.Code < 400 {
		t.Errorf("**تعديلُ الأجرة بعد التسليم مرّ**: %s", r)
	}
	if g := paycRead(t, h, oid, drv.ID); g != f {
		t.Errorf("**الطلبُ المسلَّم تحرّك بتعديلٍ مرفوض**: %+v ← %+v", f, g)
	}
	assertNewViolations(t, h, base, paycChecks...)
}

// TestPAYC06_UndeliverDailyLikeWeekly **«تصحيح: الطلب انلغى» على طلبٍ يومي** — بيرجع الأجرُ المنصرف،
// وشكلُ القيود بعده نفسُ شكل توأمه الأسبوعيّ.
func TestPAYC06_UndeliverDailyLikeWeekly(t *testing.T) {
	h := New(t)
	item := paycPrep(t, h, 1)
	base := financialBaseline(t, h, paycChecks...)
	admin := h.NewUser("admin")
	run := func(cycle string) (string, *User) {
		drv := paycDriver(t, h, cycle)
		oid := paycOrder(t, h, item, drv)
		deliverOrder(t, h, oid, drv)
		if r := undeliver(h, admin, oid, "الطلب انلغى والكابتن ضغط تم التسليم غلط"); r.Code >= 400 {
			t.Fatalf("التصحيح (%s): %s", cycle, r)
		}
		return oid, drv
	}
	od, dd := run("daily")
	ow, _ := run("weekly")
	f := paycRead(t, h, od, dd.ID)
	if f.kept != 0 || f.keptBox != 0 {
		t.Errorf("بعد التصحيح: ما انصرف %d وسطرُ الصندوق %d — يُنتظر رجوعُهما صفراً", f.kept, f.keptBox)
	}
	var lines int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM wallet_transactions WHERE ref = $1 AND kind = 'driver_fee_cash'`, od).Scan(&lines)
	if lines != 2 {
		t.Errorf("سطورُ القبض اليوميّ %d — يُنتظر ٢ (الصرفُ ورجوعُه)", lines)
	}
	sameShape(t, "اليوميّ المصحَّح", moneyShape(t, h, od), moneyShape(t, h, ow))
	// ونداءٌ تاني ما بيكتب شي.
	_ = undeliver(h, admin, od, "مرّة تانية")
	if g := paycRead(t, h, od, dd.ID); g != f {
		t.Errorf("**التصحيحُ التاني حرّك المال**: %+v ← %+v", f, g)
	}
	assertNewViolations(t, h, base, paycChecks...)
}

// TestPAYC07_CustomOrder **الشراءُ الخاصّ نقداً** — اليوميُّ بيخلّي أجره معه.
func TestPAYC07_CustomOrder(t *testing.T) {
	h := New(t)
	m2Prep(t, h)
	base := financialBaseline(t, h, paycChecks...)

	// ── الشراءُ الخاصّ نقداً ────────────────────────────────────────────
	dd := paycDriver(t, h, "daily")
	cc := h.Customer()
	h.Setting("delivery.fee", "700") // **أجرةُ الطلب الخاصّ الافتراضيّة = ما يوثّقه الكابتن** (الكابتنُ لا يغيّرها منذ ٢٠٢٦-١٢-١١)
	cx := h.POSTKey("/api/v1/orders/custom", cc.Token, uniq("payc"), customBody("أغراض من السوق — PAYC"))
	if cx.Code >= 400 {
		t.Fatalf("إنشاءُ الخاصّ: %s", cx)
	}
	cid, _ := cx.JSON()["id"].(string)
	paycAssign(t, h, cid, dd)
	if r := h.POST("/api/v1/driver/orders/"+cid+"/agree", dd.Token,
		map[string]any{"goods_amount": 5000, "fee": 700}); r.Code >= 400 {
		t.Fatalf("توثيقُ العرض: %s", r)
	}
	var ver int64
	const total = 5700
	_ = h.Pool.QueryRow(ctxBG(), `SELECT quote_version FROM orders WHERE id = $1::uuid`, cid).Scan(&ver)
	if r := h.POST("/api/v1/orders/"+cid+"/confirm-quote", cc.Token, map[string]any{
		"payment_method": "cash", "expected_total": total, "expected_quote_version": ver,
	}); r.Code >= 400 {
		t.Fatalf("تأكيدُ العرض: %s", r)
	}
	if v := paycOrderView(t, h, dd, cid, paycApp); v["handover"] == nil || v["handover"].(map[string]any)["keeps_fee"] != true {
		t.Errorf("بطاقةُ التسليم بالخاصّ: %v", v["handover"])
	}
	wsDrive(t, h, cid, dd, "picked_up", "on_the_way", "at_dropoff", "delivered")
	paycDaily(t, "الخاصّ", paycRead(t, h, cid, dd.ID))
	assertNewViolations(t, h, base, paycChecks...)
}

// TestPAYC07b_WhatsAppOrder **طلبُ واتساب من متجرنا** — اليوميُّ بيخلّي أجره معه.
func TestPAYC07b_WhatsAppOrder(t *testing.T) {
	h := New(t)
	wsPrep(t, h)
	h.Setting("finance.goods_outside", "true")
	base := financialBaseline(t, h, paycChecks...)
	c := newWAComm(t, h, "PAYC-واتساب", 1_000)
	wd := paycDriver(t, h, "daily")
	wid := c.ourStore(t, h, nil)
	paycAssign(t, h, wid, wd)
	if v := paycOrderView(t, h, wd, wid, paycApp); v["handover"] == nil || v["handover"].(map[string]any)["keeps_fee"] != true {
		t.Errorf("بطاقةُ التسليم بالواتساب: %v", v["handover"])
	}
	wsDrive(t, h, wid, wd, "at_pickup", "picked_up", "on_the_way", "at_dropoff", "delivered")
	paycDaily(t, "الواتساب", paycRead(t, h, wid, wd.ID))
	assertNewViolations(t, h, base, paycChecks...)
}

// TestPAYC08_PayoutDayListAndPaid **يومُ الدفع: المستحقّون بالقائمة و«دفعت»** بطريق طلبات السحب نفسِه.
func TestPAYC08_PayoutDayListAndPaid(t *testing.T) {
	h := New(t)
	item := paycPrep(t, h, 1)
	today := time.Now().In(time.FixedZone("Damascus", 3*3600))
	h.Setting("payouts.weekly_day", string(rune('0'+int(today.Weekday()))))
	h.Setting("payouts.monthly_day", "1")

	wd := paycDriver(t, h, "weekly")
	oid := paycOrder(t, h, item, wd)
	deliverOrder(t, h, oid, wd)
	fee := paycRead(t, h, oid, wd.ID).driverFee
	md := paycDriver(t, h, "monthly")
	h.Factory().Credit(md.ID, 400, "adjustment")
	dd := paycDriver(t, h, "daily")
	h.Factory().Credit(dd.ID, 400, "adjustment")

	admin := h.NewUser("admin")
	find := func(r Res, id string) map[string]any {
		list, _ := r.JSON()["due"].([]any)
		for _, x := range list {
			if m, _ := x.(map[string]any); m != nil && m["driver_id"] == id {
				return m
			}
		}
		return nil
	}
	list := h.GET("/api/v1/admin/captain-payouts", admin.Token)
	if list.Code != 200 {
		t.Fatalf("القائمة: %s", list)
	}
	w := find(list, wd.ID)
	if w == nil || feeNum(w, "amount") != fee || w["cycle"] != "weekly" || w["due_date"] != today.Format("2006-01-02") || w["overdue"] != false {
		t.Errorf("الأسبوعيّ بالقائمة: %v — يُنتظر مستحقٌّ اليوم بـ%d", w, fee)
	}
	m := find(list, md.ID)
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	if m == nil || feeNum(m, "amount") != 400 || m["due_date"] != first.Format("2006-01-02") || m["overdue"] != (today.Day() != 1) {
		t.Errorf("الشهريّ بالقائمة: %v — يُنتظر مستحقٌّ من أوّل الشهر بـ٤٠٠", m)
	}
	if find(list, dd.ID) != nil {
		t.Errorf("**اليوميّ بقائمة الدفع** — وهو قابضٌ كاش")
	}

	// «دفعت» بمبلغٍ قديم يُردّ، وبالصحيح يُصرف.
	if r := h.POSTKey("/api/v1/admin/captain-payouts/"+wd.ID+"/paid", admin.Token, uniq("payc"),
		map[string]any{"amount": fee + 1, "method": "cash"}); r.Code < 400 {
		t.Errorf("**مبلغٌ غير اللي بالمحفظة انصرف**: %s", r)
	}
	r := h.POSTKey("/api/v1/admin/captain-payouts/"+wd.ID+"/paid", admin.Token, uniq("payc"),
		map[string]any{"amount": fee, "method": "cash"})
	if r.Code != 200 || r.JSON()["paid"] != true {
		t.Fatalf("«دفعت»: %s", r)
	}
	pid, _ := r.JSON()["payout_id"].(string)
	var status, via string
	var cyclePay bool
	var amount int64
	if err := h.Pool.QueryRow(ctxBG(), `SELECT status, COALESCE(paid_via, ''), cycle_payout, amount FROM payout_requests WHERE id = $1::uuid`,
		pid).Scan(&status, &via, &cyclePay, &amount); err != nil {
		t.Fatal(err)
	}
	if status != "paid" || via != "cash" || !cyclePay || amount != fee {
		t.Errorf("طلبُ السحب: %s %s %v %d — يُنتظر مدفوع نقداً بدفعة دورة بـ%d", status, via, cyclePay, amount, fee)
	}
	if v := ledgerByRef(t, h, pid, "payout"); v != -fee {
		t.Errorf("قيدُ الصرف %d — يُنتظر %d", v, -fee)
	}
	var drawer int64
	_ = h.Pool.QueryRow(ctxBG(), `SELECT COALESCE(sum(amount), 0) FROM office_cash_entries WHERE ref = $1 AND direction = 'out'`,
		pid).Scan(&drawer)
	if drawer != fee {
		t.Errorf("خروجُ الدرج %d — يُنتظر %d", drawer, fee)
	}
	if b := walletBalance(t, h, wd.ID); b != 0 {
		t.Errorf("محفظتُه بعد «دفعت» %d — يُنتظر صفر", b)
	}
	if again := h.GET("/api/v1/admin/captain-payouts", admin.Token); find(again, wd.ID) != nil {
		t.Errorf("**انصرف وضلّ بالقائمة**")
	}
	if r := h.POSTKey("/api/v1/admin/captain-payouts/"+wd.ID+"/paid", admin.Token, uniq("payc"),
		map[string]any{"method": "cash"}); r.Err() != "cycle_payout_nothing" {
		t.Errorf("«دفعت» مرّة تانية: %s — يُنتظر cycle_payout_nothing", r)
	}
	var audits int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM audit_log WHERE action = 'finance.cycle_payout' AND entity_id = $1`, pid).Scan(&audits)
	if audits != 1 {
		t.Errorf("سجلُّ «دفعت» %d — يُنتظر ١", audits)
	}
}
