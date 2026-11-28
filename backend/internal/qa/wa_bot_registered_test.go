package qa

// ══════════════════════════════════════════════════════════════════════
// **«الرقم هو اللي بيحدّد»** (قرارُ المالك ٢٠٢٦-١١-٢٨) — `server/wa_customer_lookup.go`
// ══════════════════════════════════════════════════════════════════════
//
// صاحبُ حسابِ زبونٍ يراسل البوت: يُرحَّب به باسمه، **واسمُه على طلبه مكانَ «زبون»** (لا يُسأل عنه)،
// **وعناوينُه المحفوظة مكانَ «أرسل موقعك»** — رقمُ عنوانٍ كأنّه موقعٌ أُرسل، و«موقع جديد» آخرَها. ورقمٌ
// غيرُ مسجّلٍ كما كان. **ونموذجُ اللوحة يسأل عن الرقم** (`GET /admin/whatsapp-orders/lookup`) بحقولٍ
// محدودةٍ في `WALookupFields`.

import (
	"math"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/servacode/rahalgo/backend/internal/notify"
)

const (
	wbAddrOrderQ = "وين بدك يوصل الطلب؟"
	wbAddrAmRecv = "وين بدك توصل الأمانة؟"
	wbAddrBad    = "عذراً، يرجى اختيار رقم من القائمة، أو إرسال موقعك."
	wbOrderDone  = "شكراً لك، تم تسجيل طلبك برقم #"
	wbMenuBody   = "يرجى اختيار رقم الخدمة:\n1️⃣ طلب جديد عبر الواتساب"
)

