package qa

import (
	"testing"

	"github.com/servacode/rahalgo/backend/internal/orders"
)

// ══════════════════════════════════════════════════════════════════════
// **دقّةُ الخريطة** (قرارُ المالك ٢٠٢٦-١٢-٠٢، هجرة ٠٥٧٦) — MAPP-01…
// ══════════════════════════════════════════════════════════════════════
//
// نقطةُ الوقوف المتعلَّمة: تُسجَّل بدقّةٍ جيّدة، ولا تصير باباً قبل نقطتين على ٣٠ م، والمدخلُ المحفوظ يغلبها،
// وتُخدَم بحقلَي المدخل نفسيهما، والبعدُ عن الباب المعروف مرجعُ تحويل الطريق إلى الزبون،
// وجودةُ الدبّوس، وطبقةُ المداخل للخريطة.

func f64(v float64) *float64 { return &v }

// TestMAPP01_PinQualityScoring **درجةُ الدبّوس: كلُّ عاملٍ يخصم بقدره.**
func TestMAPP01_PinQualityScoring(t *testing.T) {
	cases := []struct {
		name  string
		in    orders.PinQualityInput
		score int
		has   []string
	}{
		{"سليم", orders.PinQualityInput{HasCustomer: true, HasSavedAddress: true}, 100, nil},
		{"واتساب", orders.PinQualityInput{WhatsApp: true}, 80, []string{orders.PinReasonWhatsApp}},
		{"بلا عنوان محفوظ", orders.PinQualityInput{HasCustomer: true}, 90, []string{orders.PinReasonNoSavedAddress}},
		{"اقتُرح تعديلُه", orders.PinQualityInput{HasCustomer: true, HasSavedAddress: true, DriverSuggested: true}, 75,
			[]string{orders.PinReasonDriverSuggest}},
		{"موقعٌ مباشرٌ بعيد ٨٠ م", orders.PinQualityInput{HasCustomer: true, HasSavedAddress: true, LiveGapM: f64(80)}, 70,
			[]string{orders.PinReasonLiveGap}},
		{"موقعٌ مباشرٌ قريب ٢٠ م لا يخصم", orders.PinQualityInput{HasCustomer: true, HasSavedAddress: true, LiveGapM: f64(20)}, 100, nil},
		{"الباب بعيدٌ عن الدبّوس ١٢٠ م", orders.PinQualityInput{HasCustomer: true, HasSavedAddress: true, DoorM: f64(120)}, 65,
			[]string{orders.PinReasonDoorGap}},
		{"كلُّها: لا تنزل تحت صفر", orders.PinQualityInput{WhatsApp: true, DriverSuggested: true, LiveGapM: f64(300), DoorM: f64(300)}, 0,
			[]string{orders.PinReasonWhatsApp, orders.PinReasonDriverSuggest, orders.PinReasonLiveGap, orders.PinReasonDoorGap}},
	}
	for _, c := range cases {
		got, reasons := orders.PinQuality(c.in)
		if got != c.score {
			t.Errorf("%s: الدرجة %d والمتوقّع %d", c.name, got, c.score)
		}
		for _, w := range c.has {
			found := false
			for _, r := range reasons {
				found = found || r == w
			}
			if !found {
				t.Errorf("%s: السببُ %q غائب من %v", c.name, w, reasons)
			}
		}
		if len(c.has) == 0 && len(reasons) != 0 {
			t.Errorf("%s: أسبابٌ لا يُنتظر منها شيء: %v", c.name, reasons)
		}
	}
}

// mappFx **زبونٌ بعنوانٍ محفوظٍ وطلباتٌ متتابعةٌ إليه.**
type mappFx struct {
	h        *Harness
	cust     *User
	lat, lng float64
	addrID   string
}

func newMappFx(t *testing.T) *mappFx {
	t.Helper()
	h := New(t)
	cust := h.Customer()
	f := &mappFx{h: h, cust: cust}
	oid, _ := f.newOrder(t)
	if err := h.Pool.QueryRow(ctxBG(), `SELECT ST_Y(dropoff::geometry), ST_X(dropoff::geometry)
		FROM orders WHERE id = $1::uuid`, oid).Scan(&f.lat, &f.lng); err != nil {
		t.Fatal(err)
	}
	if res := h.POST("/api/v1/my/addresses", cust.Token, map[string]any{
		"area_building": "الرقة — بيت الدقّة", "kind": "home", "lat": f.lat, "lng": f.lng,
	}); res.Code >= 300 {
		t.Fatalf("العنوان: %s", res)
	}
	if err := h.Pool.QueryRow(ctxBG(), `SELECT id::text FROM user_addresses WHERE user_id = $1::uuid LIMIT 1`,
		cust.ID).Scan(&f.addrID); err != nil {
		t.Fatal(err)
	}
	// **الطلبُ الأوّل يُنهى** كي لا يتجاوز الزبونُ حدَّ الطلبات المفتوحة.
	drv := h.driverOf(oid)
	deliverOrder(t, h, oid, drv)
	f.recordedAt(t, oid, 0.00005, 10)
	return f
}

