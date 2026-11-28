package qa

// ══════════════════════════════════════════════════════════════════════
// **«ادفع الأجرة من محفظتي»** — الطرفُ الآخر يدفع أجرةَ التوصيل من محفظته (قرارُ المالك ٢٠٢٦-١١-٢٨)
// ══════════════════════════════════════════════════════════════════════
//
// مستلمُ توصيلةٍ `fee_payer = recipient` عليه حسابُ زبون: يدفع الأجرةَ (٥٠٠) من محفظته، **فلا يقبض
// الكابتنُ شيئاً**، ويقبض أجرَه (٤٥٠) والخزينةُ حصّتَها (٥٠) — **والدفترُ بلا خرقٍ جديد.** ومرّةً واحدة،
// ولا دفعَ جزئيّ، والإلغاءُ يردّ له هو، وتعديلُ المكتب يردّ النقصَ ويُبقي الزيادةَ نقداً، وغيرُه ٤٠٤.

import (
	"net/http"
	"strings"
	"sync"
	"testing"
)

// pfeeFx **توصيلةٌ مستلمُها صاحبُ حساب** — مقبولةٌ ومُسندة، وموقعُه وصل من التطبيق بعد «نعم».
type pfeeFx struct {
	m     mdFx
	party *User
	drv   *User
	id    string
}

func newPfeeFx(t *testing.T, h *Harness, name string, fund int, extra map[string]any) pfeeFx {
	t.Helper()
	m := newMDFx(t, h, name)
	party := h.Customer()
	if fund > 0 {
		fundWallet(t, h, m.admin, party.ID, fund)
	}
	mdLocReq(t, h, m, party.Phone, "send")
	id := mdCreateNoPoint(t, h, m, party.Phone, "", extra)
	m.accept(t, h, id)
	drv := h.driverOf(id)
	if r := h.POST("/api/v1/my/party-orders/"+id+"/answer", party.Token, map[string]any{"answer": "yes"}); r.Code != http.StatusOK {
		t.Fatalf("«نعم»: %s", r)
	}
	if r := h.POST("/api/v1/my/party-orders/"+id+"/live-location", party.Token,
		map[string]any{"lat": m.dropLat, "lng": m.dropLng, "accuracy_m": 5}); r.Code != http.StatusOK {
		t.Fatalf("أوّلُ نقطة: %s", r)
	}
	return pfeeFx{m: m, party: party, drv: drv, id: id}
}

func (f pfeeFx) card(t *testing.T, h *Harness) map[string]any {
	t.Helper()
	r := h.GET("/api/v1/my/party-orders/"+f.id, f.party.Token)
	if r.Code != http.StatusOK {
		t.Fatalf("البطاقة: %s", r)
	}
	v := r.JSON()
	for k := range v {
		if _, ok := PartyViewFields[k]; !ok {
			t.Fatalf("**حقلٌ خارجَ عقد البطاقة**: %q", k)
		}
	}
	return v
}

func (f pfeeFx) pay(h *Harness, tok string) Res {
	return h.POST("/api/v1/my/party-orders/"+f.id+"/pay-fee", tok, map[string]any{})
}

