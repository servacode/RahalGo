package qa

// ══════════════════════════════════════════════════════════════════════
// **أجرةُ طلب الواتساب من موقع الزبون وحدَه** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — `WAZF`
// ══════════════════════════════════════════════════════════════════════
//
// والمفتاحُ (`delivery.zone_fees_enabled`) مشتعل:
//
//	١ دبّوسُ الموظّف لا يحدّد الأجرة — الطلبُ «مقبول» ينتظر موقعَ الزبون (`wa_location_hold`)
//	٢ لا أجرةَ تُقال للزبون قبل موقعه — رسالةُ التسجيل وموافقةُ البوت بلا أجرة
//	٣ لا ينزل للكباتن حتّى يصل الموقع — ثمّ أجرةُ منطقته ورسالتُها والنزول
//	٤ الأجرةُ المكتوبةُ يدويّةٌ نهائيّة وينزل فوراً
//	٥ الأمانة: موقعُ المستلِم في «أبعت»، وموقعُ الزبون في «أستقبل»
//
// والمفتاحُ مطفأً كلُّ شي متل اليوم.

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/servacode/rahalgo/backend/internal/orders"
)

// wzFx **منطقتان: القريبةُ (فيها المتجرُ ودبّوسُ الموظّف) ١٥٠، والبعيدةُ (موقعُ الزبون) ٢٠٠.**
type wzFx struct {
	w                waFx
	far              zoneFx
	farLat, farLng   float64
	pinLat, pinLng   float64
	outLat, outLng   float64
	bot              *wbBot
	admin            *User
	nearFee, farFee  int64
	baseWhatsAppFee  int64
	customFeeMinimum int64
}

func newWZFx(t *testing.T, h *Harness, name string, on bool) wzFx {
	t.Helper()
	w := newWAFx(t, h, name)
	h.Setting("delivery.custom_fee_min", "10")
	h.Setting("delivery.custom_fee_max", "5000")
	_, _ = h.Pool.Exec(ctxBG(), `UPDATE free_delivery_campaigns SET active = false`)
	far := newZone(t, h, name+"-بعيدة", w.md.z.Lat+0.03, w.md.z.Lng)
	keepActiveZones(t, h, w.md.z.ID, far.ID)
	zfSetFee(t, h, w.md.z.ID, 150)
	zfSetFee(t, h, far.ID, 200)
	if on {
		h.Setting("delivery.zone_fees_enabled", "true")
	} else {
		h.Setting("delivery.zone_fees_enabled", "false")
	}
	return wzFx{w: w, far: far, farLat: far.Lat + 0.002, farLng: far.Lng,
		pinLat: w.md.dropLat, pinLng: w.md.dropLng, outLat: w.md.z.Lat + 0.3, outLng: w.md.z.Lng,
		bot: zfBot(t, h), admin: w.md.admin, nearFee: 150, farFee: 200, baseWhatsAppFee: 500}
}

type wzRow struct {
	status                      string
	fee                         int64
	hold, pending, manual, know bool
	number                      int64
}

func wzOrder(t *testing.T, h *Harness, id string) wzRow {
	t.Helper()
	var r wzRow
	if err := h.Pool.QueryRow(ctxBG(), `SELECT status, delivery_fee + promo_delivery_waived, wa_location_hold,
		zone_fee_pending, fee_manual, dropoff_known, number FROM orders WHERE id = $1::uuid`, id).
		Scan(&r.status, &r.fee, &r.hold, &r.pending, &r.manual, &r.know, &r.number); err != nil {
		t.Fatalf("قراءةُ الطلب: %v", err)
	}
	return r
}