// newOrder **طلبٌ جديدٌ للزبون** — ويردّ معرّفَه ودبّوسَه.
func (f *mappFx) newOrder(t *testing.T) (string, *User) {
	t.Helper()
	item := f.h.NewItem(1000)
	made := f.h.POSTKey("/api/v1/orders", f.cust.Token, uniq("k"), orderBody(item, 1))
	if made.Code >= 400 {
		t.Fatalf("إنشاءُ الطلب: %s", made)
	}
	oid, _ := made.JSON()["id"].(string)
	return oid, nil
}

// recordedAt **يسجّل وقوفَ الكابتن** على إزاحةٍ من الدبّوس بدقّةٍ معيّنة، ويردّ هل سُجِّل.
func (f *mappFx) recordedAt(t *testing.T, oid string, dLat, acc float64) bool {
	t.Helper()
	ok, err := f.h.Orders.RecordStopPoint(ctxBG(), oid, f.lat+dLat, f.lng, acc, 25)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// door **ما تقوله `order_door` للعنوان الآن** — المصدرُ وعددُ النقاط وخطُّ العرض.
func (f *mappFx) door(t *testing.T) (source string, n int, lat float64) {
	t.Helper()
	err := f.h.Pool.QueryRow(ctxBG(), `
		SELECT COALESCE(d.source, ''), COALESCE(d.n, 0), COALESCE(ST_Y(d.point::geometry), 0)
		  FROM (SELECT 1) x LEFT JOIN LATERAL order_door($1::uuid, NULL,
		       ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography) d ON true`,
		f.cust.ID, f.lat, f.lng).Scan(&source, &n, &lat)
	if err != nil {
		t.Fatal(err)
	}
	return
}

// deliverNext **طلبٌ آخرُ إلى العنوان يُسلَّم ويُسجَّل وقوفُه** — ويردّ معرّفَه.
func (f *mappFx) deliverNext(t *testing.T, dLat, acc float64) string {
	t.Helper()
	oid, _ := f.newOrder(t)
	drv := f.h.driverOf(oid)
	f.recordedAt(t, oid, dLat, acc)
	deliverOrder(t, f.h, oid, drv)
	return oid
}

// TestMAPP02_LearnedPointNeedsTwoAndGoodAccuracy **نقطةٌ واحدةٌ لا تكفي، والدقّةُ السيّئةُ لا تُسجَّل.**
func TestMAPP02_LearnedPointNeedsTwoAndGoodAccuracy(t *testing.T) {
	f := newMappFx(t) // سُلِّم طلبٌ واحدٌ بدقّة ١٠ م
	if src, _, _ := f.door(t); src != "" {
		t.Fatalf("نقطةٌ واحدةٌ صارت باباً: %q", src)
	}
	// **دقّةٌ سيّئةٌ ٤٠ م > ٢٥ م: لا تُسجَّل** — فلا تُحتسب ولو سُلِّم الطلب.
	oid, _ := f.newOrder(t)
	if f.recordedAt(t, oid, 0.00006, 40) {
		t.Fatalf("سُجِّلت نقطةٌ بدقّة ٤٠ م")
	}
	drv := f.h.driverOf(oid)
	deliverOrder(t, f.h, oid, drv)
	if src, _, _ := f.door(t); src != "" {
		t.Fatalf("نقطةٌ سيّئةُ الدقّة صارت باباً: %q", src)
	}
	// **ونقطةٌ ثانيةٌ جيّدةٌ على ٣٠ م من الأولى ⇒ باب متعلَّم** (متوسّطُ النقطتين).
	f.deliverNext(t, 0.00015, 8)
	src, n, lat := f.door(t)
	if src != orders.DoorLearned || n != 2 {
		t.Fatalf("لم يُتعلَّم الباب: source=%q n=%d", src, n)
	}
	if want := f.lat + 0.0001; lat < want-0.00003 || lat > want+0.00003 {
		t.Fatalf("الباب المتعلَّم ليس متوسّط النقطتين: %.6f (المتوقّع %.6f)", lat, want)
	}
}

// TestMAPP03_FarPointIsNotClustered **نقطةٌ بعيدةٌ (>٣٠ م) لا تنضمّ إلى العنقود** — وتبقى المتعلَّمةُ من القريبتين.
func TestMAPP03_FarPointIsNotClustered(t *testing.T) {
	f := newMappFx(t)
	f.deliverNext(t, 0.0001, 8) // ~١١ م من الأولى
	f.deliverNext(t, 0.0010, 8) // ~١١٠ م: خارج العنقود
	src, n, lat := f.door(t)
	if src != orders.DoorLearned || n != 2 {
		t.Fatalf("source=%q n=%d — المتوقّع عنقودٌ من اثنتين", src, n)
	}
	if lat > f.lat+0.0002 {
		t.Fatalf("النقطةُ البعيدةُ سحبت المتوسّط: %.6f", lat)
	}
}

// TestMAPP04_SavedEntranceBeatsLearned **المدخلُ المحفوظ يغلب المتعلَّم.**
func TestMAPP04_SavedEntranceBeatsLearned(t *testing.T) {
	f := newMappFx(t)
	f.deliverNext(t, 0.0001, 8)
	if src, _, _ := f.door(t); src != orders.DoorLearned {
		t.Fatalf("لم يُتعلَّم الباب: %q", src)
	}
	if _, err := f.h.Pool.Exec(ctxBG(), `UPDATE user_addresses
		   SET entrance = ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography, entrance_set_at = now()
		 WHERE id = $1::uuid`, f.addrID, f.lng, f.lat+0.0002); err != nil {
		t.Fatal(err)
	}
	src, _, lat := f.door(t)
	if src != orders.DoorSaved || lat < f.lat+0.00019 || lat > f.lat+0.00021 {
		t.Fatalf("المحفوظُ لم يغلب: source=%q lat=%.6f", src, lat)
	}
}

// TestMAPP05_ServedViaEntranceFieldAndPrecision **يُخدَم بحقلَي المدخل القديمَين** ومعه `map_precision`
// للكابتن: المصدرُ والعددُ ومسافةُ اللوحة.
func TestMAPP05_ServedViaEntranceFieldAndPrecision(t *testing.T) {
	f := newMappFx(t)
	f.deliverNext(t, 0.0001, 8)
	oid, _ := f.newOrder(t)
	drv := f.h.driverOf(oid)
	m := driverOrderOf(t, f.h, drv.Token, oid)
	lat, ok := m["entrance_lat"].(float64)
	if !ok || lat < f.lat || lat > f.lat+0.0002 {
		t.Fatalf("entrance_lat لا يحمل النقطةَ المتعلَّمة: %v", m["entrance_lat"])
	}
	mp, _ := m["map_precision"].(map[string]any)
	if mp == nil || mp["door_source"] != orders.DoorLearned || int(mp["panel_m"].(float64)) != 150 {
		t.Fatalf("map_precision: %v", m["map_precision"])
	}
	if n, _ := mp["door_learned_n"].(float64); int(n) != 2 {
		t.Fatalf("door_learned_n = %v", mp["door_learned_n"])
	}
}

// TestMAPP06_LiveGapMeasuredFromDoor **الموقعُ المباشرُ يُقاس من الباب المعروف لا من الدبّوس** —
// زبونٌ عند الباب المتعلَّم لا يسحب الطريقَ، وبعيدٌ عنه يسحبه.
func TestMAPP06_LiveGapMeasuredFromDoor(t *testing.T) {
	f := newMappFx(t)
	f.deliverNext(t, 0.0010, 8) // ~١١٠ م شمال الدبّوس
	f.deliverNext(t, 0.0010, 8)
	oid, _ := f.newOrder(t)
	drv := f.h.driverOf(oid)
	if _, err := f.h.Pool.Exec(ctxBG(), `UPDATE orders SET status = 'on_the_way' WHERE id = $1::uuid`, oid); err != nil {
		t.Fatal(err)
	}
	// **الزبون عند الباب المتعلَّم** (~١١٠ م من الدبّوس): قريبٌ من الباب فلا يُقاد إليه.
	// (الدبّوسُ والباب على بعد ~١١٠ م، فالمعروفُ الباب لا الدبّوس.)
	if _, err := f.h.Pool.Exec(ctxBG(), `INSERT INTO order_live_locations (order_id, customer_id, point, accuracy_m, at)
		VALUES ($1::uuid, $2::uuid, ST_SetSRID(ST_MakePoint($3, $4), 4326)::geography, 8, now())`,
		oid, f.cust.ID, f.lng, f.lat+0.0010); err != nil {
		t.Fatal(err)
	}
	m := driverOrderOf(t, f.h, drv.Token, oid)
	live, _ := m["customer_live"].(map[string]any)
	if live == nil {
		t.Fatalf("لا customer_live: %v", m)
	}
	if gap, _ := live["pin_gap_m"].(float64); gap > 10 {
		t.Fatalf("البعدُ قيس من الدبّوس لا من الباب: %.1f م", gap)
	}
}

// TestMAPP07_DoubtfulPinAndOpsDetail **الدبّوسُ المشكوك: اقتُرح تعديلُه + الزبون بعيدٌ عنه ⇒ شارةٌ للمكتب والكابتن.**
func TestMAPP07_DoubtfulPinAndOpsDetail(t *testing.T) {
	f := newMappFx(t)
	oid, _ := f.newOrder(t)
	drv := f.h.driverOf(oid)
	if _, err := f.h.Pool.Exec(ctxBG(), `UPDATE orders SET status = 'on_the_way',
		   dropoff_suggest = ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography WHERE id = $1::uuid`,
		oid, f.lng, f.lat+0.002); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.Pool.Exec(ctxBG(), `INSERT INTO order_live_locations (order_id, customer_id, point, accuracy_m, at)
		VALUES ($1::uuid, $2::uuid, ST_SetSRID(ST_MakePoint($3, $4), 4326)::geography, 8, now())`,
		oid, f.cust.ID, f.lng, f.lat+0.0027); err != nil { // ~٣٠٠ م
		t.Fatal(err)
	}
	m := driverOrderOf(t, f.h, drv.Token, oid)
	mp, _ := m["map_precision"].(map[string]any)
	if mp == nil || mp["pin_doubtful"] != true {
		t.Fatalf("الدبّوسُ لم يُوسَم مشكوكاً للكابتن: %v", m["map_precision"])
	}
	if gap, _ := mp["live_gap_m"].(float64); gap < 250 || gap > 350 {
		t.Fatalf("live_gap_m = %v", mp["live_gap_m"])
	}
	// **وللمكتب في ملفّ الطلب.**
	admin := f.h.NewUser("admin")
	res := f.h.GET("/api/v1/admin/orders/"+oid, admin.Token)
	if res.Code != 200 {
		t.Fatalf("ملفّ الطلب: %s", res)
	}
	amp, _ := res.JSON()["map_precision"].(map[string]any)
	if amp == nil || amp["pin_doubtful"] != true {
		t.Fatalf("ملفُّ المكتب بلا شارة الشكّ: %v", res.JSON()["map_precision"])
	}
	// **والزبونُ لا يرى شيئاً منه.**
	mine := f.h.GET("/api/v1/my/orders/"+oid, f.cust.Token)
	if _, has := mine.JSON()["map_precision"]; has {
		t.Fatalf("ظهر map_precision للزبون")
	}
}

// TestMAPP08_OpsDoorsLayer **طبقةُ المداخل للخريطة: المحفوظةُ والمتعلَّمةُ ضمن الصندوق.**
func TestMAPP08_OpsDoorsLayer(t *testing.T) {
	f := newMappFx(t)
	f.deliverNext(t, 0.0001, 8)
	admin := f.h.NewUser("admin")
	q := func(path string) []any {
		res := f.h.GET(path, admin.Token)
		if res.Code != 200 {
			t.Fatalf("%s: %s", path, res)
		}
		list, _ := res.JSON()["doors"].([]any)
		return list
	}
	box := "?min_lat=" + ftoa(f.lat-0.01) + "&min_lng=" + ftoa(f.lng-0.01) + "&max_lat=" + ftoa(f.lat+0.01) + "&max_lng=" + ftoa(f.lng+0.01)
	learned := 0
	for _, d := range q("/api/v1/admin/ops-map/doors" + box) {
		if m, _ := d.(map[string]any); m != nil && m["kind"] == "learned" {
			learned++
		}
	}
	if learned == 0 {
		t.Fatalf("لا نقطةَ متعلَّمةً في الطبقة")
	}
	if _, err := f.h.Pool.Exec(ctxBG(), `UPDATE user_addresses
		   SET entrance = ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography, entrance_set_at = now()
		 WHERE id = $1::uuid`, f.addrID, f.lng, f.lat+0.0002); err != nil {
		t.Fatal(err)
	}
	saved := 0
	for _, d := range q("/api/v1/admin/ops-map/doors" + box) {
		if m, _ := d.(map[string]any); m != nil && m["kind"] == "saved" {
			saved++
		}
	}
	if saved == 0 {
		t.Fatalf("لا مدخلَ محفوظاً في الطبقة")
	}
	// **وبلا صلاحيةٍ ممنوع.**
	if res := f.h.GET("/api/v1/admin/ops-map/doors"+box, f.cust.Token); res.Code < 400 {
		t.Fatalf("الزبونُ قرأ طبقةَ المداخل: %d", res.Code)
	}
}