// pfeeOrder **ما في صفّ الطلب** — المدفوعُ من المحفظة، والنقدُ المطلوب، ومن دفع.
func pfeeOrder(t *testing.T, h *Harness, id string) (walletPaid, cashDue int64, paidBy string) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT wallet_paid, cash_due, COALESCE(party_fee_paid_by::text, '') FROM orders WHERE id = $1::uuid`,
		id).Scan(&walletPaid, &cashDue, &paidBy); err != nil {
		t.Fatal(err)
	}
	return
}

func pfeeDebits(t *testing.T, h *Harness, id, uid string) (n int, sum int64) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), `
		SELECT count(*), COALESCE(-sum(amount), 0) FROM wallet_transactions
		 WHERE ref = $1 AND user_id = $2::uuid AND kind = 'order_payment'`, id, uid).Scan(&n, &sum); err != nil {
		t.Fatal(err)
	}
	return
}

// TestPFEE01_PaidFromWalletCaptainCollectsNothing **الدفعُ من المحفظة ⇒ الكابتنُ لا يقبض، والدفترُ متوازن.**
// ومعه: الضغطتان المتزامنتان وإعادةُ الإرسال تخصم مرّةً واحدة، وسطرُ السجلّ للمكتب.
func TestPFEE01_PaidFromWalletCaptainCollectsNothing(t *testing.T) {
	h := New(t)
	base := mdaBaseline(t, h)
	f := newPfeeFx(t, h, "منطقةُ PFEE-01", 1000, nil)

	v := f.card(t, h)
	if v["fee_payable"] != true || v["fee"] != float64(500) || v["wallet_balance"] != float64(1000) || v["fee_paid"] != false {
		t.Fatalf("البطاقةُ قبل الدفع: %v", v)
	}
	if got := driverOrderOf(t, h, f.drv.Token, f.id); got["fee_payer"] != "recipient" || got["cash_due"] != float64(500) {
		t.Fatalf("الكابتنُ قبل الدفع: %v / %v", got["fee_payer"], got["cash_due"])
	}

	// **ضغطتان بنفس اللحظة** — خصمٌ واحد.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = f.pay(h, f.party.Token).Code
		}(i)
	}
	wg.Wait()
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK {
		t.Fatalf("الضغطتان: %v", codes)
	}
	// **وإعادةُ إرسالٍ بعدها** — نفسُ الجواب بلا خصم.
	r := f.pay(h, f.party.Token)
	if r.Code != http.StatusOK || r.JSON()["fee_paid"] != true || r.JSON()["fee"] != float64(500) || r.JSON()["fee_payable"] != false {
		t.Fatalf("إعادةُ الإرسال: %s", r)
	}
	if n, sum := pfeeDebits(t, h, f.id, f.party.ID); n != 1 || sum != 500 {
		t.Fatalf("**الخصمُ تكرّر**: %d قيود بمجموع %d", n, sum)
	}
	if got := walletOf(t, h, f.party.ID); got != 500 {
		t.Fatalf("محفظةُ المستلم %d والمنتظَر 500", got)
	}
	if wp, cd, by := pfeeOrder(t, h, f.id); wp != 500 || cd != 0 || by != f.party.ID {
		t.Fatalf("الطلب: مدفوع %d · نقد %d · من %q", wp, cd, by)
	}
	got := driverOrderOf(t, h, f.drv.Token, f.id)
	if got["fee_payer"] != "recipient_wallet" || got["cash_due"] != float64(0) {
		t.Fatalf("**الكابتنُ ما زال يقبض**: %v / %v", got["fee_payer"], got["cash_due"])
	}
	var notes int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM order_events WHERE order_id = $1::uuid
		AND note LIKE '%من محفظته بالتطبيق%'`, f.id).Scan(&notes)
	if notes != 1 {
		t.Fatalf("سطرُ السجلّ %d والمنتظَر 1", notes)
	}

	mdDriveTo(t, h, f.id, f.drv, "at_dropoff")
	mdmDeliver(t, h, f.id, f.drv)
	if sum, rows := mdCollected(t, h, f.id); sum != 0 || rows != 0 {
		t.Fatalf("**الكابتنُ قبض %d** والأجرةُ مدفوعة", sum)
	}
	if got := walletOf(t, h, f.drv.ID); got != 450 {
		t.Fatalf("أجرُ الكابتن %d والمنتظَر 450", got)
	}
	if got := mdmProfit(t, h, f.id); got != 50 {
		t.Fatalf("ربحُ المنصّة %d والمنتظَر 50", got)
	}
	if got := walletOf(t, h, f.m.fx.M.Owner.ID); got != 0 {
		t.Fatalf("**محفظةُ المتجر تحرّكت**: %d", got)
	}
	// **وبعد التسليم لا دفع.**
	if r := f.pay(h, f.party.Token); r.Code != http.StatusOK || r.JSON()["fee_paid"] != true {
		t.Fatalf("بعد التسليم: %s", r)
	}
	mdaNoNewViolations(t, h, base)
}