// wzSent **رسالةٌ فيها النصّ** — والرسائلُ بعد الموافقة في خيطٍ مستقلّ فتُنتظر.
func wzSent(bot *wbBot, sub string) bool {
	deadline := time.Now().Add(5 * time.Second)
	for {
		bot.mu.Lock()
		for _, s := range bot.sent {
			if strings.Contains(s, sub) {
				bot.mu.Unlock()
				return true
			}
		}
		bot.mu.Unlock()
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// wzFeeTold **أقيلت أجرةٌ لهذا الرقم؟** — «أجرة التوصيل: N» أو «أجرة التوصيل لطلبك».
func wzFeeTold(bot *wbBot, phone string) []string {
	bot.mu.Lock()
	defer bot.mu.Unlock()
	var out []string
	for _, s := range bot.sent {
		if strings.HasPrefix(s, phone+"|") && strings.Contains(s, "أجرة التوصيل:") {
			out = append(out, s)
		}
	}
	return out
}

func wzPhoneOf(t *testing.T, h *Harness, id, col string) string {
	t.Helper()
	var p string
	if err := h.Pool.QueryRow(ctxBG(), `SELECT `+col+` FROM orders WHERE id = $1::uuid`, id).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func wzOffers(t *testing.T, h *Harness, id string) int {
	t.Helper()
	var n int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM order_offers WHERE order_id = $1::uuid`, id).Scan(&n)
	return n
}

// TestWAZF01_StaffPinHeldUntilCustomerLocation **دبّوسُ الموظّف لا يحدّد الأجرة، والرسالةُ بلا أجرة، ولا
// ينزل للكباتن — حتّى يصل موقعُ الزبون: أجرةُ منطقته (٢٠٠ لا ١٥٠) ورسالتُها والنزول.**
func TestWAZF01_StaffPinHeldUntilCustomerLocation(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF01", true)

	b := z.w.body()
	b["recipient_phone"] = uniqPhone()
	r := waPost(t, h, z.admin.Token, b)
	id := waCreated(t, r)
	if r.JSON()["location_hold"] != true {
		t.Fatalf("**الردُّ لا يقول «ناطر موقع الزبون»**: %s", r)
	}
	o := wzOrder(t, h, id)
	if o.status != orders.StAccepted || !o.hold || !o.pending || o.manual {
		t.Fatalf("**بعد الإنشاء بدبّوس الموظّف**: %+v — والمنتظَر مقبول ينتظر", o)
	}
	phone := wzPhoneOf(t, h, id, "recipient_phone")
	if !wzSent(z.bot, "أجرة التوصيل بتتحدد من موقعك") {
		t.Fatalf("**رسالةُ التسجيل بلا أجرة لم تصل**: %v", z.bot.sent)
	}
	if told := wzFeeTold(z.bot, phone); len(told) > 0 {
		t.Fatalf("**قيلت أجرةٌ قبل موقع الزبون**: %v", told)
	}
	// **ويُطلب منه موقعُه رغم الدبّوس.**
	if n := waLocReqCount(t, h, id, "dropoff", phone); n != 1 {
		t.Fatalf("**طلبُ موقع الزبون لم يُرسَل**: %d", n)
	}
	// **ولا ينزل بالكنسات.**
	h.Setting("orders.no_whatsapp_dispatch_min", `1`)
	h.Setting("orders.auto_transfer", "true")
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE orders SET created_at = now() - interval '5 minutes',
		updated_at = now() - interval '1 hour' WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	h.Orders.SweepNoWhatsAppDispatchOnce(ctxBG())
	h.API.SweepAutoTransfer(ctxBG())
	if o := wzOrder(t, h, id); o.status != orders.StAccepted || wzOffers(t, h, id) != 0 {
		t.Fatalf("**نزل للكباتن قبل موقع الزبون**: %+v", o)
	}
	// **وفي قائمة اللوحة بعلامته.**
	if l := h.GET(waURL, z.admin.Token); !strings.Contains(l.String(), `"location_hold":true`) {
		t.Fatalf("**القائمةُ بلا «ناطر موقع الزبون»**: %s", l)
	}

	// ── وصل موقعُ الزبون (المنطقةُ البعيدة) ─────────────────────────────
	if ok, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id, z.farLat, z.farLng); err != nil || !ok {
		t.Fatalf("وصولُ الموقع: %v %v", ok, err)
	}
	o = wzOrder(t, h, id)
	if o.fee != z.farFee || o.hold || o.pending || o.manual || o.status != orders.StDispatching {
		t.Fatalf("**بعد موقع الزبون**: %+v — والمنتظَر 200 ونزل للكباتن", o)
	}
	want := "|وصل الموقع ✅ أجرة التوصيل لطلبك رقم #" + itoa64(o.number) + ": 200 ل.س."
	if !wzSent(z.bot, want) {
		t.Fatalf("**رسالةُ الأجرة لم تصل**: %v", z.bot.sent)
	}
	// **وموقعٌ ثانٍ لا يعيد الرسالة ولا يبدّل الأجرة.**
	before := len(wzFeeTold(z.bot, phone))
	if _, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id, z.pinLat, z.pinLng); err != nil {
		t.Fatal(err)
	}
	if o := wzOrder(t, h, id); o.fee != z.farFee || len(wzFeeTold(z.bot, phone)) != before {
		t.Fatalf("**الموقعُ الثاني بدّل الأجرة أو أعاد الرسالة**: %+v", o)
	}
}

// TestWAZF02_ManualFeeFinalAndDispatched **الأجرةُ المكتوبةُ يدويّةٌ نهائيّة: ينزل فوراً ورسالتُه بها، وموقعُ
// الزبون لا يبدّلها.**
func TestWAZF02_ManualFeeFinalAndDispatched(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF02", true)
	b := z.w.body()
	b["recipient_phone"] = uniqPhone()
	b["fee"] = 600
	r := waPost(t, h, z.admin.Token, b)
	id := waCreated(t, r)
	o := wzOrder(t, h, id)
	if o.fee != 600 || !o.manual || o.hold || o.pending || o.status != orders.StDispatching {
		t.Fatalf("**الأجرةُ اليدويّة**: %+v — والمنتظَر 600 يدويّة ونزل", o)
	}
	if !wzSent(z.bot, "أجرة التوصيل: 600 ل.س.") {
		t.Fatalf("**رسالةُ التسجيل بالأجرة اليدويّة**: %v", z.bot.sent)
	}
	if _, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id, z.farLat, z.farLng); err != nil {
		t.Fatal(err)
	}
	if o := wzOrder(t, h, id); o.fee != 600 {
		t.Fatalf("**الموقعُ بدّل الأجرةَ اليدويّة إلى %d**", o.fee)
	}
	if wzSent(z.bot, "وصل الموقع ✅") {
		t.Fatalf("**رسالةُ أجرة المنطقة على أجرةٍ يدويّة**: %v", z.bot.sent)
	}
}

// TestWAZF03_OutsideCoverageStaysHeldStaffForces **موقعُ الزبون برّا التغطية: يبقى ناطراً والمكتبُ يُخبَر؛
// والموظّفُ يعدّل الأجرة وينزّله بيده.**
func TestWAZF03_OutsideCoverageStaysHeldStaffForces(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF03", true)
	b := waNoPointBody(z.w, uniqPhone(), "", 0)
	id := waCreated(t, waPost(t, h, z.admin.Token, b))
	if o := wzOrder(t, h, id); !o.hold || o.status != orders.StAccepted {
		t.Fatalf("بلا موقع: %+v", o)
	}
	if _, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id, z.outLat, z.outLng); err != nil {
		t.Fatal(err)
	}
	if o := wzOrder(t, h, id); !o.hold || o.status != orders.StAccepted {
		t.Fatalf("**نزل بموقعٍ برّا التغطية**: %+v", o)
	}
	var told int
	_ = h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM notifications
		WHERE entity_id = $1 AND title = 'موقع مستلم طلب واتساب برّا التغطية'`, id).Scan(&told)
	if told == 0 {
		t.Fatal("**المكتبُ لم يُخبَر**")
	}
	if wzSent(z.bot, "وصل الموقع ✅") {
		t.Fatal("**قيلت أجرةٌ لموقعٍ برّا التغطية**")
	}
	// **الموظّفُ يكتب الأجرة (نهائيّة) وينزّله بيده.**
	if r := h.POST("/api/v1/admin/orders/"+id+"/delivery-fee", z.admin.Token, map[string]any{"fee": 700, "reason": "اتّفقنا معه"}); r.Code != http.StatusOK {
		t.Fatalf("تعديلُ الأجرة: %d / %s", r.Code, r.Body)
	}
	if _, err := h.Orders.Transition(ctxBG(), z.admin.ID, []string{"ops"}, id, orders.StDispatching, "الزبون ما بعت موقعه"); err != nil {
		t.Fatalf("**الموظّفُ ما قدر ينزّله**: %v", err)
	}
	if o := wzOrder(t, h, id); o.status != orders.StDispatching || o.hold || o.fee != 700 || !o.manual {
		t.Fatalf("بعد التنزيل اليدويّ: %+v", o)
	}
}

// TestWAZF04_CustomerLocationBeforeCreate **موقعٌ بعثه الزبونُ قبل الإنشاء (ردُّه على «اطلب الموقع»): الأجرةُ
// منه فوراً وينزل، والرسالةُ بها.**
func TestWAZF04_CustomerLocationBeforeCreate(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF04", true)
	phone := uniqPhone()
	reqID, tok, _ := waLocReq(t, h, z.admin.Token, phone, "")
	if r := h.POST("/api/v1/public/location-requests/"+tok, "", map[string]any{"lat": z.farLat, "lng": z.farLng}); r.Code != 200 {
		t.Fatalf("موقعُ الزبون: %s", r)
	}
	id := waCreated(t, waPost(t, h, z.admin.Token, waNoPointBody(z.w, phone, reqID, 0)))
	o := wzOrder(t, h, id)
	if o.fee != z.farFee || o.hold || o.manual || o.status != orders.StDispatching {
		t.Fatalf("**موقعُ الزبون قبل الإنشاء**: %+v — والمنتظَر 200 ونزل", o)
	}
	if !wzSent(z.bot, "أجرة التوصيل: 200 ل.س.") {
		t.Fatalf("رسالةُ التسجيل: %v", z.bot.sent)
	}
}

// TestWAZF05_BotOrderApproveWithoutFee **طلبُ البوت (موقعُ الزبون معه): الموافقةُ بلا أجرة ⇐ أجرةُ منطقته
// وينزل؛ وأجرةٌ مكتوبة يدويّة.**
func TestWAZF05_BotOrderApproveWithoutFee(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF05", true)
	c, err := h.Orders.CreateWABotOrder(ctxBG(), orders.WABotOrderInput{Phone: uniqPhone(), Details: "2 شاورما",
		Lat: z.farLat, Lng: z.farLng})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.POST(waURL+"/"+c.ID+"/approve", z.admin.Token, map[string]any{"fee": 0}); r.Code != http.StatusOK {
		t.Fatalf("الموافقةُ بلا أجرة: %d / %s", r.Code, r.Body)
	}
	o := wzOrder(t, h, c.ID)
	if o.fee != z.farFee || o.manual || o.hold || o.status != orders.StDispatching {
		t.Fatalf("**بعد الموافقة**: %+v — والمنتظَر 200 ونزل", o)
	}
	if !wzSent(z.bot, "أجرة التوصيل: 200 ل.س.") {
		t.Fatalf("رسالةُ الموافقة: %v", z.bot.sent)
	}
	c2, err := h.Orders.CreateWABotOrder(ctxBG(), orders.WABotOrderInput{Phone: uniqPhone(), Details: "كولا",
		Lat: z.farLat, Lng: z.farLng})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.POST(waURL+"/"+c2.ID+"/approve", z.admin.Token, map[string]any{"fee": 350}); r.Code != http.StatusOK {
		t.Fatalf("الموافقةُ بأجرة: %d / %s", r.Code, r.Body)
	}
	if o := wzOrder(t, h, c2.ID); o.fee != 350 || !o.manual || o.status != orders.StDispatching {
		t.Fatalf("**الأجرةُ المكتوبة**: %+v", o)
	}
}

// TestWAZF06_BotAmanahSendWaitsRecipient **«أبعت أمانة» من البوت: الموافقةُ بلا أجرة ورسالتُها بلا رقم،
// وينتظر موقعَ المستلِم — ثمّ أجرةُ منطقته لصاحب الطلب والنزول.**
func TestWAZF06_BotAmanahSendWaitsRecipient(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF06", true)
	cust := uniqPhone()
	c, err := h.Orders.CreateWABotOrder(ctxBG(), orders.WABotOrderInput{Phone: cust, Details: "ظرف",
		Lat: z.pinLat, Lng: z.pinLng, Amanah: true, Direction: orders.AmanahSend, OtherName: "أبو علي",
		OtherPhone: uniqPhone()})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.POST(waURL+"/"+c.ID+"/approve", z.admin.Token, map[string]any{"fee": 0}); r.Code != http.StatusOK {
		t.Fatalf("الموافقة: %d / %s", r.Code, r.Body)
	}
	o := wzOrder(t, h, c.ID)
	if !o.hold || o.status != orders.StAccepted || wzOffers(t, h, c.ID) != 0 {
		t.Fatalf("**بعد الموافقة**: %+v — والمنتظَر ينتظر موقع المستلم", o)
	}
	if !wzSent(z.bot, "أجرة التوصيل بتتحدد لما يوصلنا موقع المستلم") {
		t.Fatalf("رسالةُ الموافقة بلا أجرة: %v", z.bot.sent)
	}
	if told := wzFeeTold(z.bot, cust); len(told) > 0 {
		t.Fatalf("**قيلت أجرةٌ قبل موقع المستلم**: %v", told)
	}
	if _, err := h.Orders.ApplyWhatsAppShared(ctxBG(), c.ID, z.farLat, z.farLng); err != nil {
		t.Fatal(err)
	}
	o = wzOrder(t, h, c.ID)
	if o.fee != z.farFee || o.hold || o.status != orders.StDispatching {
		t.Fatalf("**بعد موقع المستلم**: %+v — والمنتظَر 200 ونزل", o)
	}
	if !wzSent(z.bot, cust+"|وصل الموقع ✅ أجرة التوصيل لطلبك رقم #"+itoa64(o.number)+": 200 ل.س.") {
		t.Fatalf("**رسالةُ الأجرة لصاحب الطلب**: %v", z.bot.sent)
	}
}

// TestWAZF07_AmanahReceiveAndDashboardAmanah **«أستقبل» من البوت: الأجرةُ من موقع الزبون عند الموافقة وينتظر
// موقعَ صاحب الأمانة كما اليوم؛ وأمانةُ اللوحة تنتظر موقعَ المستلِم قبل الأجرة والنزول.**
func TestWAZF07_AmanahReceiveAndDashboardAmanah(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF07", true)
	c, err := h.Orders.CreateWABotOrder(ctxBG(), orders.WABotOrderInput{Phone: uniqPhone(), Details: "كيس",
		Lat: z.farLat, Lng: z.farLng, Amanah: true, Direction: orders.AmanahReceive, OtherPhone: uniqPhone()})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.POST(waURL+"/"+c.ID+"/approve", z.admin.Token, map[string]any{"fee": 0}); r.Code != http.StatusOK {
		t.Fatalf("الموافقة: %d / %s", r.Code, r.Body)
	}
	if o := wzOrder(t, h, c.ID); o.fee != z.farFee || o.hold || o.status != orders.StAccepted {
		t.Fatalf("**«أستقبل» بعد الموافقة**: %+v — والمنتظَر 200 وينتظر موقع صاحب الأمانة", o)
	}
	if _, err := h.Orders.ApplyWhatsAppPickup(ctxBG(), c.ID, z.pinLat, z.pinLng); err != nil {
		t.Fatal(err)
	}
	if o := wzOrder(t, h, c.ID); o.status != orders.StDispatching || o.fee != z.farFee {
		t.Fatalf("**بعد موقع صاحب الأمانة**: %+v", o)
	}

	// ── أمانةُ اللوحة: صاحبُها بنقطته، والمستلِمُ بلا موقع ولا أجرة ──────────
	b := waAmanahBody(uniqPhone(), uniqPhone(), 0)
	delete(b, "fee")
	b["sender_lat"], b["sender_lng"] = z.pinLat, z.pinLng
	id := waCreated(t, waPost(t, h, z.admin.Token, b))
	if o := wzOrder(t, h, id); !o.hold || o.status != orders.StAccepted {
		t.Fatalf("**أمانةُ اللوحة بلا موقع المستلم**: %+v — والمنتظَر تنتظر", o)
	}
	if _, err := h.Orders.ApplyWhatsAppShared(ctxBG(), id, z.farLat, z.farLng); err != nil {
		t.Fatal(err)
	}
	if o := wzOrder(t, h, id); o.fee != z.farFee || o.hold || o.status != orders.StDispatching {
		t.Fatalf("**أمانةُ اللوحة بعد موقع المستلم**: %+v — والمنتظَر 200 ونزلت", o)
	}
}

// TestWAZF08_SwitchOffAsToday **المفتاحُ مطفأ: دبّوسُ الموظّف يحسب الأجرة كما اليوم، والطلبُ ينزل فوراً
// ورسالتُه بالأجرة، والموافقةُ بلا أجرة تُردّ.**
func TestWAZF08_SwitchOffAsToday(t *testing.T) {
	h := New(t)
	z := newWZFx(t, h, "WAZF08", false)
	b := z.w.body()
	b["recipient_phone"] = uniqPhone()
	r := waPost(t, h, z.admin.Token, b)
	id := waCreated(t, r)
	o := wzOrder(t, h, id)
	if o.fee != z.baseWhatsAppFee || o.hold || o.pending || o.manual || o.status != orders.StDispatching {
		t.Fatalf("**المفتاحُ مطفأ**: %+v — والمنتظَر 500 ونزل", o)
	}
	if r.JSON()["location_hold"] == true {
		t.Fatalf("الردّ: %s", r)
	}
	if !wzSent(z.bot, "أجرة التوصيل: 500 ل.س.") {
		t.Fatalf("رسالةُ التسجيل: %v", z.bot.sent)
	}
	if r := waPost(t, h, z.admin.Token, waNoPointBody(z.w, uniqPhone(), "", 0)); r.Err() != "wa_fee_required" {
		t.Fatalf("بلا موقع ولا أجرة: %d / %s — والمنتظَر wa_fee_required", r.Code, r.Err())
	}
	c, err := h.Orders.CreateWABotOrder(ctxBG(), orders.WABotOrderInput{Phone: uniqPhone(), Details: "شي",
		Lat: z.farLat, Lng: z.farLng})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.POST(waURL+"/"+c.ID+"/approve", z.admin.Token, map[string]any{"fee": 0}); r.Code == http.StatusOK {
		t.Fatal("**وافق بلا أجرة والمفتاحُ مطفأ**")
	}
}

func itoa64(n int64) string {
	b := []byte{}
	if n == 0 {
		return "0"
	}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
