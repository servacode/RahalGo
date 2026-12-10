package orders_test

// **حصّةٌ وحدةٌ للمنصّة — المشترياتُ والأمانة** (قرارُ المالك ٢٠٢٦-١٢-١٠).
//
// المفتاحُ `delivery.share_unified` شغّالاً ⇒ الطلبُ الخاصّ بنوعيه يأخذ حصّةَ `delivery.share_all`
// لا حصّةَ نوعه (`delivery.share_purchase` / `delivery.share_amanah`). ومطفأً كما كان.
// (العاديّ و«لدي توصيلة» والواتساب في `qa/unified_share_test.go`.)

import (
	"context"
	"testing"

	"github.com/servacode/rahalgo/backend/internal/testdb"
)

// ushrCustom **يتّفق على أجرة ٥٠٠ في طلبٍ خاصٍّ جديد** — ويُرجع أجرَ السائق ولقطةَ الحصّة.
func ushrCustom(t *testing.T, amanah bool) (driverFee, pct, fixed int64) {
	t.Helper()
	svc, w, customer, driver, exec := cqSetup(t)
	ptFeeBounds(t, exec)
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

// TestUSHR07_PurchaseAndAmanahUseUnifiedShare **المشترياتُ ١٠٪ والأمانةُ ٢٠٪ — والموحّدةُ تسبقهما.**
//
//	موحّدةٌ ٣٠٪ ⇒ السائقُ ٣٥٠ للاثنين · موحّدةٌ ٩٠ ثابتة ⇒ ٤١٠ · مطفأً ⇒ ٤٥٠ و٤٠٠
func TestUSHR07_PurchaseAndAmanahUseUnifiedShare(t *testing.T) {
	mcsSetting(t, "delivery.share_purchase", "10")
	mcsSetting(t, "delivery.share_amanah", "20")
	mcsSetting(t, "delivery.share_unified", "true")
	mcsSetting(t, "delivery.share_all_mode", `"percent"`)
	mcsSetting(t, "delivery.share_all", "30")
	for _, amanah := range []bool{false, true} {
		if df, pct, fixed := ushrCustom(t, amanah); df != 350 || pct != 30 || fixed != 0 {
			t.Fatalf("**الموحّدةُ ٣٠٪ (أمانة=%v)**: سائق %d لقطة %d/%d — يُنتظر ٣٥٠ و٣٠/٠", amanah, df, pct, fixed)
		}
	}
	mcsSetting(t, "delivery.share_all_mode", `"fixed"`)
	mcsSetting(t, "delivery.share_all", "90")
	for _, amanah := range []bool{false, true} {
		if df, pct, fixed := ushrCustom(t, amanah); df != 410 || pct != 0 || fixed != 90 {
			t.Fatalf("**الموحّدةُ ٩٠ ثابتة (أمانة=%v)**: سائق %d لقطة %d/%d — يُنتظر ٤١٠ و٠/٩٠", amanah, df, pct, fixed)
		}
	}
	mcsSetting(t, "delivery.share_unified", "false")
	if df, pct, _ := ushrCustom(t, false); df != 450 || pct != 10 {
		t.Fatalf("**مطفأ ⇒ حصّةُ المشتريات ١٠٪**: سائق %d لقطة %d", df, pct)
	}
	if df, pct, _ := ushrCustom(t, true); df != 400 || pct != 20 {
		t.Fatalf("**مطفأ ⇒ حصّةُ الأمانة ٢٠٪**: سائق %d لقطة %d", df, pct)
	}
}

// TestUSHR08_AmanahUnifiedDeliveredBalances **أمانةٌ بالموحّدة تُسلَّم — والدفترُ يُغلق والثوابتُ نظيفة.**
//
//	أجرةٌ ٥٠٠ · موحّدةٌ ٢٥٪ ⇒ السائقُ ٣٧٥ · الخزينةُ ١٢٥ · مجموعُ دفتر الطلب صفر
func TestUSHR08_AmanahUnifiedDeliveredBalances(t *testing.T) {
	svc, w, customer, driver, exec := cqSetup(t)
	ctx := context.Background()
	ptFeeBounds(t, exec)
	mcsSetting(t, "delivery.share_amanah", "20")
	mcsSetting(t, "delivery.share_unified", "true")
	mcsSetting(t, "delivery.share_all_mode", `"percent"`)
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