// TestPFEE02_InsufficientBalanceRefused **رصيدٌ لا يكفي ⇒ لا خصمَ ولا دفعَ جزئيّ** — والكابتنُ يقبض كما كان.
func TestPFEE02_InsufficientBalanceRefused(t *testing.T) {
	h := New(t)
	base := mdaBaseline(t, h)
	f := newPfeeFx(t, h, "منطقةُ PFEE-02", 300, nil)
	if v := f.card(t, h); v["fee_payable"] != true || v["wallet_balance"] != float64(300) {
		t.Fatalf("البطاقة: %v", v)
	}
	if r := f.pay(h, f.party.Token); r.Code != http.StatusPaymentRequired || r.Err() != "party_fee_insufficient" {
		t.Fatalf("رصيدٌ ناقص: %s", r)
	}
	if got := walletOf(t, h, f.party.ID); got != 300 {
		t.Fatalf("**المحفظةُ تحرّكت**: %d", got)
	}
	if wp, cd, by := pfeeOrder(t, h, f.id); wp != 0 || cd != 500 || by != "" {
		t.Fatalf("الطلب: مدفوع %d · نقد %d · من %q", wp, cd, by)
	}
	mdDriveTo(t, h, f.id, f.drv, "at_dropoff")
	mdmDeliver(t, h, f.id, f.drv)
	if sum, _ := mdCollected(t, h, f.id); sum != 500 {
		t.Fatalf("الصندوق %d والمنتظَر 500", sum)
	}
	mdaNoNewViolations(t, h, base)
}

// TestPFEE03_CancelRefundsThePartyNotTheStore **الإلغاءُ يردّ الأجرةَ لمحفظة المستلم** — لا للمتجر.
func TestPFEE03_CancelRefundsThePartyNotTheStore(t *testing.T) {
	h := New(t)
	base := mdaBaseline(t, h)
	f := newPfeeFx(t, h, "منطقةُ PFEE-03", 1000, nil)
	if r := f.pay(h, f.party.Token); r.Code != http.StatusOK {
		t.Fatalf("الدفع: %s", r)
	}
	c := h.POST("/api/v1/merchant/deliveries/"+f.id+"/cancel", f.m.fx.Tok, map[string]any{})
	if c.Code != http.StatusOK {
		t.Fatalf("الإلغاء: %d / %s", c.Code, c.Err())
	}
	if got := walletOf(t, h, f.party.ID); got != 1000 {
		t.Fatalf("**بعد الإلغاء محفظةُ المستلم %d والمنتظَر 1000**", got)
	}
	if got := walletOf(t, h, f.m.fx.M.Owner.ID); got != 0 {
		t.Fatalf("**الردُّ راح للمتجر**: %d", got)
	}
	if r := f.pay(h, f.party.Token); r.Code == http.StatusOK && r.JSON()["fee_payable"] == true {
		t.Fatalf("**الدفعُ متاحٌ بعد الإلغاء**: %s", r)
	}
	mdaNoNewViolations(t, h, base)
}