// wbNamedCustomer **زبونٌ باسمٍ وعناوين** — والعناوينُ بترتيب الإدخال (الأحدثُ أوّلاً في العرض).
func wbNamedCustomer(t *testing.T, h *Harness, name string, addrs ...[3]any) *User {
	t.Helper()
	c := h.Customer()
	if _, err := h.Pool.Exec(ctxBG(), `UPDATE users SET full_name = $2 WHERE id = $1::uuid`, c.ID, name); err != nil {
		t.Fatal(err)
	}
	for _, a := range addrs {
		if _, err := h.Pool.Exec(ctxBG(), `
			INSERT INTO user_addresses (user_id, label, address_text, area_building, location, created_at)
			VALUES ($1::uuid, $2, $3, $3, ST_SetSRID(ST_MakePoint($5, $4), 4326)::geography, clock_timestamp())`,
			c.ID, a[0], a[1], a[2].([2]float64)[0], a[2].([2]float64)[1]); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func wbOrderAt(t *testing.T, h *Harness, number int64) (lat, lng float64, recName string) {
	t.Helper()
	if err := h.Pool.QueryRow(ctxBG(), `SELECT ST_Y(dropoff::geometry), ST_X(dropoff::geometry), recipient_name
		FROM orders WHERE number = $1`, number).Scan(&lat, &lng, &recName); err != nil {
		t.Fatal(err)
	}
	return
}

func wbReplyNumber(t *testing.T, reply string) int64 {
	t.Helper()
	if !strings.HasPrefix(reply, wbOrderDone) {
		t.Fatalf("**ردُّ الإنشاء**: %q", reply)
	}
	n, ok := int64(0), false
	for _, r := range strings.TrimPrefix(reply, wbOrderDone) {
		if r < '0' || r > '9' {
			break
		}
		n, ok = n*10+int64(r-'0'), true
	}
	if !ok {
		t.Fatalf("رقمُ الطلب من %q", reply)
	}
	return n
}

func wbNear(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// wbToLocation **الطلبُ حتّى سؤال الموقع** — نصٌّ بلا تعديل وبلا متجر.
func wbToLocation(t *testing.T, h *Harness, p string) string {
	t.Helper()
	wbSay(h, p, "0")
	wbExpect(t, wbSay(h, p, "1"), wbOrderAsk, "الخيار ١")
	wbExpect(t, wbSay(h, p, "فطور لشخصين"), wbEditQ, "النصّ")
	wbExpect(t, wbSay(h, p, "لا"), wbStoreQ, "لا تعديل")
	return wbSay(h, p, "لا يوجد")
}

// TestWABOT14_RegisteredGreeting **صاحبُ الحساب يُرحَّب به باسمه الأوّل وباقي القائمة كما هو —
// وغيرُه بالترحيب العامّ، والكابتنُ مستثنىً كما كان.**
func TestWABOT14_RegisteredGreeting(t *testing.T) {
	h := New(t)
	wbOpen(t, h)
	c := wbNamedCustomer(t, h, "سامر الحلبي")
	r := wbSay(h, c.Phone, "مرحبا")
	wbExpect(t, r, "أهلاً سامر 🌷\n"+strings.SplitN(r, "\n", 2)[1], "الترحيب")
	if !strings.HasPrefix(strings.SplitN(r, "\n", 2)[1], wbMenuBody) || !strings.HasSuffix(r, "7️⃣ إرسال أو استلام أمانة") {
		t.Fatalf("**باقي القائمة تبدّل**: %q", r)
	}
	// **«0» تعيدها باسمه.**
	wbMust(t, wbSay(h, c.Phone, "0"), "أهلاً سامر 🌷\n"+wbMenuBody, "«0»")
	// **ورقمٌ غيرُ مسجّلٍ بالترحيب العامّ.**
	wbMust(t, wbSay(h, uniqPhone(), "مرحبا"), wbMenuHead+"\n"+wbMenuBody, "غيرُ مسجّل")
	// **والكابتنُ بلا قائمة ولو كان زبوناً أيضاً.**
	d := wbNamedCustomer(t, h, "كابتن زبون")
	if _, err := h.Pool.Exec(ctxBG(), `INSERT INTO user_roles (user_id, role_code) VALUES ($1::uuid, 'driver')`, d.ID); err != nil {
		t.Fatal(err)
	}
	if r := wbSay(h, d.Phone, "مرحبا"); r != "" {
		t.Fatalf("**كابتنٌ وصلته القائمة**: %q", r)
	}
	// **واستعادةُ كلمة المرور لصاحب الحساب كما كانت** — والترقيمُ ثابت.
	if r := wbSay(h, c.Phone, "4"); r != "أرسلنا إليك رمز استعادة كلمة المرور، أدخله في التطبيق." {
		t.Fatalf("الخيار ٤: %q", r)
	}
}

// TestWABOT15_SavedAddressOrder **عناوينُه بأرقامها و«موقع جديد» آخرَها — رقمٌ خاطئٌ يُعاد السؤال، ورقمُ
// عنوانٍ ينشئ الطلبَ بنقطته واسمِه.**
func TestWABOT15_SavedAddressOrder(t *testing.T) {
	h := New(t)
	wbOpen(t, h)
	home := [2]float64{35.9501, 39.0101}
	work := [2]float64{35.9602, 39.0202}
	c := wbNamedCustomer(t, h, "ليلى الأحمد",
		[3]any{"البيت", "حي الثكنة جانب الفرن", home},
		[3]any{"الشغل", "شارع تل أبيض", work})

	r := wbToLocation(t, h, c.Phone)
	want := wbAddrOrderQ + "\n1️⃣ الشغل — شارع تل أبيض\n2️⃣ البيت — حي الثكنة جانب الفرن\n3️⃣ موقع جديد — أرسل موقعك"
	wbExpect(t, r, want, "سؤالُ العنوان")
	if st, step := wbState(t, h, c.Phone); st != "order" || step != "address" {
		t.Fatalf("الحال: %s/%s", st, step)
	}
	// **رقمٌ خارجَ القائمة** ⇒ توضيحٌ والقائمةُ نفسُها.
	if r := wbSay(h, c.Phone, "٩"); r != wbAddrBad+"\n"+want {
		t.Fatalf("**رقمٌ خاطئ**: %q", r)
	}
	if r := wbIn(h, notify.MenuInbound{From: c.Phone, Kind: notify.MenuMedia}).Text; r != wbAddrBad+"\n"+want {
		t.Fatalf("**صوتٌ مكانَ الاختيار**: %q", r)
	}
	n := wbReplyNumber(t, wbSay(h, c.Phone, "2"))
	lat, lng, name := wbOrderAt(t, h, n)
	if !wbNear(lat, home[0]) || !wbNear(lng, home[1]) || name != "ليلى الأحمد" {
		t.Fatalf("**الطلب**: %f,%f %q", lat, lng, name)
	}

	// **«موقع جديد»** ⇒ سؤالُ الموقع كما كان، والموقعُ المرسَلُ نقطةُ الطلب.
	wbToLocation(t, h, c.Phone)
	wbExpect(t, wbSay(h, c.Phone, "3️⃣"), wbLocAsk, "موقع جديد")
	n = wbReplyNumber(t, wbIn(h, notify.MenuInbound{From: c.Phone, Kind: notify.MenuLocation,
		Loc: notify.InboundLocation{Lat: 35.97, Lng: 39.03}}).Text)
	if lat, lng, _ := wbOrderAt(t, h, n); !wbNear(lat, 35.97) || !wbNear(lng, 39.03) {
		t.Fatalf("**نقطةُ الموقع الجديد**: %f,%f", lat, lng)
	}

	// **وموقعٌ يُرسل مباشرةً مكانَ الاختيار يُقبل.**
	wbToLocation(t, h, c.Phone)
	n = wbReplyNumber(t, wbIn(h, notify.MenuInbound{From: c.Phone, Kind: notify.MenuLocation,
		Loc: notify.InboundLocation{Lat: 35.98, Lng: 39.04}}).Text)
	if lat, _, _ := wbOrderAt(t, h, n); !wbNear(lat, 35.98) {
		t.Fatalf("**الموقعُ المباشر**: %f", lat)
	}
}

// TestWABOT16_RegisteredNoAddressAndStranger **حسابٌ بلا عناوين: «أرسل موقعك» واسمُه على الطلب —
// ورقمٌ غيرُ مسجّل: «أرسل موقعك» و«زبون» كما كان.**
func TestWABOT16_RegisteredNoAddressAndStranger(t *testing.T) {
	h := New(t)
	wbOpen(t, h)
	c := wbNamedCustomer(t, h, "رامي")
	wbExpect(t, wbToLocation(t, h, c.Phone), wbLocAsk, "بلا عناوين")
	n := wbReplyNumber(t, wbIn(h, notify.MenuInbound{From: c.Phone, Kind: notify.MenuLocation,
		Loc: notify.InboundLocation{Lat: 35.95, Lng: 39.01}}).Text)
	if _, _, name := wbOrderAt(t, h, n); name != "رامي" {
		t.Fatalf("**الاسم**: %q", name)
	}
	p := uniqPhone()
	wbExpect(t, wbToLocation(t, h, p), wbLocAsk, "غيرُ مسجّل")
	n = wbReplyNumber(t, wbIn(h, notify.MenuInbound{From: p, Kind: notify.MenuLocation,
		Loc: notify.InboundLocation{Lat: 35.95, Lng: 39.01}}).Text)
	if _, _, name := wbOrderAt(t, h, n); name != "زبون" {
		t.Fatalf("**اسمُ غير المسجّل**: %q", name)
	}
}

// TestWABOT17_AmanahSavedAddress **أمانةُ «استلام» لصاحب حساب: عنوانُه المحفوظ نقطةُ التسليم واسمُه
// للمستلِم.**
func TestWABOT17_AmanahSavedAddress(t *testing.T) {
	h := New(t)
	wbOpen(t, h)
	home := [2]float64{35.9511, 39.0111}
	c := wbNamedCustomer(t, h, "هند علي", [3]any{"البيت", "دوار النعيم", home})
	other := uniqPhone()
	wbSay(h, c.Phone, "مرحبا")
	wbExpect(t, wbSay(h, c.Phone, "7"), wbAmDirQ, "الخيار ٧")
	wbExpect(t, wbSay(h, c.Phone, "2"), wbAmNameRecv, "استلام")
	wbExpect(t, wbSay(h, c.Phone, "أبو خالد"), wbAmPhoneQ, "الاسم")
	wbExpect(t, wbSay(h, c.Phone, wbLocal(other)), wbAmDescQ, "الرقم")
	wbExpect(t, wbSay(h, c.Phone, "ظرف"), wbAmPayQ, "الوصف")
	wbExpect(t, wbSay(h, c.Phone, "لا"), wbAmPayerQ, "بلا مبلغ")
	wbExpect(t, wbSay(h, c.Phone, "1"), wbAddrAmRecv+"\n1️⃣ البيت — دوار النعيم\n2️⃣ موقع جديد — أرسل موقعك", "العناوين")
	num := wbDoneNumber(t, wbSay(h, c.Phone, "1"))
	r := wbAmanahRow(t, h, num)
	if r.recName != "هند علي" || r.recPhone != c.Phone || r.pickName != "أبو خالد" || !r.dropKnown {
		t.Fatalf("**الصفّ**: %+v", r)
	}
	lat, lng, _ := wbOrderAt(t, h, num)
	if !wbNear(lat, home[0]) || !wbNear(lng, home[1]) {
		t.Fatalf("**نقطةُ التسليم**: %f,%f", lat, lng)
	}
}

const waLookupURL = "/api/v1/admin/whatsapp-orders/lookup"

// TestWALOOKUP01_PhoneLookup **نموذجُ اللوحة يسأل عن الرقم**: غيرُ مسجّلٍ ⇒ `{found:false}` وحدَه؛ صاحبُ
// حسابٍ ⇒ اسمُه وطلباتُه المسلَّمة ورصيدُه ودينُه وعناوينُه **ولا حقلَ خارجَ العقد**؛ وبلا القدرة ⇒ ممنوع.
func TestWALOOKUP01_PhoneLookup(t *testing.T) {
	h := New(t)
	admin := h.NewUser("admin")
	get := func(tok, phone string) Res {
		return h.GET(waLookupURL+"?phone="+url.QueryEscape(phone), tok)
	}

	for _, p := range []string{uniqPhone(), "123", ""} {
		r := get(admin.Token, p)
		if r.Code != http.StatusOK {
			t.Fatalf("%q: %d %s", p, r.Code, r.Body)
		}
		if body := r.JSON(); len(body) != 1 || body["found"] != false {
			t.Fatalf("**غيرُ مسجّل يردّ أكثر من found:false**: %v", body)
		}
	}

	c := wbNamedCustomer(t, h, "سامر الحلبي", [3]any{"البيت", "حي الثكنة", [2]float64{35.95, 39.01}})
	if _, err := h.Pool.Exec(ctxBG(), `INSERT INTO wallets (user_id, balance) VALUES ($1::uuid, 2500)
		ON CONFLICT (user_id) DO UPDATE SET balance = 2500`, c.ID); err != nil {
		t.Fatal(err)
	}
	// **بالصيغة المحلّيّة** كما يكتبها الموظّف.
	r := get(admin.Token, wbLocal(c.Phone))
	if r.Code != http.StatusOK {
		t.Fatalf("الحساب: %d %s", r.Code, r.Body)
	}
	body := r.JSON()
	for k := range body {
		if _, ok := WALookupFields[k]; !ok {
			t.Fatalf("**حقلٌ خارجَ العقد**: %q", k)
		}
	}
	if body["found"] != true || body["name"] != "سامر الحلبي" || body["wallet_balance"] != float64(2500) ||
		body["debt_total"] != float64(0) || body["delivered_orders"] != float64(0) {
		t.Fatalf("**الحساب**: %v", body)
	}
	addrs, _ := body["addresses"].([]any)
	if len(addrs) != 1 {
		t.Fatalf("**العناوين**: %v", body["addresses"])
	}
	a, _ := addrs[0].(map[string]any)
	for k := range a {
		if _, ok := WALookupAddressFields[k]; !ok {
			t.Fatalf("**حقلُ عنوانٍ خارجَ العقد**: %q", k)
		}
	}
	if a["label"] != "البيت" || a["address_text"] != "حي الثكنة" || !wbNear(a["lat"].(float64), 35.95) {
		t.Fatalf("**العنوان**: %v", a)
	}

	// **وحسابُ كابتنٍ ليس زبوناً** ⇒ غيرُ موجود.
	d := h.NewUser("driver")
	if b := get(admin.Token, d.Phone).JSON(); b["found"] != false {
		t.Fatalf("**كابتنٌ ظهر زبوناً**: %v", b)
	}
	// **وبلا قدرة طلبات الواتساب ممنوع.**
	if r := get(c.Token, c.Phone); r.Code != http.StatusForbidden && r.Code != http.StatusUnauthorized {
		t.Fatalf("**زبونٌ قرأ الباب**: %d", r.Code)
	}
}
