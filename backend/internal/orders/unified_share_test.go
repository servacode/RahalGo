package orders_test

// **حصّةٌ وحدةٌ للمنصّة — المشترياتُ والأمانة** (قرارُ المالك ٢٠٢٦-١٢-١٠).
//
// الطلبُ الخاصّ بنوعيه يأخذ حصّةَ `delivery.share_all` — المصدرُ الوحيد منذ ٢٠٢٦-١٢-١١.
// (العاديّ و«لدي توصيلة» والواتساب في `qa/unified_share_test.go`.)

import (
	"context"
	"testing"

	"github.com/servacode/rahalgo/backend/internal/testdb"
)

// ushrCustom **يتّفق على أجرة ٥٠٠ في طلبٍ خاصٍّ جديد** — ويُرجع أجرَ السائق ولقطةَ الحصّة.
func ushrCustom(t *testing.T, amanah bool, share string) (driverFee, pct, fixed int64) {
	t.Helper()
	svc, w, customer, driver, exec := cqSetup(t)
	ptFeeBounds(t, exec)
	mcsSetting(t, "delivery.share_all", share) // **بعد `cqSetup`** — فهي تضبطها ١٠٪.
	orderID := cqSeedOrder(t, w, customer, driver, "driver_defined", nil, true)
	if amanah {
		mcsAmanah(t, orderID)
	}
	if err := svc.AgreeCustom(context.Background(), orderID, driver, 0, 500); err != nil {
		t.Fatalf("الاتّفاق: %v", err)
	}
	pool := testdb.Pool(t)
	if err := pool.QueryRow(context.Background(), `
		SELECT driver_fee, snap_platform_delivery_percent, snap_platform_delivery_fixed
		  FROM orders WHERE id = $1`, orderID).Scan(&driverFee, &pct, &fixed); err != nil {
		t.Fatalf("قراءةُ الطلب: %v", err)
	}
	return
}

// TestUSHR07_PurchaseAndAmanahUseUnifiedShare **المشترياتُ والأمانةُ بحصّة `delivery.share_all` وحدها**
// (منذ ٢٠٢٦-١٢-١١ لا مفتاحَ ولا حصّةَ لكلّ نوع).
//
//	حصّةٌ ٣٠٪ ⇒ السائقُ ٣٥٠ للاثنين · وفوق ٩٠ تُقصّ إلى ٩٠ ⇒ ٥٠
func TestUSHR07_PurchaseAndAmanahUseUnifiedShare(t *testing.T) {
	for _, amanah := range []bool{false, true} {
		if df, pct, fixed := ushrCustom(t, amanah, "30"); df != 350 || pct != 30 || fixed != 0 {
			t.Fatalf("**الحصّةُ ٣٠٪ (أمانة=%v)**: سائق %d لقطة %d/%d — يُنتظر ٣٥٠ و٣٠/٠", amanah, df, pct, fixed)
		}
	}
	if df, pct, _ := ushrCustom(t, true, "95"); df != 50 || pct != 90 {
		t.Fatalf("**فوق السقف ⇒ ٩٠٪**: سائق %d لقطة %d", df, pct)
	}
}

// TestUSHR08_AmanahUnifiedDeliveredBalances **أمانةٌ بالموحّدة تُسلَّم — والدفترُ يُغلق والثوابتُ نظيفة.**
//
//	أجرةٌ ٥٠٠ · موحّدةٌ ٢٥٪ ⇒ السائقُ ٣٧٥ · الخزينةُ ١٢٥ · مجموعُ دفتر الطلب صفر
func TestUSHR08_AmanahUnifiedDeliveredBalances(t *testing.T) {
	svc, w, customer, driver, exec := cqSetup(t)
	ctx := context.Background()
	ptFeeBounds(t, exec)
	mcsSetting(t, "delivery.share_all", "25")
	cqArmTreasury(t)
	mcsFund(t, w, customer, 2_000)
	orderID := cqSeedOrder(t, w, customer, driver, "driver_defined", nil, true)
	mcsAmanah(t, orderID)
	check := mcsGuard(t)

	if err := svc.AgreeCustom(ctx, orderID, driver, 0, 500); err != nil {
		t.Fatalf("الاتّفاق: %v", err)
	}
	if _, err := svc.ConfirmQuote(ctx, orderID, customer, "wallet", 500, 1); err != nil {
		t.Fatalf("التأكيد: %v", err)
	}
	ptDeliver(t, svc, driver, orderID)
	if b, _ := w.Balance(ctx, driver); b != 375 {
		t.Fatalf("محفظةُ السائق=%d — المنتظَر 375", b)
	}
	if got := cqTreasury(t); got != 125 {
		t.Fatalf("الخزينة=%d — المنتظَر 125", got)
	}
	if sum := cqLedgerSum(t, orderID); sum != 0 {
		t.Fatalf("مجموعُ دفتر الطلب=%d — المنتظَر 0", sum)
	}
	check()
}