// TestPFEE04_FeeEditAfterPayment **تعديلُ المكتب بعد الدفع**: النقصُ يرجع لمحفظته، والزيادةُ يقبضها الكابتنُ
// نقداً — ثمّ التسليمُ بالأجرة الأخيرة والدفترُ أخضر.
func TestPFEE04_FeeEditAfterPayment(t *testing.T) {
	h := New(t)
	base := mdaBaseline(t, h)
	f := newPfeeFx(t, h, "منطقةُ PFEE-04", 1000, nil)
	if r := f.pay(h, f.party.Token); r.Code != http.StatusOK {
		t.Fatalf("الدفع: %s", r)
	}
	res := feeEditResult(t, feeEditCall(h, f.m.admin.Token, f.id, 400, false))
	if feeNum(res, "refunded") != 100 || feeNum(res, "cash_due") != 0 {
		t.Fatalf("النقص: %v", res)
	}
	if got := walletOf(t, h, f.party.ID); got != 600 {
		t.Fatalf("بعد النقص محفظةُ المستلم %d والمنتظَر 600", got)
	}
	res = feeEditResult(t, feeEditCall(h, f.m.admin.Token, f.id, 700, false))
	if feeNum(res, "cash_due") != 300 || feeNum(res, "charged") != 0 {
		t.Fatalf("الزيادة: %v", res)
	}
	if got := walletOf(t, h, f.party.ID); got != 600 {
		t.Fatalf("**الزيادةُ انخصمت من المستلم بلا موافقته**: %d", got)
	}
	if wp, cd, _ := pfeeOrder(t, h, f.id); wp != 400 || cd != 300 {
		t.Fatalf("الطلب: مدفوع %d · نقد %d", wp, cd)
	}
	if got := driverOrderOf(t, h, f.drv.Token, f.id); got["fee_payer"] != "recipient" || got["cash_due"] != float64(300) {
		t.Fatalf("الكابتنُ يقبض الباقي: %v / %v", got["fee_payer"], got["cash_due"])
	}
	var told int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM notifications WHERE entity_id::text = $1
		AND user_id = $2::uuid`, f.id, f.party.ID).Scan(&told)
	if told < 2 {
		t.Fatalf("إشعاراتُ المستلم بالتعديل %d", told)
	}
	mdDriveTo(t, h, f.id, f.drv, "at_dropoff")
	mdmDeliver(t, h, f.id, f.drv)
	if sum, _ := mdCollected(t, h, f.id); sum != 300 {
		t.Fatalf("الصندوق %d والمنتظَر 300", sum)
	}
	if got := walletOf(t, h, f.drv.ID); got != 630 {
		t.Fatalf("أجرُ الكابتن %d والمنتظَر 630", got)
	}
	if got := mdmProfit(t, h, f.id); got != 70 {
		t.Fatalf("ربحُ المنصّة %d والمنتظَر 70", got)
	}
	mdaNoNewViolations(t, h, base)
}

// TestPFEE05_StrangerGets404 **غيرُه ٤٠٤ — ولا يتحرّك شيء.**
func TestPFEE05_StrangerGets404(t *testing.T) {
	h := New(t)
	f := newPfeeFx(t, h, "منطقةُ PFEE-05", 1000, nil)
	other := h.Customer()
	fundWallet(t, h, f.m.admin, other.ID, 1000)
	for _, id := range []string{f.id, "00000000-0000-0000-0000-000000000000", "x"} {
		r := h.POST("/api/v1/my/party-orders/"+id+"/pay-fee", other.Token, map[string]any{})
		if r.Code != http.StatusNotFound {
			t.Fatalf("**غيرُه دفع** %s: %s", id, r)
		}
	}
	if got := walletOf(t, h, other.ID); got != 1000 {
		t.Fatalf("محفظةُ الغريب تحرّكت: %d", got)
	}

}

// TestPFEE06_NonPayerHasNoOption **المتجرُ يدفع من محفظته** ⇒ المستلمُ ليس دافعَها: لا خيارَ ولا خصم.
func TestPFEE06_NonPayerHasNoOption(t *testing.T) {
	h := New(t)
	m := newMDFx(t, h, "منطقةُ PFEE-06")
	fundWallet(t, h, m.admin, m.fx.M.Owner.ID, 2000)
	party := h.Customer()
	fundWallet(t, h, m.admin, party.ID, 1000)
	mdLocReq(t, h, m, party.Phone, "send")
	id := mdCreateNoPoint(t, h, m, party.Phone, "", map[string]any{"fee_payer": "merchant"})
	m.accept(t, h, id)
	card := h.GET("/api/v1/my/party-orders/"+id, party.Token)
	if card.Code != http.StatusOK || card.JSON()["fee_payable"] != false || card.JSON()["wallet_balance"] != float64(0) {
		t.Fatalf("بطاقةُ مستلمٍ لا يدفع: %s", card)
	}
	if r := h.POST("/api/v1/my/party-orders/"+id+"/pay-fee", party.Token, map[string]any{}); r.Code != http.StatusConflict ||
		!strings.Contains(string(r.Body), "party_fee") {
		t.Fatalf("مستلمٌ لا يدفع: %s", r)
	}
	if got := walletOf(t, h, party.ID); got != 1000 {
		t.Fatalf("**انخصم من مستلمٍ لا يدفع**: %d", got)
	}
}

// TestPFEE07_LatePaymentAfterPlainYes **«نعم» بلا الخيار ثمّ الدفعُ لاحقاً** (قرارُ المالك ٢٠٢٦-١١-٢٩) — والكابتنُ
// في الطريق: الزرُّ على البطاقة يدفع بالبابِ نفسِه، ومرّةً واحدة. **واللوحةُ تعرف أنّها انخصمت من محفظته**
// (`party_fee_paid_at` للأدمن وحدَه) — قبلها غائبٌ وبعدها حاضر.
func TestPFEE07_LatePaymentAfterPlainYes(t *testing.T) {
	h := New(t)
	base := mdaBaseline(t, h)
	f := newPfeeFx(t, h, "منطقةُ PFEE-07", 1000, nil)

	adminSees := func() bool {
		t.Helper()
		r := h.GET("/api/v1/admin/orders/"+f.id, f.m.admin.Token)
		if r.Code != http.StatusOK {
			t.Fatalf("ملفُّ الطلب في اللوحة: %s", r)
		}
		return strings.Contains(string(r.Body), `"party_fee_paid_at"`)
	}
	if v := f.card(t, h); v["answer"] != "yes" || v["fee_payable"] != true || v["fee_paid"] != false {
		t.Fatalf("البطاقةُ بعد «نعم» وحدَها: %v", v)
	}
	if adminSees() {
		t.Fatal("**اللوحةُ تقول مدفوعة ولم يدفع**")
	}
	// **الكابتنُ استلم وصار بالطريق** — والمستلمُ يدفع عند التسليم، فما زال وقتُه.
	mdDriveTo(t, h, f.id, f.drv, "on_the_way")
	if v := f.card(t, h); v["fee_payable"] != true || v["wallet_balance"] != float64(1000) {
		t.Fatalf("البطاقةُ والكابتنُ بالطريق: %v", v)
	}
	r := f.pay(h, f.party.Token)
	if r.Code != http.StatusOK || r.JSON()["fee_paid"] != true || r.JSON()["fee_payable"] != false {
		t.Fatalf("الدفعُ المتأخّر: %s", r)
	}
	// **وإعادةُ الضغط** — نفسُ الجواب بلا خصمٍ ثانٍ.
	if r := f.pay(h, f.party.Token); r.Code != http.StatusOK || r.JSON()["fee_paid"] != true {
		t.Fatalf("إعادةُ الضغط: %s", r)
	}
	if n, sum := pfeeDebits(t, h, f.id, f.party.ID); n != 1 || sum != 500 {
		t.Fatalf("**الخصمُ تكرّر**: %d قيود بمجموع %d", n, sum)
	}
	if got := walletOf(t, h, f.party.ID); got != 500 {
		t.Fatalf("محفظةُ المستلم %d والمنتظَر 500", got)
	}
	if !adminSees() {
		t.Fatal("**اللوحةُ لا تعرف أنّه دفع من محفظته**")
	}
	if got := driverOrderOf(t, h, f.drv.Token, f.id); got["fee_payer"] != "recipient_wallet" || got["cash_due"] != float64(0) {
		t.Fatalf("الكابتنُ بعد الدفع: %v / %v", got["fee_payer"], got["cash_due"])
	}
	mdDriveTo(t, h, f.id, f.drv, "at_dropoff")
	mdmDeliver(t, h, f.id, f.drv)
	if sum, rows := mdCollected(t, h, f.id); sum != 0 || rows != 0 {
		t.Fatalf("**الكابتنُ قبض %d** والأجرةُ مدفوعة", sum)
	}
	if got := walletOf(t, h, f.drv.ID); got != 450 {
		t.Fatalf("أجرُ الكابتن %d والمنتظَر 450", got)
	}
	mdaNoNewViolations(t, h, base)
}
